// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

#include "go_asm.h"
#include "go_tls.h"
#include "textflag.h"
#include "sysnum_serenity.h"
#include "cgo/abi_arm64.h"

// System calls take the number in R8 and arguments in R1 to R4.
// They only change R0, which holds the result or a negative errno.

// Serenity execve supplies argc, argv and envp in R0, R1 and R2.
TEXT _rt0_arm64_serenity(SB),NOSPLIT|NOFRAME,$0
	// The kernel maps a static PIE at a randomized address without an
	// interpreter. Resolve R_AARCH64_RELATIVE before accessing Go globals.
env:
	MOVD.P	8(R2), R3
	CBNZ	R3, env
aux:
	LDP.P	16(R2), (R3, R4)
	CBZ	R3, bad
	CMP	$7, R3 // AT_BASE
	BNE	aux
	MOVD	24(R4), R3 // e_entry
	MOVD	$_rt0_arm64_serenity(SB), R5
	SUB	R3, R5 // R5 = load bias
	MOVHU	56(R4), R6 // e_phnum
	MOVD	32(R4), R3 // e_phoff
	ADD	R3, R4
phdr:
	CBZ	R6, bad
	SUB	$1, R6
	MOVWU	(R4), R3
	ADD	$56, R4
	CMP	$2, R3 // PT_DYNAMIC
	BNE	phdr
	MOVD	-40(R4), R4 // p_vaddr
	ADD	R5, R4
	MOVD	ZR, R6 // relocations
	MOVD	ZR, R7 // and their size
dyn:
	LDP.P	16(R4), (R3, R9)
	CBZ	R3, relocate
	CMP	$7, R3 // DT_RELA
	BNE	size
	ADD	R5, R9, R6
	B	dyn
size:
	CMP	$8, R3 // DT_RELASZ
	BNE	dyn
	MOVD	R9, R7
	B	dyn
relocate:
	CBZ	R7, start
	LDP	(R6), (R3, R4)
	CMP	$1027, R4 // R_AARCH64_RELATIVE
	BNE	bad
	MOVD	16(R6), R4
	ADD	R5, R4
	MOVD	R4, (R3)(R5)
	ADD	$24, R6
	SUB	$24, R7
	B	relocate
bad:
	MOVD	$127, R1
	MOVD	$SC_exit, R8
	SVC
start:
	B	runtime·rt0_go(SB)

TEXT runtime·exit(SB),NOSPLIT|NOFRAME,$0-4
	MOVW	code+0(FP), R1
	MOVD	$SC_exit, R8
	SVC
	UNDEF

// func exitThread(wait *atomic.Uint32)
TEXT runtime·exitThread(SB),NOSPLIT|NOFRAME,$0-8
	MOVD	wait+0(FP), R0
	// We're done using the stack.
	STLRW	ZR, (R0)
	MOVD	ZR, R1
	MOVD	ZR, R2
	MOVD	ZR, R3
	MOVD	$SC_exit_thread, R8
	SVC
	UNDEF

TEXT runtime·gettid(SB),NOSPLIT|NOFRAME,$0-4
	MOVD	$SC_gettid, R8
	SVC
	MOVW	R0, ret+0(FP)
	RET

TEXT runtime·getpid(SB),NOSPLIT|NOFRAME,$0-8
	MOVD	$SC_getpid, R8
	SVC
	MOVD	R0, ret+0(FP)
	RET

TEXT runtime·osyield(SB),NOSPLIT|NOFRAME,$0
	MOVD	$SC_yield, R8
	SVC
	RET

TEXT runtime·mapTimePage(SB),NOSPLIT|NOFRAME,$0-8
	MOVD	$SC_map_time_page, R8
	SVC
	MOVD	R0, ret+0(FP)
	RET

// The layout of the kernel's time page, see struct TimePage in
// Kernel/API/TimePage.h. The kernel changes update2 before and update1 after
// the rest of it, so we have to retry if they differ.
#define page_update1 0
#define page_realtime_sec 56
#define page_realtime_nsec 64
#define page_update2 88
#define page_counter 92
#define page_counter_last_read 96
#define page_seconds 104
#define page_ticks 112
#define page_frequency 120
#define COUNTER_ARMV8_VIRTUAL 2

// func walltime() (sec int64, nsec int32)
TEXT runtime·walltime(SB),NOSPLIT,$24-12
	MOVD	runtime·timePage(SB), R1
	CBZ	R1, fallback
