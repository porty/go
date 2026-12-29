// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

#include "go_asm.h"
#include "go_tls.h"
#include "textflag.h"
#include "sysnum_serenity_amd64.h"
#include "cgo/abi_amd64.h"

// Serenity execve supplies argc and argv in DI and SI.
TEXT _rt0_amd64_serenity(SB),NOSPLIT,$-8
	// The kernel maps a static PIE at a randomized address without an
	// interpreter. Resolve R_X86_64_RELATIVE before accessing Go globals.
env:
	MOVQ	(DX), AX
	ADDQ	$8, DX
	TESTQ	AX, AX
	JNE	env
aux:
	MOVQ	(DX), AX
	TESTQ	AX, AX
	JEQ	bad
	ADDQ	$16, DX
	CMPQ	AX, $7 // AT_BASE
	JNE	aux
	MOVQ	-8(DX), R8
	LEAQ	_rt0_amd64_serenity(SB), R9
	SUBQ	24(R8), R9 // e_entry; R9 = load bias
	MOVWQZX	56(R8), CX
	ADDQ	32(R8), R8 // e_phoff
phdr:
	TESTQ	CX, CX
	JEQ	bad
	DECQ	CX
	MOVL	(R8), AX
	ADDQ	$56, R8
	CMPL	AX, $2 // PT_DYNAMIC
	JNE	phdr
	MOVQ	-40(R8), R8 // p_vaddr
	ADDQ	R9, R8
	XORQ	R10, R10
	XORQ	CX, CX
dyn:
	MOVQ	(R8), AX
	ADDQ	$16, R8
	TESTQ	AX, AX
	JEQ	relocate
	CMPQ	AX, $7 // DT_RELA
	JNE	size
	MOVQ	-8(R8), R10
	ADDQ	R9, R10
	JMP	dyn
size:
	CMPQ	AX, $8 // DT_RELASZ
	JNE	dyn
	MOVQ	-8(R8), CX
	JMP	dyn
relocate:
	TESTQ	CX, CX
	JEQ	start
	CMPQ	8(R10), $8 // R_X86_64_RELATIVE
	JNE	bad
	MOVQ	(R10), AX
	MOVQ	16(R10), BX
	ADDQ	R9, BX
	MOVQ	BX, (AX)(R9*1)
	ADDQ	$24, R10
	SUBQ	$24, CX
	JMP	relocate
bad:
	MOVL	$SC_exit, AX
	MOVL	$127, DX
	SYSCALL
start:
	JMP	runtime·rt0_go(SB)

TEXT runtime·settls(SB),NOSPLIT,$0
	ADDQ	$8, DI
	MOVQ	$1, DX // ARCHCTL_X86_64_SET_FS_BASE_FOR_CURRENT_THREAD
	MOVL	$SC_archctl, AX
	SYSCALL
	RET

TEXT runtime·exit(SB),NOSPLIT,$0-4
	MOVL	code+0(FP), DX
	MOVL	$SC_exit, AX
	SYSCALL
	INT	$3

TEXT runtime·exitThread(SB),NOSPLIT,$0-8
	MOVQ	wait+0(FP), AX
	MOVL	$0, (AX)
	XORL	DX, DX
	XORL	DI, DI
	XORL	BX, BX
	MOVL	$SC_exit_thread, AX
	SYSCALL
	INT	$3

TEXT runtime·gettid(SB),NOSPLIT,$0-4
	MOVL	$SC_gettid, AX
	SYSCALL
	MOVL	AX, ret+0(FP)
	RET

TEXT runtime·getpid(SB),NOSPLIT,$0-8
	MOVL	$SC_getpid, AX
	SYSCALL
	MOVQ	AX, ret+0(FP)
	RET

TEXT runtime·osyield(SB),NOSPLIT,$0
	MOVL	$SC_yield, AX
	SYSCALL
	RET

