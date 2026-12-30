// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package linux

import "unsafe"

// SYS_PPOLL is used by the network poller.
const SYS_PPOLL = 73

// Linux O_DIRECTORY and O_NOFOLLOW, and their distance from Serenity's.
const (
	directoryFlags = 0x4000 | 0x8000
	directoryShift = 5
)

// native is written in assembly because the nosplit callers of Syscall6 leave
// too little stack for a Go frame here.
func native(num, a, b, c, d uintptr) int

// amd64Number returns the Linux/amd64 number of a Linux/arm64 system call.
// All architectures use the same numbers for calls added since Linux 5.1.
//
//go:nosplit
func amd64Number(num uintptr) uintptr {
	if num < uintptr(len(amd64Numbers)) {
		return uintptr(amd64Numbers[num])
	}
	if num < 424 {
		return noNumber
	}
	return num
}

// storeStat converts Serenity's stat (16-bit mode before 64-bit nlink) to
// syscall.Stat_t, which has two 32-bit words there, and padding after rdev.
//
//go:nosplit
func storeStat(out uintptr, st *[16]uintptr) {
	dst := (*[16]uintptr)(unsafe.Pointer(out))
	dst[0], dst[1] = st[0], st[1]
	dst[2], dst[3], dst[4], dst[5] = st[2]&0xffff|st[3]<<32, st[4], st[5], 0
	for i := 6; i < 15; i++ {
		dst[i] = st[i]
	}
	dst[15] = 0
}