retry:
	LDARW	(R1), R2 // page_update1
	MOVD	page_realtime_sec(R1), R3
	MOVD	page_realtime_nsec(R1), R4
	DMB	$0x9 // ISHLD
	MOVWU	page_update2(R1), R5
	CMPW	R2, R5
	BNE	retry
	MOVD	R3, sec+0(FP)
	MOVW	R4, nsec+8(FP)
	RET
fallback:
	MOVD	$0, R1 // CLOCK_REALTIME
	ADD	$8, RSP, R2
	MOVD	$SC_clock_gettime, R8
	SVC
	LDP	8(RSP), (R3, R4)
	MOVD	R3, sec+0(FP)
	MOVW	R4, nsec+8(FP)
	RET

// The results must be the same as those of clock_gettime(CLOCK_MONOTONIC),
// since the kernel uses that for sleeping.
TEXT runtime·nanotime1(SB),NOSPLIT,$24-8
	MOVD	runtime·timePage(SB), R1
	CBZ	R1, fallback
	MOVWU	page_counter(R1), R2
	CMPW	$COUNTER_ARMV8_VIRTUAL, R2
	BNE	fallback
retry:
	LDARW	(R1), R2 // page_update1
	ISB	$15 // Don't read the counter early.
	MRS	CNTVCT_EL0, R3
	MOVD	page_counter_last_read(R1), R4
	SUBS	R4, R3, R3
	CSEL	PL, R3, ZR, R3 // Another CPU's counter can be slightly ahead.
	MOVD	page_ticks(R1), R4
	ADD	R4, R3
	MOVD	page_seconds(R1), R5
	MOVD	page_frequency(R1), R6
	DMB	$0x9 // ISHLD
	MOVWU	page_update2(R1), R7
	CMPW	R2, R7
	BNE	retry
	UDIV	R6, R3, R4
	MSUB	R6, R3, R4, R7 // R7 = R3 - R6*R4
	ADD	R4, R5
	MOVD	$1000000000, R8
	MUL	R8, R7
	UDIV	R6, R7
	MADD	R8, R7, R5, R3 // R3 = R7 + R8*R5
	MOVD	R3, ret+0(FP)
	RET
fallback:
	MOVD	$1, R1 // CLOCK_MONOTONIC
	ADD	$8, RSP, R2
	MOVD	$SC_clock_gettime, R8
	SVC
	LDP	8(RSP), (R3, R4)
	MOVD	$1000000000, R5
	MADD	R5, R4, R3, R3
	MOVD	R3, ret+0(FP)
	RET

TEXT runtime·usleep(SB),NOSPLIT,$56-4
	MOVWU	usec+0(FP), R3
	MOVD	$1000000, R4
	UDIV	R4, R3, R5
	MSUB	R4, R3, R5, R6 // R6 = R3 - R4*R5
	MOVD	$1000, R4
	MUL	R4, R6
	STP	(R5, R6), 32(RSP)
	MOVD	$1, R3 // CLOCK_MONOTONIC, relative
	ADD	$32, RSP, R4
	STP	(R3, R4), 8(RSP)
	MOVD	ZR, 24(RSP)
	ADD	$8, RSP, R1
	MOVD	$SC_clock_nanosleep, R8
	SVC
	RET

TEXT runtime·write1(SB),NOSPLIT|NOFRAME,$0-28
	MOVD	fd+0(FP), R1
	MOVD	p+8(FP), R2
	MOVW	n+16(FP), R3
	MOVD	$SC_write, R8
	SVC
	MOVW	R0, ret+24(FP)
	RET

TEXT runtime·read(SB),NOSPLIT|NOFRAME,$0-28
	MOVW	fd+0(FP), R1
	MOVD	p+8(FP), R2
	MOVW	n+16(FP), R3
	MOVD	$SC_read, R8
	SVC
	MOVW	R0, ret+24(FP)
	RET

// The runtime uses O_RDONLY for system files and O_RDWR for /dev/null.
TEXT runtime·open(SB),NOSPLIT,$40-20
	MOVD	name+0(FP), R3
	MOVD	ZR, R4
length:
	MOVBU	(R3)(R4), R5
	CBZ	R5, done
	ADD	$1, R4
	B	length
done:
	MOVD	$-100, R5
	STP	(R5, R3), 8(RSP)
	MOVW	mode+8(FP), R5
	AND	$3, R5
	ADD	$1, R5
	STP	(R4, R5), 24(RSP)
	ADD	$8, RSP, R1
	MOVD	$SC_open, R8
	SVC
	MOVW	R0, ret+16(FP)
	RET

TEXT runtime·closefd(SB),NOSPLIT|NOFRAME,$0-12
	MOVW	fd+0(FP), R1
	MOVD	$SC_close, R8
	SVC
	MOVW	R0, ret+8(FP)
	RET

