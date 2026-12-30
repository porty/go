// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package runtime

// timePage is the address of the page in which the kernel publishes the time,
// or 0. nanotime1 and walltime read it to avoid a system call. They fall back
// to the system call if there is no page, or if we can't read the counter that
// the kernel uses.
var timePage uintptr

// mapTimePage returns an address or a negative errno.
func mapTimePage() uintptr

func timePageInit() {
	if p := mapTimePage(); p <= ^uintptr(4095) {
		timePage = p
	}
}