TEXT runtime·nanotime1(SB),NOSPLIT,$16-8
	MOVL	$SC_clock_gettime, AX
	MOVL	$1, DX
	MOVQ	SP, DI
	SYSCALL
	MOVQ	0(SP), AX
	IMULQ	$1000000000, AX
	ADDQ	8(SP), AX
	MOVQ	AX, ret+0(FP)
	RET

TEXT runtime·usleep(SB),NOSPLIT,$40
	XORL	DX, DX
	MOVL	usec+0(FP), AX
	MOVL	$1000000, CX
	DIVL	CX
	MOVQ	AX, 24(SP)
	IMULQ	$1000, DX
	MOVQ	DX, 32(SP)
	MOVQ	$1, 0(SP)
	LEAQ	24(SP), DX
	MOVQ	DX, 8(SP)
	MOVQ	$0, 16(SP)
	MOVL	$SC_clock_nanosleep, AX
	MOVQ	SP, DX
	SYSCALL
	RET

TEXT runtime·write1(SB),NOSPLIT,$0-28
	MOVQ	fd+0(FP), DX
	MOVQ	p+8(FP), DI
	MOVL	n+16(FP), BX
	MOVL	$SC_write, AX
	SYSCALL
	MOVL	AX, ret+24(FP)
	RET

TEXT runtime·read(SB),NOSPLIT,$0-28
	MOVL	fd+0(FP), DX
	MOVQ	p+8(FP), DI
	MOVL	n+16(FP), BX
	MOVL	$SC_read, AX
	SYSCALL
	MOVL	AX, ret+24(FP)
	RET

// The runtime uses O_RDONLY for system files and O_RDWR for /dev/null.
TEXT runtime·open(SB),NOSPLIT,$32-20
	MOVQ	name+0(FP), DI
	XORQ	AX, AX
length:
	CMPB	(DI)(AX*1), $0
	JEQ	done
	INCQ	AX
	JMP	length
done:
	MOVQ	$-100, 0(SP)
	MOVQ	DI, 8(SP)
	MOVQ	AX, 16(SP)
	MOVL	mode+8(FP), AX
	ANDL	$3, AX
	INCL	AX
	MOVQ	AX, 24(SP)
	MOVL	$SC_open, AX
	MOVQ	SP, DX
	SYSCALL
	MOVL	AX, ret+16(FP)
	RET

TEXT runtime·closefd(SB),NOSPLIT,$0-12
	MOVL	fd+0(FP), DX
	MOVL	$SC_close, AX
	SYSCALL
	MOVL	AX, ret+8(FP)
	RET

// All runtime mappings can hold goroutine or scheduler stacks.
// Serenity validates the current stack on every system call.
TEXT runtime·sysMmap(SB),NOSPLIT,$64
	MOVQ	addr+0(FP), AX
	MOVQ	AX, 0(SP)
	MOVQ	n+8(FP), AX
	MOVQ	AX, 8(SP)
	MOVQ	$0, 16(SP)
	MOVL	prot+16(FP), AX
	MOVL	AX, 24(SP)
	MOVL	flags+20(FP), AX
	ORL	$0xc0, AX // MAP_STACK | MAP_NORESERVE
	MOVL	AX, 28(SP)
	MOVL	fd+24(FP), AX
	MOVQ	AX, 32(SP)
	MOVL	off+28(FP), AX
	MOVQ	AX, 40(SP)
	MOVQ	$0, 48(SP)
	MOVQ	$0, 56(SP)
	MOVL	$SC_mmap, AX
	MOVQ	SP, DX
	SYSCALL
	TESTQ	AX, AX
	JGE	ok
	NEGQ	AX
	MOVQ	$0, p+32(FP)
	MOVQ	AX, err+40(FP)
	RET
ok:
	MOVQ	AX, p+32(FP)
	MOVQ	$0, err+40(FP)
	RET

TEXT runtime·sysMunmap(SB),NOSPLIT,$0
	MOVQ	addr+0(FP), DX
	MOVQ	n+8(FP), DI
	MOVL	$SC_munmap, AX
	SYSCALL
	RET

