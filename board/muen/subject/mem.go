// Muen subject support for tamago/amd64
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

//go:build !linkramsize

package subject

import (
	_ "unsafe"
)

// RAM starts at the amd64 default (0x10000000) and must match the `ram`
// region of the subject component specification.
//
//go:linkname ramSize runtime/goos.RamSize
var ramSize uint64 = 0x10000000 // 256 MiB