// func pipe2(flags int32) (r, w int32, errno int32)
TEXT runtime·pipe2(SB),NOSPLIT|NOFRAME,$0-20
	MOVD	$r+8(FP), R1
	MOVW	flags+0(FP), R3
	AND	$0x800, R3, R2 // O_NONBLOCK
	LSR	$3, R2
	AND	$0x80000, R3 // O_CLOEXEC
	ORR	R3>>8, R2
	MOVD	$SC_pipe, R8
	SVC
	MOVW	R0, errno+16(FP)
	RET

// All runtime mappings can hold goroutine or scheduler stacks.
// Serenity validates the current stack on every system call.
TEXT runtime·sysMmap(SB),NOSPLIT,$72
	MOVD	addr+0(FP), R3
	MOVD	n+8(FP), R4
	STP	(R3, R4), 8(RSP)
	MOVD	ZR, 24(RSP)
	MOVW	prot+16(FP), R3
	MOVW	R3, 32(RSP)
	MOVW	flags+20(FP), R3
	ORR	$0xc0, R3 // MAP_STACK | MAP_NORESERVE
	MOVW	R3, 36(RSP)
	MOVW	fd+24(FP), R3
	MOVWU	off+28(FP), R4
	STP	(R3, R4), 40(RSP)
	STP	(ZR, ZR), 56(RSP)
	ADD	$8, RSP, R1
	MOVD	$SC_mmap, R8
	SVC
	TBNZ	$63, R0, fail
	MOVD	R0, p+32(FP)
	MOVD	ZR, err+40(FP)
	RET
fail:
	NEG	R0, R0
	MOVD	ZR, p+32(FP)
	MOVD	R0, err+40(FP)
	RET

TEXT runtime·sysMunmap(SB),NOSPLIT|NOFRAME,$0
	MOVD	addr+0(FP), R1
	MOVD	n+8(FP), R2
	MOVD	$SC_munmap, R8
	SVC
	RET

TEXT runtime·futex(SB),NOSPLIT,$56
	MOVD	addr+0(FP), R3
	MOVD	R3, 8(RSP)
	MOVW	op+8(FP), R3
	AND	$1, R3
	ADD	$513, R3 // FUTEX_PRIVATE_FLAG | (WAIT=1 or WAKE=2)
	MOVW	val+12(FP), R4
	STPW	(R3, R4), 16(RSP)
	MOVD	ts+16(FP), R3
	MOVD	R3, 24(RSP)
	STP	(ZR, ZR), 32(RSP)
	ADD	$8, RSP, R1
	MOVD	$SC_futex, R8
	SVC
	MOVW	R0, ret+40(FP)
	RET

// SC_create_thread calls threadStart with entry, argument, stack base
// and size. Place the Go entry PC on the new stack and pass m and g in
// the two argument registers. Without cgo the thread pointer is not used.
TEXT runtime·clone(SB),NOSPLIT,$72
	MOVD	$(30<<32 | 1), R3 // normal priority, detached
	STP	(R3, ZR), 8(RSP)
	MOVD	stk+8(FP), R3
	SUB	$16, R3
	MOVD	fn+32(FP), R4
	MOVD	R4, (R3)
	MOVD	gp+24(FP), R5
	SUB	$0x4000, R3, R4 // newosproc0 has no g and doesn't pass the size of the stack.
	CBZ	R5, nog
	MOVD	(g_stack+stack_lo)(R5), R4
nog:
	SUB	R4, R3
	STP	(R3, R4), 24(RSP)
	MOVD	mp+16(FP), R4
	STP	(R4, R5), 40(RSP)
	MOVD	ZR, 56(RSP)
	MOVD	$threadStart<>(SB), R1
	ADD	$8, RSP, R2
	MOVD	$SC_create_thread, R8
	SVC
	MOVW	R0, ret+40(FP)
	RET

TEXT threadStart<>(SB),NOSPLIT|NOFRAME,$0
	MOVD	(RSP), R12
	ADD	$16, RSP
	CBZ	R1, nog
	MOVD	R0, R10
	MOVD	R1, g
	// As on Linux, the new thread inherits the signal mask that newosproc
	// set, so all signals are blocked until minit has set up gsignal.
	MOVD	$SC_gettid, R8
	SVC
	MOVD	R0, m_procid(R10)
	MOVD	R10, g_m(g)
nog:
	BL	(R12)
	// Only a function without a g returns.
	MOVD	ZR, R1
	MOVD	ZR, R2
	MOVD	ZR, R3
	MOVD	$SC_exit_thread, R8
	SVC
	UNDEF

