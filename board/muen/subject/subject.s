// Muen subject support for tamago/amd64
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

#include "textflag.h"

// func vmcall(event uint64)
TEXT ·vmcall(SB),NOSPLIT,$0-8
	MOVQ	event+0(FP), AX
	BYTE	$0x0f; BYTE $0x01; BYTE $0xc1	// VMCALL
	RET
