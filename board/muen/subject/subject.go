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
// CPUID, RDTSC and the COM1 UART, and SMP through sibling subjects started by
// an SM wakeup event.
//
// The Muen v1.1.1 subject information (sinfo) layout is supported.
//
// This package is only meant to be used with `GOOS=tamago GOARCH=amd64` as
// supported by the TamaGo framework for bare metal Go, see
// https://github.com/usbarmory/tamago.
package subject

import (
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
)

// Peripheral registers
const (
	// Communication port, emulated by the Subject Monitor
	COM1 = 0x3f8
)

// StartEvent is the VMCALL event number raised to start core 1, core n uses
// StartEvent+n-1 (`smp_signal_sm_NN` events in Muen Linux SMP policies).
var StartEvent = 3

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

// defined in subject.s
func vmcall(event uint64)

// TriggerEvent raises the argument Muen event number (VMCALL hypercall).
func TriggerEvent(event uint64) {
	vmcall(event)
}

// nanotime returns the end of the current minor frame of core 0, like the
// Muen Linux clocksource (resolution is one minor frame) and without RDTSC
// exits.
//
//go:linkname nanotime runtime/goos.Nanotime
func nanotime() int64 {
	// the runtime reads time before Init (schedinit)
	if tscKhz == 0 {
		return 0
	}

	tsc := reg.Read64(SinfoAddress + schedInfoEnd)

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

	// initialize BSP, the SM hides TSC frequency information
	AMD64.SetFreq(tscKhz * 1000)
	AMD64.Init()

	// shortcut: busy polling idle, no wakeup interrupts (no LAPIC);
	// upgrade to the Muen timed event page and sleep events.
	goos.Idle = func(_ int64) {}

	// initialize serial console
	UART0.Init()
}

func init() {
	// trap CPU exceptions
	AMD64.EnableExceptions()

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