// Serenity has no system call for the CPU affinity, and threads can run on every
// CPU. So return a mask with one bit for each CPU that is online. The mask is
// 8 bytes, which is enough for the 64 CPUs that Serenity supports at most.
//
// func sched_getaffinity(pid, len uintptr, buf *byte) int32
TEXT runtime·sched_getaffinity(SB),NOSPLIT|NOFRAME,$0-28
	MOVD	$SC_sysconf, R8
	MOVD	$2, R1 // _SC_NPROCESSORS_ONLN
	SVC
	CMPW	$0, R0
	BLE	bad
	MOVD	$64, R2
	CMPW	R2, R0
	CSEL	GT, R2, R0, R0
	SUB	R0, R2
	MOVD	$-1, R3
	LSR	R2, R3
	MOVD	buf+16(FP), R1
	MOVD	R3, (R1)
	MOVD	$8, R0
	MOVW	R0, ret+24(FP)
	RET
bad:
	MOVD	$-38, R0 // ENOSYS
	MOVW	R0, ret+24(FP)
	RET

// No cgo, vDSO or CPU profiling yet.
TEXT runtime·sbrk0(SB),NOSPLIT|NOFRAME,$0-8
	MOVD	ZR, ret+0(FP)
	RET
TEXT runtime·madvise(SB),NOSPLIT|NOFRAME,$0
	MOVW	$-38, R0
	MOVW	R0, ret+24(FP)
	RET
TEXT runtime·mincore(SB),NOSPLIT|NOFRAME,$0-28
	MOVW	$-38, R0
	MOVW	R0, ret+24(FP)
	RET
TEXT runtime·vgetrandom1<ABIInternal>(SB),NOSPLIT|NOFRAME,$0-48
	MOVD	$-38, R0
	RET

// func rt_sigaction(sig uintptr, new, old *sigactiont, size uintptr) int32
//
// Convert between Linux's sigaction and Serenity's
// struct { void* handler; uint32_t mask; int flags; }.
// The SA_* values match, except that Serenity has no SA_RESTORER.
TEXT runtime·rt_sigaction(SB),NOSPLIT,$40-36
	STP	(ZR, ZR), 24(RSP)
	MOVD	sig+0(FP), R1
	CMP	$32, R1 // Serenity has no realtime signals.
	BGE	done
	MOVD	ZR, R2
	MOVD	new+8(FP), R4
	CBZ	R4, call
	MOVD	sigactiont_sa_handler(R4), R5
	MOVD	R5, 8(RSP)
	MOVD	sigactiont_sa_mask(R4), R5
	MOVW	R5, 16(RSP)
	MOVD	sigactiont_sa_flags(R4), R5
	AND	$~0x4000000, R5 // SA_RESTORER
	MOVW	R5, 20(RSP)
	ADD	$8, RSP, R2
call:
	ADD	$24, RSP, R3
	MOVD	$SC_sigaction, R8
	SVC
	TBNZ	$63, R0, fail
done:
	MOVD	old+16(FP), R4
	CBZ	R4, ok
	MOVD	24(RSP), R5
	MOVD	R5, sigactiont_sa_handler(R4)
	MOVWU	32(RSP), R5
	MOVD	R5, sigactiont_sa_mask(R4)
	MOVWU	36(RSP), R5
	MOVD	R5, sigactiont_sa_flags(R4)
	MOVD	ZR, sigactiont_sa_restorer(R4)
ok:
	MOVW	ZR, ret+32(FP)
	RET
fail:
	MOVW	R0, ret+32(FP)
	RET

// func sigaltstack(new, old *stackt)
TEXT runtime·sigaltstack(SB),NOSPLIT|NOFRAME,$0-16
	MOVD	new+0(FP), R1
	MOVD	old+8(FP), R2
	MOVD	$SC_sigaltstack, R8
	SVC
	TBZ	$63, R0, 2(PC)
	MOVD	ZR, (ZR) // crash
	RET

TEXT runtime·rtsigprocmask(SB),NOSPLIT|NOFRAME,$0-28
	// Serenity uses the low 32 bits of the Linux signal mask.
	MOVW	how+0(FP), R1
	MOVD	new+8(FP), R2
	MOVD	old+16(FP), R3
	MOVD	$SC_sigprocmask, R8
	SVC
	RET

