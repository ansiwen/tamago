// Muen subject support for tamago/amd64
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

// Package subject provides hardware initialization, automatically on import,
// for a subject of the Muen Separation Kernel (https://muen.sk) configured
// like Muen Linux subjects: `linux` component profile (vm vCPU profile,
// 32-bit protected mode entry), one Subject Monitor (SM) per core emulating
// CPUID and the COM1 UART, and SMP through sibling subjects started by an SM
// wakeup event. Unlike Linux subjects, RDTSC exiting must be disabled (as for
// NetHSM's Solo5 subject) as the TSC is the clock source.
//
// The Muen v1.1.1 subject information (sinfo) layout is supported.
//
// This package is only meant to be used with `GOOS=tamago GOARCH=amd64` as
// supported by the TamaGo framework for bare metal Go, see
// https://github.com/usbarmory/tamago.
package subject

import (
	"encoding/binary"
	"math"
	"runtime/goos"
	_ "unsafe"

	"github.com/usbarmory/tamago/amd64"
	"github.com/usbarmory/tamago/internal/reg"
	"github.com/usbarmory/tamago/soc/intel/uart"
)

// Muen subject information (v1.1.1 layout, see common/musinfo/musinfo.ads
// and tools/mucfgexpand/src/expanders-config.ads).
const (
	// SinfoAddress is the virtual address of the subject information
	// region array, slot n describes core n of a sibling group.
	SinfoAddress = 0xe00000000

	sinfoMagic          = 0x03006f666e69756d
	sinfoRegionSize     = 0x8000
	schedInfoRegionSize = 0x1000
	sinfoSlotSize       = sinfoRegionSize + schedInfoRegionSize

	// Scheduling info TSC_Schedule_End offset
	schedInfoEnd = sinfoRegionSize + 8

	// sinfo resource array (Musinfo layout)
	sinfoResources    = 80
	sinfoResourceSize = 128
	resKindMemory     = 1
	memKindTimedEvent = 7
)

// Interrupt vectors injected by the policy, both only resume a halted core.
const (
	TimerVector = 236
	WakeVector  = 237
)

// Peripheral registers
const (
	// Communication port, emulated by the Subject Monitor
	COM1 = 0x3f8
)

// StartEvent is the VMCALL event number raised to start core 1, core n uses
// StartEvent+n-1 (`smp_signal_sm_NN` events in Muen Linux SMP policies).
var StartEvent = 3

// WakeEvent is the VMCALL event number raised to wake halted core n with
// WakeEvent+n (see [goos.Wake]).
var WakeEvent = 32

// TimerEvent is the VMCALL event number written to the timed event page, it
// must be a `self` event injecting TimerVector (hardcoded in subject.s).
const TimerEvent = 31

// Peripheral instances
var (
	// CPU instance
	AMD64 = &amd64.CPU{
		// required before Init()
		TimerMultiplier: 1,
	}

	// Serial port
	UART0 = &uart.UART{
		Index: 1,
		Base:  COM1,
	}
)

// TSC rate from sinfo, 0 until Init
var tscKhz uint64

// timedEvent is the address of the timed event page array, page n belongs to
// core n (the page moves when a subject has siblings, so it is read from sinfo).
var timedEvent uint64

var (
	// set by wakeISR, cleared by halt, by core
	wakePending [64]uint32
	// idle halts, by core
	halts [64]uint64
)

// defined in subject.s
func vmcall(event uint64)
func halt(trigger uint64)
func sidt() uintptr
func wakeISRAddr() uintptr

// TriggerEvent raises the argument Muen event number (VMCALL hypercall).
func TriggerEvent(event uint64) {
	vmcall(event)
}

// nanotime returns the TSC in nanoseconds, it requires the policy to disable
// RDTSC exiting (otherwise the SM returns the minor frame end, as for Muen
// Linux subjects, which is too coarse for the FIPS CPU jitter entropy source).
//
//go:linkname nanotime runtime/goos.Nanotime
func nanotime() int64 {
	// the runtime reads time before Init (schedinit)
	if tscKhz == 0 {
		return 0
	}

	tsc := AMD64.Counter()

	return int64(tsc/tscKhz*1e6 + tsc%tscKhz*1e6/tscKhz)
}

