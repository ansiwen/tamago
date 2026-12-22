// Muen subject support for tamago/amd64
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

package subject

import (
	"fmt"
	"unsafe"

	"github.com/usbarmory/tamago/internal/reg"
)

// resourceCount returns the number of sinfo resources.
func resourceCount() uint64 {
	// u16 at offset 77
	return reg.Read64(SinfoAddress+72) >> 40 & 0xffff
}

// resource returns the address of the argument sinfo resource.
func resource(i uint64) uint64 {
	return SinfoAddress + sinfoResources + i*sinfoResourceSize
}

// name returns the sinfo name (Musinfo.Name_Type) at the argument address.
func name(addr uint64) string {
	b := unsafe.Slice((*byte)(unsafe.Pointer(uintptr(addr))), 64)
	return string(b[1 : 1+b[0]&0x3f])
}

// Name returns the subject name.
func Name() string {
	return name(SinfoAddress + 12)
}

// Channel returns the memory of the shared memory channel with the argument
// logical name in the policy, writable tells whether the subject is its writer
// (writing to a read-only channel is an EPT violation).
func Channel(logical string) (mem []byte, writable bool, err error) {
	for i := range resourceCount() {
		r := resource(i)

		if uint32(reg.Read64(r)) != resKindMemory || uint8(reg.Read64(r+72)) != memKindChannel || name(r+4) != logical {
			continue
		}

		addr, size := reg.Read64(r+80), reg.Read64(r+88)

		// Init maps this range only
		if addr < SinfoAddress || addr+size > SinfoAddress+1<<30 {
			return nil, false, fmt.Errorf("channel %q at %#x not mapped", logical, addr)
		}

		writable = reg.Read64(r+72)>>16&1 == 1

		return unsafe.Slice((*byte)(unsafe.Pointer(uintptr(addr))), size), writable, nil
	}

	return nil, false, fmt.Errorf("channel %q not found", logical)
}