// Called by the kernel's signal trampoline using the C ABI, with the other
// registers, including g, as in the interrupted code. The trampoline invokes
// sigreturn itself once the handler returns.
TEXT runtime·sigtramp(SB),NOSPLIT|TOPFRAME,$176
	// Save callee-save registers in the case of signal forwarding.
	// Please refer to https://golang.org/issue/31827 .
	SAVE_R19_TO_R28(8*4)
	SAVE_F8_TO_F15(8*14)

	// R0, R1 and R2 already contain sig, info and ctx, respectively.
	MOVD	$runtime·sigtrampgo<ABIInternal>(SB), R3
	BL	(R3)

	// Restore callee-save registers.
	RESTORE_R19_TO_R28(8*4)
	RESTORE_F8_TO_F15(8*14)

	RET

TEXT runtime·cgoSigtramp(SB),NOSPLIT|NOFRAME,$0
	B	runtime·sigtramp(SB)

TEXT runtime·sigfwd(SB),NOSPLIT,$0-32
	MOVW	sig+8(FP), R0
	MOVD	info+16(FP), R1
	MOVD	ctx+24(FP), R2
	MOVD	fn+0(FP), R11
	BL	(R11)
	RET

// func tgkill(tgid, tid, sig int)
TEXT runtime·tgkill(SB),NOSPLIT|NOFRAME,$0-24
	MOVD	tid+8(FP), R1
	MOVD	sig+16(FP), R2
	MOVD	$SC_kill_thread, R8
	SVC
	RET

TEXT runtime·raise(SB),NOSPLIT|NOFRAME,$0-4
	MOVD	$SC_gettid, R8
	SVC
	MOVW	R0, R1
	MOVW	sig+0(FP), R2
	MOVD	$SC_kill_thread, R8
	SVC
	RET

TEXT runtime·raiseproc(SB),NOSPLIT|NOFRAME,$0-4
	MOVD	$SC_getpid, R8
	SVC
	MOVW	R0, R1
	MOVW	sig+0(FP), R2
	MOVD	$SC_kill, R8
	SVC
	RET

TEXT runtime·setitimer(SB),NOSPLIT|NOFRAME,$0-24
	RET
TEXT runtime·timer_create(SB),NOSPLIT|NOFRAME,$0-28
	MOVW	$-38, R0
	MOVW	R0, ret+24(FP)
	RET
TEXT runtime·timer_settime(SB),NOSPLIT|NOFRAME,$0-28
	MOVW	$-38, R0
	MOVW	R0, ret+24(FP)
	RET
TEXT runtime·timer_delete(SB),NOSPLIT|NOFRAME,$0-12
	MOVW	$-38, R0
	MOVW	R0, ret+8(FP)
	RET
TEXT runtime·access(SB),NOSPLIT|NOFRAME,$0-20
	MOVW	$-38, R0
	MOVW	R0, ret+16(FP)
	RET
TEXT runtime·socket(SB),NOSPLIT|NOFRAME,$0-20
	MOVW	$-38, R0
	MOVW	R0, ret+16(FP)
	RET
TEXT runtime·connect(SB),NOSPLIT|NOFRAME,$0-28
	MOVW	$-38, R0
	MOVW	R0, ret+24(FP)
	RET

// Call the function stored in _cgo_sigaction using the GCC calling convention.
TEXT runtime·callCgoSigaction(SB),NOSPLIT,$0
	MOVD	sig+0(FP), R0
	MOVD	new+8(FP), R1
	MOVD	old+16(FP), R2
	MOVD	_cgo_sigaction(SB), R3
	SUB	$16, RSP		// reserve 16 bytes for sp-8 where fp may be saved.
	BL	R3
	ADD	$16, RSP
	MOVW	R0, ret+24(FP)
	RET

// Call the function stored in _cgo_mmap using the GCC calling convention.
// This must be called on the system stack.
TEXT runtime·callCgoMmap(SB),NOSPLIT,$0
	MOVD	addr+0(FP), R0
	MOVD	n+8(FP), R1
	MOVW	prot+16(FP), R2
	MOVW	flags+20(FP), R3
	MOVW	fd+24(FP), R4
	MOVW	off+28(FP), R5
	MOVD	_cgo_mmap(SB), R9
	SUB	$16, RSP		// reserve 16 bytes for sp-8 where fp may be saved.
	BL	R9
	ADD	$16, RSP
	MOVD	R0, ret+32(FP)
	RET

// Call the function stored in _cgo_munmap using the GCC calling convention.
// This must be called on the system stack.
TEXT runtime·callCgoMunmap(SB),NOSPLIT,$0
	MOVD	addr+0(FP), R0
	MOVD	n+8(FP), R1
	MOVD	_cgo_munmap(SB), R9
	SUB	$16, RSP		// reserve 16 bytes for sp-8 where fp may be saved.
	BL	R9
	ADD	$16, RSP
	RET
