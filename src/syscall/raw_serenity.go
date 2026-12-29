// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package syscall

import (
	"sync"
	"unsafe"
)

//go:nosplit
func rawSyscallNoError(trap, a1, a2, a3 uintptr) (uintptr, uintptr) {
	r1, r2, _ := RawSyscall(trap, a1, a2, a3)
	return r1, r2
}

//go:nosplit
func rawVforkSyscall(trap, a1, a2, a3 uintptr) (uintptr, Errno) {
	r, _, err := RawSyscall(trap, a1, a2, a3)
	return r, err
}

func gettimeofday(tv *Timeval) Errno {
	var ts Timespec
	_, _, err := RawSyscall(SYS_CLOCK_GETTIME, 0, uintptr(unsafe.Pointer(&ts)), 0)
	if err == 0 {
		tv.Sec = ts.Sec
		tv.Usec = ts.Nsec / 1000
	}
	return err
}

// Serenity returns the entire directory in a single call. Retain the unread
// records until the next ReadDirent call and convert to Linux dirent64.
var directories sync.Map

func ReadDirent(fd int, buf []byte) (int, error) {
	value, found := directories.Load(fd)
	var data []byte
	if found {
		data = value.([]byte)
	} else {
		for size := 4096; ; size *= 2 {
			data = make([]byte, size)
			n, err := Getdents(fd, data)
			if err == EINVAL && size < 64<<20 {
				continue
			}
			if err != nil {
				return 0, err
			}
			data = data[:n]
			break
		}
	}
	used := 0
	for len(data) > 0 {
		if len(data) < 13 {
			return 0, EIO
		}
		length := int(*(*uint32)(unsafe.Pointer(&data[9])))
		if length > len(data)-13 || length > 255 {
			return 0, EIO
		}
		rec := (20 + length + 7) &^ 7
		if used+rec > len(buf) {
			if used == 0 {
				return 0, EINVAL
			}
			break
		}
		out := buf[used : used+rec]
		clear(out)
		copy(out, data[:8])
		*(*uint16)(unsafe.Pointer(&out[16])) = uint16(rec)
		out[18] = data[8]
		copy(out[19:], data[13:13+length])
		data = data[13+length:]
		used += rec
	}
	if len(data) == 0 {
		data = nil
	}
	directories.Store(fd, data)
	return used, nil
}
func forgetDirectory(fd int) { directories.Delete(fd) }