TEXT runtime·futex(SB),NOSPLIT,$40
	MOVQ	addr+0(FP), AX
	MOVQ	AX, 0(SP)
	MOVL	op+8(FP), AX
	ANDL	$1, AX
	ADDL	$513, AX // FUTEX_PRIVATE_FLAG | (WAIT=1 or WAKE=2)
	MOVL	AX, 8(SP)
	MOVL	val+12(FP), AX
	MOVL	AX, 12(SP)
	MOVQ	ts+16(FP), AX
	MOVQ	AX, 16(SP)
	MOVQ	$0, 24(SP)
	MOVQ	$0, 32(SP)
	MOVQ	SP, DX
	MOVL	$SC_futex, AX
	SYSCALL
	MOVL	AX, ret+40(FP)
	RET

// SC_create_thread calls threadStart with entry, argument, stack base,
// and size. Place the Go entry PC on the new stack and pass m and g in
// the two argument registers. The kernel initializes FS before entry.
TEXT runtime·clone(SB),NOSPLIT,$56
	MOVL	$1, 0(SP)
	MOVL	$30, 4(SP)
	MOVQ	$0, 8(SP)
	MOVQ	stk+8(FP), AX
	SUBQ	$16, AX
	MOVQ	gp+24(FP), CX
	MOVQ	g_stack+stack_lo(CX), DX
	MOVQ	DX, 24(SP)
	MOVQ	AX, BX
	SUBQ	DX, BX
	MOVQ	BX, 16(SP)
	MOVQ	fn+32(FP), CX
	MOVQ	CX, 0(AX)
	MOVQ	mp+16(FP), AX
	MOVQ	AX, 32(SP)
	LEAQ	m_tls+8(AX), AX
	MOVQ	AX, 48(SP)
	MOVQ	gp+24(FP), AX
	MOVQ	AX, 40(SP)
	MOVQ	$threadStart<>(SB), DX
	MOVQ	SP, DI
	MOVL	$SC_create_thread, AX
	SYSCALL
	MOVL	AX, ret+40(FP)
	RET

TEXT threadStart<>(SB),NOSPLIT|NOFRAME,$0
	MOVQ	0(SP), R12
	// Unlike on Linux, a new thread does not inherit the signal mask that
	// newosproc set. Block all signals until minit has set up gsignal.
	MOVQ	DI, R13 // m
	MOVL	$-1, 0(SP)
	MOVL	$2, DX // SIG_SETMASK
	MOVQ	SP, DI
	XORL	BX, BX
	MOVL	$SC_sigprocmask, AX
	MOVQ	SI, R15 // g
	SYSCALL
	MOVQ	R13, DI
	MOVQ	R15, SI
	ADDQ	$16, SP
	MOVL	$SC_gettid, AX
	SYSCALL
	MOVQ	AX, m_procid(DI)
	MOVQ	DI, g_m(SI)
	get_tls(CX)
	MOVQ	SI, g(CX)
	MOVQ	SI, R14
	XORPS	X15, X15
	CALL	runtime·stackcheck(SB)
	CALL	R12
	INT	$3

// No cgo, vDSO, asynchronous preemption or CPU profiling yet.
TEXT runtime·sched_getaffinity(SB),NOSPLIT,$0
	MOVL	$-38, ret+24(FP)
	RET
TEXT runtime·sbrk0(SB),NOSPLIT,$0
	MOVQ	$0, ret+0(FP)
	RET
TEXT runtime·madvise(SB),NOSPLIT,$0
	MOVL	$-38, ret+24(FP)
	RET
TEXT runtime·mincore(SB),NOSPLIT,$0
	MOVL	$-38, ret+24(FP)
	RET
TEXT runtime·vgetrandom1<ABIInternal>(SB),NOSPLIT,$0
	MOVQ	$-38, AX
	RET

