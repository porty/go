// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

#include "textflag.h"

// Serenity's syscall ABI uses DX, DI, BX, SI, with negative errno in AX.
TEXT ·rawNative(SB), NOSPLIT, $0-48
	MOVQ	num+0(FP), AX
	MOVQ	a+8(FP), DX
	MOVQ	b+16(FP), DI
	MOVQ	c+24(FP), BX
	MOVQ	d+32(FP), SI
	SYSCALL
	MOVQ	AX, ret+40(FP)
	RET
