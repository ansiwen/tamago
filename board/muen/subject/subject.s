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

#define MSR_GS_BASE	0xc0000101
#define TIMED_EVENT	0xe00810000	// subject.TimedEventAddress

// func sidt() uintptr
TEXT ·sidt(SB),NOSPLIT,$16-8
	SIDT	(SP)
	MOVQ	2(SP), AX
	MOVQ	AX, ret+0(FP)
	RET

// func wakeISRAddr() uintptr
TEXT ·wakeISRAddr(SB),NOSPLIT,$0-8
	MOVQ	$·wakeISR(SB), AX
	MOVQ	AX, ret+0(FP)
	RET

// Muen injected interrupts need no EOI, the ISR only records the wakeup for
// halt (which may not have halted yet).
TEXT ·wakeISR(SB),NOSPLIT|NOFRAME,$0
	PUSHQ	AX
	PUSHQ	BX
	PUSHQ	CX
	PUSHQ	DX

	MOVL	$MSR_GS_BASE, CX	// core index (see amd64.CoreID)
	RDMSR
	LEAQ	·wakePending(SB), BX
	MOVL	$1, (BX)(AX*4)

	POPQ	DX
	POPQ	CX
	POPQ	BX
	POPQ	AX
	IRETQ

// func halt(trigger uint64)
TEXT ·halt(SB),NOSPLIT,$0-8
	// no interrupts between the wakeup check and HLT
	CLI

	MOVL	$MSR_GS_BASE, CX
	RDMSR
	LEAQ	·wakePending(SB), BX
	LEAQ	(BX)(AX*4), BX

	CMPL	(BX), $0
	JNE	done

	MOVQ	trigger+0(FP), DX
	CMPQ	DX, $0
	JEQ	wait

	// arm the timed event of this core (Mutimedevents layout)
	SHLQ	$12, AX
	MOVQ	$TIMED_EVENT, CX
	ADDQ	CX, AX
	MOVQ	$31, 8(AX)		// Event_Nr (TimerEvent)
	MOVQ	DX, 0(AX)		// TSC_Trigger_Value
wait:
	// STI takes effect after HLT, a pending interrupt resumes it
	STI
	HLT
	CLI
done:
	MOVL	$0, (BX)
	STI
	RET
