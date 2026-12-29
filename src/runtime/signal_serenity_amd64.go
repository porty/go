// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package runtime

import "unsafe"

// The kernel passes its own siginfo and ucontext layouts to signal handlers.
// The Linux types of the same names only serve as opaque pointers here.

// serenitySiginfo mirrors struct siginfo in Kernel/API/POSIX/signal.h.
type serenitySiginfo struct {
	si_signo  int32
	si_code   int32
	si_errno  int32
	si_pid    int32
	si_uid    uint32
	si_addr   uint64
	si_status int32
	si_band   int32
	si_value  uint64
}

// serenityMcontext mirrors struct __mcontext in Kernel/Arch/x86_64/mcontext.h.
type serenityMcontext struct {
	rax, rcx, rdx, rbx, rsp, rbp, rsi, rdi uint64
	rip                                    uint64
	r8, r9, r10, r11, r12, r13, r14, r15   uint64
	rflags                                 uint64
	cs, ss, ds, es, fs, gs                 uint32
}

// serenityUcontext mirrors struct __ucontext in Kernel/API/POSIX/ucontext.h.
type serenityUcontext struct {
	uc_link     *serenityUcontext
	uc_sigmask  uint32
	uc_stack    stackt
	uc_mcontext serenityMcontext
}

type sigctxt struct {
	info *siginfo
	ctxt unsafe.Pointer
}

//go:nosplit
//go:nowritebarrierrec
func (c *sigctxt) regs() *serenityMcontext {
	return &(*serenityUcontext)(c.ctxt).uc_mcontext
}

//go:nosplit
//go:nowritebarrierrec
func (c *sigctxt) native() *serenitySiginfo {
	return (*serenitySiginfo)(unsafe.Pointer(c.info))
}

func (c *sigctxt) rax() uint64 { return c.regs().rax }
func (c *sigctxt) rbx() uint64 { return c.regs().rbx }
func (c *sigctxt) rcx() uint64 { return c.regs().rcx }
func (c *sigctxt) rdx() uint64 { return c.regs().rdx }
func (c *sigctxt) rdi() uint64 { return c.regs().rdi }
func (c *sigctxt) rsi() uint64 { return c.regs().rsi }
func (c *sigctxt) rbp() uint64 { return c.regs().rbp }
func (c *sigctxt) rsp() uint64 { return c.regs().rsp }
func (c *sigctxt) r8() uint64  { return c.regs().r8 }
func (c *sigctxt) r9() uint64  { return c.regs().r9 }
func (c *sigctxt) r10() uint64 { return c.regs().r10 }
func (c *sigctxt) r11() uint64 { return c.regs().r11 }
func (c *sigctxt) r12() uint64 { return c.regs().r12 }
func (c *sigctxt) r13() uint64 { return c.regs().r13 }
func (c *sigctxt) r14() uint64 { return c.regs().r14 }
func (c *sigctxt) r15() uint64 { return c.regs().r15 }

//go:nosplit
//go:nowritebarrierrec
func (c *sigctxt) rip() uint64 { return c.regs().rip }

func (c *sigctxt) rflags() uint64  { return c.regs().rflags }
func (c *sigctxt) cs() uint64      { return uint64(c.regs().cs) }
func (c *sigctxt) fs() uint64      { return uint64(c.regs().fs) }
func (c *sigctxt) gs() uint64      { return uint64(c.regs().gs) }
func (c *sigctxt) sigaddr() uint64 { return c.native().si_addr }

// sigcode returns the signal code in Linux numbering. Serenity numbers the
// fault codes from 0 instead of 1. Codes from 0x40000000 up (SI_USER,
// SI_NOINFO, ...) mean that the signal did not come from a fault.
//
//go:nosplit
func (c *sigctxt) sigcode() uint64 {
	code := c.native().si_code
	if code >= 0x40000000 {
		return _SI_USER
	}
	switch c.native().si_signo {
	case _SIGILL, _SIGFPE, _SIGSEGV, _SIGBUS, _SIGTRAP:
		code++
	}
	return uint64(code)
}

func (c *sigctxt) set_rip(x uint64)     { c.regs().rip = x }
func (c *sigctxt) set_rsp(x uint64)     { c.regs().rsp = x }
func (c *sigctxt) set_sigaddr(x uint64) { c.native().si_addr = x }

// set_sigcode is the inverse of sigcode.
func (c *sigctxt) set_sigcode(x uint64) {
	if x == _SI_USER {
		c.native().si_code = 0x40000000
		return
	}
	switch c.native().si_signo {
	case _SIGILL, _SIGFPE, _SIGSEGV, _SIGBUS, _SIGTRAP:
		x--
	}
	c.native().si_code = int32(x)
}

// dumpSigStack prints a signal stack, with the context annotated by C.
func dumpSigStack(s string, sp uintptr, stackhi uintptr, ctx uintptr) {
	println(s)
	println("SP:\t", hex(sp))
	println("ctx:\t", hex(ctx))
	hexdumpWords(sp, stackhi, func(p uintptr, hm hexdumpMarker) {
		if p == ctx {
			hm.start()
			print("C")
			println()
		}
	})
}
