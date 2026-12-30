// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package syscall

import "unsafe"

func gettimeofday(tv *Timeval) Errno {
	var ts Timespec
	_, _, err := RawSyscall(SYS_CLOCK_GETTIME, 0, uintptr(unsafe.Pointer(&ts)), 0)
	if err == 0 {
		tv.Sec = ts.Sec
		tv.Usec = ts.Nsec / 1000
	}
	return err
}
