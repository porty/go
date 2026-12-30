// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

#include "textflag.h"

// Serenity's syscall ABI uses R8 for the number and R1, R2, R3, R4, with
// negative errno in R0. ABIInternal passes the arguments in the same registers.
//
// func native(num, a, b, c, d uintptr) int
TEXT ·native<ABIInternal>(SB), NOSPLIT|NOFRAME, $0-48
	MOVD	R0, R8
	SVC
	CMN	$4095, R0
	BCS	error
	RET
error:
	B	·linuxError<ABIInternal>(SB)