// func rt_sigaction(sig uintptr, new, old *sigactiont, size uintptr) int32
//
// Convert between Linux's sigaction and Serenity's
// struct { void* handler; uint32_t mask; int flags; }.
// The SA_* values match, except that Serenity has no SA_RESTORER.
TEXT runtime·rt_sigaction(SB),NOSPLIT,$32-36
	MOVQ	$0, 16(SP)
	MOVQ	$0, 24(SP)
	MOVQ	sig+0(FP), DX
	CMPQ	DX, $32 // Serenity has no realtime signals.
	JGE	done
	XORL	DI, DI
	MOVQ	new+8(FP), AX
	TESTQ	AX, AX
	JEQ	call
	MOVQ	sigactiont_sa_handler(AX), CX
	MOVQ	CX, 0(SP)
	MOVL	sigactiont_sa_mask(AX), CX
	MOVL	CX, 8(SP)
	MOVL	sigactiont_sa_flags(AX), CX
	ANDL	$~0x4000000, CX // SA_RESTORER
	MOVL	CX, 12(SP)
	MOVQ	SP, DI
call:
	LEAQ	16(SP), BX
	MOVL	$SC_sigaction, AX
	SYSCALL
	TESTQ	AX, AX
	JLT	fail
done:
	MOVQ	old+16(FP), AX
	TESTQ	AX, AX
	JEQ	ok
	MOVQ	16(SP), CX
	MOVQ	CX, sigactiont_sa_handler(AX)
	MOVL	24(SP), CX
	MOVQ	CX, sigactiont_sa_mask(AX)
	MOVL	28(SP), CX
	MOVQ	CX, sigactiont_sa_flags(AX)
	MOVQ	$0, sigactiont_sa_restorer(AX)
ok:
	MOVL	$0, ret+32(FP)
	RET
fail:
	MOVL	AX, ret+32(FP)
	RET

// func sigaltstack(new, old *stackt)
TEXT runtime·sigaltstack(SB),NOSPLIT,$0-16
	MOVQ	new+0(FP), DX
	MOVQ	old+8(FP), DI
	MOVL	$SC_sigaltstack, AX
	SYSCALL
	TESTQ	AX, AX
	JGE	2(PC)
	MOVL	$0xf1, 0xf1  // crash
	RET

TEXT runtime·rtsigprocmask(SB),NOSPLIT,$0
	// Serenity uses the low 32 bits of the Linux signal mask.
	MOVL	how+0(FP), DX
	MOVQ	new+8(FP), DI
	MOVQ	old+16(FP), BX
	MOVL	$SC_sigprocmask, AX
	SYSCALL
	RET
TEXT runtime·sigreturn__sigaction(SB),NOSPLIT,$0
	RET

// Called by the kernel's signal trampoline using the C ABI. The trampoline
// invokes sigreturn itself once the handler returns.
TEXT runtime·sigtramp(SB),NOSPLIT|TOPFRAME|NOFRAME,$0
	// Transition from C ABI to Go ABI.
	PUSH_REGS_HOST_TO_ABI0()

	// Set up ABIInternal environment: g in R14, cleared X15.
	get_tls(R12)
	MOVQ	g(R12), R14
	PXOR	X15, X15

	// Reserve space for spill slots.
	NOP	SP		// disable vet stack checking
	ADJSP   $24

	// Call into the Go signal handler
	MOVQ	DI, AX	// sig
	MOVQ	SI, BX	// info
	MOVQ	DX, CX	// ctx
	CALL	·sigtrampgo<ABIInternal>(SB)

	ADJSP	$-24

	POP_REGS_HOST_TO_ABI0()
	RET

TEXT runtime·cgoSigtramp(SB),NOSPLIT,$0
	JMP	runtime·sigtramp(SB)

TEXT runtime·sigfwd(SB),NOSPLIT,$0-32
	MOVQ	fn+0(FP),    AX
	MOVL	sig+8(FP),   DI
	MOVQ	info+16(FP), SI
	MOVQ	ctx+24(FP),  DX
	MOVQ	SP, BX		// callee-saved
	ANDQ	$~15, SP     // alignment for x86_64 ABI
	CALL	AX
	MOVQ	BX, SP
	RET