// Init takes care of the lower level initialization triggered early in runtime
// setup (post World start).
//
//go:linkname Init runtime/goos.Hwinit1
func Init() {
	// map sinfo array, outside the default cpuinit page tables
	AMD64.ConfigurePDPT(SinfoAddress, SinfoAddress+1<<30, amd64.TTE_P)

	if reg.Read64(SinfoAddress) != sinfoMagic {
		panic("invalid Muen sinfo")
	}

	tscKhz = uint64(uint32(reg.Read64(SinfoAddress + 8)))

	// resource count is the u16 at offset 77
	for i := uint64(0); i < reg.Read64(SinfoAddress+72)>>40&0xffff; i++ {
		r := uint64(SinfoAddress + sinfoResources + i*sinfoResourceSize)

		if uint32(reg.Read64(r)) != resKindMemory || uint8(reg.Read64(r+72)) != memKindTimedEvent {
			continue
		}

		if addr := reg.Read64(r + 80); timedEvent == 0 || addr < timedEvent {
			timedEvent = addr
		}
	}

	if timedEvent == 0 {
		panic("no Muen timed event")
	}

	// initialize BSP, the SM hides TSC frequency information
	AMD64.SetFreq(tscKhz * 1000)
	AMD64.Init()

	// replace the LAPIC based idle governor until init() installs the
	// wakeup ISRs
	goos.Idle = func(_ int64) {}
	goos.ProcID = amd64.CoreID

	// initialize serial console
	UART0.Init()
}

func init() {
	// trap CPU exceptions
	AMD64.EnableExceptions()

	setISR(TimerVector)
	setISR(WakeVector)

	goos.Idle = idle
	goos.Wake = wake

	// initialize sibling subjects as APs
	AMD64.StartAP = func(i int) {
		TriggerEvent(uint64(StartEvent + i - 1))
	}
}

// InitSMP starts n-1 sibling subjects as Application Processors, n must match
// the sibling group size of the policy.
func InitSMP(n int) {
	AMD64.InitSMP(n)
}

// CoreID returns the index of the calling core within the sibling group.
func CoreID() uint64 {
	return amd64.CoreID()
}

// setISR points the argument IDT vector to wakeISR.
func setISR(vector int) {
	desc := &amd64.GateDescriptor{
		SegmentSelector: 1 << 3,
		Attributes:      amd64.InterruptGate,
	}
	desc.SetOffset(wakeISRAddr())

	buf := desc.Bytes()
	addr := uint(sidt()) + uint(vector*len(buf))

	reg.Write64(uint64(addr), binary.LittleEndian.Uint64(buf[0:]))
	reg.Write64(uint64(addr+8), binary.LittleEndian.Uint64(buf[8:]))
}

// idle halts the calling core until pollUntil (nanoseconds, 0 or MaxInt64
// for no deadline), a wake event or at most the end of its current minor
// frame.
//
// The runtime never releases a P on GOOS=tamago, so new goroutines on another
// core are only found by polling: halting until the end of the minor frame
// bounds that latency to one minor frame.
func idle(pollUntil int64) {
	core := amd64.CoreID()
	trigger := reg.Read64(SinfoAddress + uint64(core)*sinfoSlotSize + schedInfoEnd)

	if pollUntil != 0 && pollUntil != math.MaxInt64 {
		if pollUntil <= nanotime() {
			return
		}

		ns := uint64(pollUntil)

		if t := ns/1e6*tscKhz + ns%1e6*tscKhz/1e6; t < trigger {
			trigger = t
		}
	}

	halts[core]++
	halt(trigger)
}

// Halts returns how many times the argument core halted while idle.
func Halts(core int) uint64 {
	return halts[core]
}

// wake resumes a halted core (see [goos.Wake]).
func wake(procid uint64) {
	if procid != amd64.CoreID() {
		vmcall(uint64(WakeEvent) + procid)
	}
}
