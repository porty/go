// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package linux

import "unsafe"

// SYS_PPOLL is used by the network poller.
const SYS_PPOLL = 271

// Linux O_DIRECTORY and O_NOFOLLOW, and their distance from Serenity's.
const (
	directoryFlags = 0x10000 | 0x20000
	directoryShift = 7
)

func rawNative(num, a, b, c, d uintptr) int

//go:nosplit
func native(num, a, b, c, d uintptr) int {
	r := rawNative(num, a, b, c, d)
	if r < 0 && r > -4096 {
		return linuxError(r)
	}
	return r
}

//go:nosplit
func amd64Number(num uintptr) uintptr { return num }

// storeStat converts Serenity's stat (16-bit mode before nlink) to syscall.Stat_t.
//
//go:nosplit
func storeStat(out uintptr, st *[16]uintptr) {
	dst := (*[18]uintptr)(unsafe.Pointer(out))
	dst[0], dst[1], dst[2] = st[0], st[1], st[3]
	dst[3], dst[4] = st[2]&0xffff|st[4]<<32, st[4]>>32
	for i := 5; i < 16; i++ {
		dst[i] = st[i]
	}
	dst[16], dst[17] = 0, 0
}