// func tgkill(tgid, tid, sig int)
TEXT runtime·tgkill(SB),NOSPLIT,$0-24
	MOVQ	tid+8(FP), DX
	MOVQ	sig+16(FP), DI
	MOVL	$SC_kill_thread, AX
	SYSCALL
	RET

TEXT runtime·raise(SB),NOSPLIT,$0-4
	MOVL	$SC_gettid, AX
	SYSCALL
	MOVL	AX, DX
	MOVL	sig+0(FP), DI
	MOVL	$SC_kill_thread, AX
	SYSCALL
	RET

TEXT runtime·raiseproc(SB),NOSPLIT,$0-4
	MOVL	$SC_getpid, AX
	SYSCALL
	MOVL	AX, DX
	MOVL	sig+0(FP), DI
	MOVL	$SC_kill, AX
	SYSCALL
	RET

TEXT runtime·setitimer(SB),NOSPLIT,$0
	RET
TEXT runtime·timer_create(SB),NOSPLIT,$0
	MOVL	$-38, ret+24(FP)
	RET
TEXT runtime·timer_settime(SB),NOSPLIT,$0
	MOVL	$-38, ret+24(FP)
	RET
TEXT runtime·timer_delete(SB),NOSPLIT,$0
	MOVL	$-38, ret+8(FP)
	RET
TEXT runtime·access(SB),NOSPLIT,$0
	MOVL	$-38, ret+16(FP)
	RET
TEXT runtime·socket(SB),NOSPLIT,$0
	MOVL	$-38, ret+16(FP)
	RET
TEXT runtime·connect(SB),NOSPLIT,$0
	MOVL	$-38, ret+24(FP)
	RET
TEXT runtime·pipe2(SB),NOSPLIT,$0
	LEAQ	r+8(FP), DX
	MOVL	flags+0(FP), DI
	MOVL	DI, BX
	ANDL	$0x800, DI
	SHRL	$3, DI
	ANDL	$0x80000, BX
	SHRL	$8, BX
	ORL	BX, DI
	MOVL	$SC_pipe, AX
	SYSCALL
	MOVL	AX, errno+16(FP)
	RET
TEXT runtime·callCgoSigaction(SB),NOSPLIT,$16
	MOVQ	sig+0(FP), DI
	MOVQ	new+8(FP), SI
	MOVQ	old+16(FP), DX
	MOVQ	_cgo_sigaction(SB), AX
	MOVQ	SP, BX	// callee-saved
	ANDQ	$~15, SP	// alignment as per amd64 psABI
	CALL	AX
	MOVQ	BX, SP
	MOVL	AX, ret+24(FP)
	RET

TEXT runtime·callCgoMmap(SB),NOSPLIT,$16
	MOVQ	addr+0(FP), DI
	MOVQ	n+8(FP), SI
	MOVL	prot+16(FP), DX
	MOVL	flags+20(FP), CX
	MOVL	fd+24(FP), R8
	MOVL	off+28(FP), R9
	MOVQ	_cgo_mmap(SB), AX
	MOVQ	SP, BX
	ANDQ	$~15, SP	// alignment as per amd64 psABI
	MOVQ	BX, 0(SP)
	CALL	AX
	MOVQ	0(SP), SP
	MOVQ	AX, ret+32(FP)
	RET

TEXT runtime·callCgoMunmap(SB),NOSPLIT,$16-16
	MOVQ	addr+0(FP), DI
	MOVQ	n+8(FP), SI
	MOVQ	_cgo_munmap(SB), AX
	MOVQ	SP, BX
	ANDQ	$~15, SP	// alignment as per amd64 psABI
	MOVQ	BX, 0(SP)
	CALL	AX
	MOVQ	0(SP), SP
	RET
