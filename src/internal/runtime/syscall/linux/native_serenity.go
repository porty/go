// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package linux

import "unsafe"

func rawNative(num, a, b, c, d uintptr) int

//go:nosplit
func ptr(p unsafe.Pointer) uintptr { return uintptr(p) }

//go:nosplit
func native(num, a, b, c, d uintptr) int {
	r := rawNative(num, a, b, c, d)
	if r < 0 && r > -4096 {
		if -r >= len(serenityErrno) {
			return -5
		}
		return -int(serenityErrno[-r])
	}
	return r
}

//go:nosplit
func mmap(a, b, c, d, e, f uintptr) int {
	p := struct {
		addr, size, alignment uintptr
		prot, flags, fd       int32
		offset, name, length  uintptr
	}{a, b, 0, int32(c), int32(d) & 0x33, int32(e), f, 0, 0}
	return native(SC_mmap, ptr(unsafe.Pointer(&p)), 0, 0, 0)
}

// Syscall6 adapts the Linux amd64 syscall vocabulary used by Go's
// standard library to Serenity's kernel ABI. Unsupported calls fail with ENOSYS.
//
//go:nosplit
func Syscall6(num, a, b, c, d, e, f uintptr) (uintptr, uintptr, uintptr) {
	var r int
	switch num {
	case 20, 41, 42, 43, 44, 45, 46, 47, 48, 49, 50, 51, 52, 53, 54, 55, 288:
		r = socketSyscall(num, a, b, c, d, e, f)
	case 9:
		r = mmap(a, b, c, d, e, f)
	case 10:
		r = native(SC_mprotect, a, b, c, 0)
	case 11:
		r = native(SC_munmap, a, b, 0, 0)
	case 24:
		r = native(SC_yield, 0, 0, 0, 0)
	case 228:
		r = native(SC_clock_gettime, a, b, 0, 0)
	default:
		r = fileSyscall(num, a, b, c, d, e, f)
	}
	if r < 0 {
		return ^uintptr(0), 0, uintptr(-r)
	}
	return uintptr(r), 0, 0
}
