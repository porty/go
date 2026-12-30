// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package linux

import "unsafe"

const currentDir = ^uintptr(99)

//go:nosplit
func pathLen(p uintptr) uintptr {
	var n uintptr
	if p != 0 {
		for *(*byte)(unsafe.Pointer(p + n)) != 0 {
			n++
		}
	}
	return n
}

//go:nosplit
func openFlags(f uintptr) uintptr {
	return (f & 3) + 1 | (f&0xfc0)>>3 | (f&0x30000)>>7 | (f&0x80000)>>8 | (f&0x1000)<<1
}

// Convert Serenity's stat (16-bit mode before nlink) to syscall.Stat_t.
//
//go:nosplit
func statFile(fd, path, out, flags uintptr) int {
	var st [16]uintptr
	var r int
	if path == 0 || (flags&0x1000 != 0 && pathLen(path) == 0) {
		r = native(SC_fstat, fd, ptr(unsafe.Pointer(&st)), 0, 0)
	} else {
		p := [4]uintptr{path, pathLen(path), ptr(unsafe.Pointer(&st)), uint32word(fd) | ((1 - (flags >> 8 & 1)) << 32)}
		r = native(SC_stat, ptr(unsafe.Pointer(&p)), 0, 0, 0)
	}
	if r < 0 {
		return r
	}
	dst := (*[18]uintptr)(unsafe.Pointer(out))
	dst[0], dst[1], dst[2] = st[0], st[1], st[3]
	dst[3], dst[4] = st[2]&0xffff|st[4]<<32, st[4]>>32
	for i := 5; i < 16; i++ {
		dst[i] = st[i]
	}
	dst[16], dst[17] = 0, 0
	return 0
}

// The kernel follows a symlink in the last component of a path to create,
// and then uses the name of the link. Callers check for one beforehand.
//
//go:nosplit
func isSymlink(fd, path uintptr) bool {
	var st [16]uintptr
	p := [4]uintptr{path, pathLen(path), ptr(unsafe.Pointer(&st)), uint32word(fd)}
	return native(SC_stat, ptr(unsafe.Pointer(&p)), 0, 0, 0) == 0 && st[2]&0xf000 == 0xa000
}

// There is no path-based truncate in the kernel. O_NONBLOCK keeps this from
// waiting for the reader of a FIFO.
//
//go:nosplit
func truncateFile(path, size uintptr) int {
	if int(size) < 0 {
		return -22
	}
	p := [4]uintptr{currentDir, path, pathLen(path), 0x922} // O_WRONLY|O_NOCTTY|O_NONBLOCK|O_CLOEXEC
	fd := native(SC_open, ptr(unsafe.Pointer(&p)), 0, 0, 0)
	if fd < 0 {
		return fd
	}
	r := native(SC_ftruncate, uintptr(fd), size, 0, 0)
	native(SC_close, uintptr(fd), 0, 0, 0)
	return r
}

// flock via whole-file fcntl record locks
//
//go:nosplit
func flockFile(fd, how uintptr) int {
	lock := [4]uintptr{2} // F_UNLCK for the whole file
	op := how &^ 4
	if op != 1 && op != 2 && op != 8 {
		return -22
	}
	// Like on Linux, converting a lock releases the old one first.
	// Otherwise the kernel would wait for it forever.
	r := native(SC_fcntl, fd, 7, ptr(unsafe.Pointer(&lock)), 0)
	if r < 0 || op == 8 {
		return r
	}
	lock = [4]uintptr{op - 1}
	return native(SC_fcntl, fd, 8-how>>2, ptr(unsafe.Pointer(&lock)), 0)
}

// The special values UTIME_NOW and UTIME_OMIT differ from Linux.
//
//go:nosplit
func setFileTimes(fd, path, times, flags uintptr) int {
	var t [4]uintptr
	if times != 0 {
		t = *(*[4]uintptr)(unsafe.Pointer(times))
		times = ptr(unsafe.Pointer(&t))
		for i := 1; i < 4; i += 2 {
			if t[i] == 1<<30-1 {
				t[i] = ^uintptr(1)
			} else if t[i] == 1<<30-2 {
				t[i] = ^uintptr(0)
			}
		}
	}
	p := [5]uintptr{fd, path, pathLen(path), times, flags}
	return native(SC_utimensat, ptr(unsafe.Pointer(&p)), 0, 0, 0)
}

// Serenity wants the exact number of groups and does not return it.
//
//go:nosplit
func getGroups(n, list uintptr) int {
	count := native(SC_getgroups, 0, 0, 0, 0)
	if n == 0 || count <= 0 {
		return count
	}
	if int32(n) < int32(count) {
		return -22
	}
	if r := native(SC_getgroups, uintptr(count), list, 0, 0); r < 0 {
		return r
	}
	return count
}

//go:nosplit
func uint32word(v uintptr) uintptr { return uintptr(uint32(v)) }

//go:nosplit
func waitChild(pid, status, options uintptr) int {
	var info [12]int32
	id := uintptr(2)
	if int32(pid) == -1 {
		id = 1
	}
	p := [3]uintptr{id | pid<<32, ptr(unsafe.Pointer(&info)), options | 4}
	if r := native(SC_waitid, ptr(unsafe.Pointer(&p)), 0, 0, 0); r < 0 {
		return r
	}
	if status != 0 {
		s := info[8]
		if info[1] == 0 {
			s <<= 8
		}
		*(*int32)(unsafe.Pointer(status)) = s
	}
	return int(info[3])
}

// The caller has forked, so it can assemble argv and envp without allocating
// Go storage or taking locks shared with other goroutines.
//
//go:nosplit
func execFile(path, argv, env uintptr) int {
	const size = 1 << 20
	m := [8]uintptr{0, size, 0, 3 | 0x22<<32, 0xffffffff}
	base := native(SC_mmap, ptr(unsafe.Pointer(&m)), 0, 0, 0)
	if base < 0 {
		return base
	}
	p := [6]uintptr{path, pathLen(path)}
	pos := uintptr(base)
	r := -7 // E2BIG
	for i := 2; i <= 4; i += 2 {
		p[i] = pos
		for {
			item := *(*uintptr)(unsafe.Pointer(argv))
			if item == 0 {
				break
			}
			if pos+16 > uintptr(base)+size {
				native(SC_munmap, uintptr(base), size, 0, 0)
				return r
			}
			*(*[2]uintptr)(unsafe.Pointer(pos)) = [2]uintptr{item, pathLen(item)}
			pos += 16
			argv += 8
			p[i+1]++
		}
		argv = env
	}
	r = native(SC_execve, ptr(unsafe.Pointer(&p)), 0, 0, 0)
	native(SC_munmap, uintptr(base), size, 0, 0)
	return r
}

//go:nosplit
func fileSyscall(num, a, b, c, d, e, f uintptr) int {
	var p [6]uintptr
	switch num {
	case 0: // read
		return native(SC_read, a, b, c, 0)
	case 1: // write
		return native(SC_write, a, b, c, 0)
	case 2, 257: // open, openat
		if num == 2 {
			a, b, c, d = currentDir, a, b, c
		}
		p[0] = a
		p[1] = b
		p[2] = pathLen(b)
		p[3] = openFlags(c) | d<<32
		if c&0xc0 == 0xc0 && isSymlink(a, b) { // O_CREAT|O_EXCL
			return -17
		}
		return native(SC_open, ptr(unsafe.Pointer(&p)), 0, 0, 0)
	case 3: // close
		return native(SC_close, a, 0, 0, 0)
	case 4, 6: // stat, lstat
		return statFile(currentDir, a, b, (num-4)<<7)
	case 5: // fstat
		return statFile(a, 0, b, 0)
	case 262: // newfstatat
		return statFile(a, b, c, d)
	case 7, 271: // poll, ppoll
		p[0], p[1] = a, b
		if num == 271 {
			if d != 0 {
				return -38
			}
			p[2] = c
		} else if int32(c) >= 0 {
			ms := uint32word(c)
			p[4], p[5] = ms/1000, (ms%1000)*1000000
			p[2] = ptr(unsafe.Pointer(&p[4]))
		}
		return native(SC_poll, ptr(unsafe.Pointer(&p)), 0, 0, 0)
	case 8:
		off := b
		if r := native(SC_lseek, a, ptr(unsafe.Pointer(&off)), c, 0); r < 0 {
			return r
		}
		return int(off)
	case 17: // pread64
		return native(SC_pread, a, b, c, d)
	case 18: // pwrite64
		v := [2]uintptr{b, c}
		return native(SC_pwritev, a, ptr(unsafe.Pointer(&v)), 1, d)
	case 21, 269, 439: // access, faccessat, faccessat2
		if num == 21 {
			a, b, c, d = currentDir, a, b, 0
		}
		p[0] = a
		p[1] = b
		p[2] = pathLen(b)
		// Serenity AT_EACCESS is 0x400, Linux uses 0x200.
		if d&0x200 != 0 {
			d = d&^0x200 | 0x400
		}
		p[3] = uint32word(c) | d<<32
		return native(SC_faccessat, ptr(unsafe.Pointer(&p)), 0, 0, 0)
	case 22, 293: // pipe, pipe2
		return native(SC_pipe, a, openFlags(b)&0x900, 0, 0)
	case 32: // dup
		return native(SC_fcntl, a, 0, 0, 0)
	case 33, 292: // dup2, dup3
		r := native(SC_dup2, a, b, 0, 0)
		if r >= 0 && c&0x80000 != 0 {
			r = native(SC_fcntl, b, 2, 1, 0)
		}
		if r < 0 {
			return r
		}
		return int(b)
	case 35: // nanosleep
		p[0] = 1 // CLOCK_MONOTONIC, relative
		p[1] = a
		p[2] = b
		return native(SC_clock_nanosleep, ptr(unsafe.Pointer(&p)), 0, 0, 0)
	case 39: // getpid
		return native(SC_getpid, 0, 0, 0, 0)
	case 56: // clone
		// Only fork, with or without CLONE_VM and CLONE_VFORK.
		if a&^0x41ff != 0 || b != 0 {
			return -38
		}
		return native(SC_fork, 0, 0, 0, 0)
	case 60, 231: // exit, exit_group
		return native(SC_exit, a, 0, 0, 0)
	case 186: // gettid
		return native(SC_gettid, 0, 0, 0, 0)
	case 59: // execve
		return execFile(a, b, c)
	case 61: // wait4
		return waitChild(a, b, c)
	case 62: // kill
		return native(SC_kill, a, b, 0, 0)
	case 63: // uname, without the domain name
		r := native(SC_uname, a, 0, 0, 0)
		if r == 0 {
			for i := uintptr(5 * 65); i < 6*65; i++ {
				*(*byte)(unsafe.Pointer(a + i)) = 0
			}
		}
		return r
	case 72: // fcntl
		switch b {
		case 0, 1, 2, 3, 4:
		case 5, 6, 7: // F_GETLK, F_SETLK, F_SETLKW use the same struct flock
			b++
		case 1030:
			b = 9
		default:
			return -38
		}
		if b == 4 {
			c = openFlags(c) &^ 3
		}
		r := native(SC_fcntl, a, b, c, 0)
		if r >= 0 && b == 3 {
			return ((r & 3) - 1) | (r&0x1f8)<<3 | (r&0x600)<<7 | (r&0x800)<<8
		}
		return r
	case 73: // flock via whole-file fcntl record locks
		return flockFile(a, b)
	case 74, 75: // fsync, fdatasync
		return native(SC_fsync, a, 0, 0, 0)
	case 76: // truncate
		return truncateFile(a, b)
	case 77: // ftruncate
		return native(SC_ftruncate, a, b, 0, 0)
	case 79: // getcwd
		r := native(SC_getcwd, a, b, 0, 0)
		if r > int(b) {
			return -34
		}
		return r
	case 80: // chdir
		return native(SC_chdir, a, pathLen(a), 0, 0)
	case 81: // fchdir
		return native(SC_fchdir, a, 0, 0, 0)
	case 82, 264: // rename, renameat
		if num == 82 {
			a, b, c, d = currentDir, a, currentDir, b
		}
		p[0] = a
		p[1] = b
		p[2] = pathLen(b)
		p[3] = c
		p[4] = d
		p[5] = pathLen(d)
		return native(SC_rename, ptr(unsafe.Pointer(&p)), 0, 0, 0)
	case 83, 258: // mkdir, mkdirat
		if num == 83 {
			a, b, c = currentDir, a, b
		}
		return native(SC_mkdir, a, b, pathLen(b), c)
	case 84, 87, 263: // rmdir, unlink, unlinkat
		if num != 263 {
			a, b, c = currentDir, a, 0
			if num == 84 {
				c = 0x200
			}
		}
		if c&0x200 != 0 && isSymlink(a, b) {
			return -20
		}
		return native(SC_unlink, a, b, pathLen(b), c)
	case 86, 265: // link, linkat
		if num == 265 {
			if int32(a) != -100 || int32(c) != -100 || e != 0 {
				return -38
			}
			a, b = b, d
		}
		p[0] = a
		p[1] = pathLen(a)
		p[2] = b
		p[3] = pathLen(b)
		return native(SC_link, ptr(unsafe.Pointer(&p)), 0, 0, 0)
	case 88, 266: // symlink, symlinkat
		if num == 88 {
			b, c = currentDir, b
		}
		if isSymlink(b, c) {
			return -17
		}
		p[0] = a
		p[1] = pathLen(a)
		p[2] = c
		p[3] = pathLen(c)
		p[4] = b
		return native(SC_symlink, ptr(unsafe.Pointer(&p)), 0, 0, 0)
	case 89, 267: // readlink, readlinkat
		if num == 89 {
			a, b, c, d = currentDir, a, b, c
		}
		p[0] = b
		p[1] = pathLen(b)
		p[2] = c
		p[3] = d
		p[4] = a
		r := native(SC_readlink, ptr(unsafe.Pointer(&p)), 0, 0, 0)
		if r > int(d) {
			return int(d)
		}
		return r
	case 90, 268, 452: // chmod, fchmodat, fchmodat2
		if num == 90 {
			a, b, c = currentDir, a, b
		}
		if num != 452 {
			d = 0
		}
		if d&^0x100 != 0 {
			return -22
		}
		if d != 0 && isSymlink(a, b) {
			return -95 // Linux does not change the mode of a symlink.
		}
		p[0] = a
		p[1] = b
		p[2] = pathLen(b)
		p[3] = c&0xffff | (1-d>>8)<<32
		return native(SC_chmod, ptr(unsafe.Pointer(&p)), 0, 0, 0)
	case 91: // fchmod
		return native(SC_fchmod, a, b, 0, 0)
	case 92, 94, 260: // chown, lchown, fchownat
		if num != 260 {
			a, b, c, d, e = currentDir, a, b, c, (num-92)<<7
		}
		if e&^0x100 != 0 {
			return -22
		}
		p[0] = b
		p[1] = pathLen(b)
		p[2] = uint32word(c) | d<<32
		p[3] = uint32word(a) | (1-e>>8)<<32
		return native(SC_chown, ptr(unsafe.Pointer(&p)), 0, 0, 0)
	case 93: // fchown
		return native(SC_fchown, a, b, c, 0)
	case 95: // umask
		return native(SC_umask, a, 0, 0, 0)
	case 133, 259: // mknod, mknodat
		if num == 133 {
			a, b, c, d = currentDir, a, b, c
		}
		if isSymlink(a, b) {
			return -17
		}
		p[0] = b
		p[1] = pathLen(b)
		p[2] = c & 0xffff
		p[3] = d
		p[4] = a
		return native(SC_mknod, ptr(unsafe.Pointer(&p)), 0, 0, 0)
	case 217: // getdents64
		return native(SC_get_dir_entries, a, b, c, 0)
	case 280: // utimensat
		return setFileTimes(a, b, c, d)
	case 285: // fallocate
		if b != 0 {
			return -95
		}
		return native(SC_posix_fallocate, a, c, d, 0)
	case 318: // getrandom
		return native(SC_getrandom, a, b, c, 0)
	}
	return idSyscall(num, a, b, c)
}

// The kernel's setreuid and setregid reject every ID. Like on Linux, the saved
// ID becomes the effective one if that differs from the old real ID.
//
//go:nosplit
func setRealEffective(get, set uintptr, r, e uint32) int {
	var id [3]uint32
	p := ptr(unsafe.Pointer(&id))
	if err := native(get, p, p+4, p+8, 0); err < 0 {
		return err
	}
	saved := ^uint32(0)
	if r != ^uint32(0) || e != ^uint32(0) && e != id[0] {
		saved = e
		if e == ^uint32(0) {
			saved = id[1]
		}
	}
	return native(set, uintptr(r), uintptr(e), uintptr(saved), 0)
}

// All threads of a process share these IDs, unlike on Linux.
//
//go:nosplit
func idSyscall(num, a, b, c uintptr) int {
	switch num {
	case 102: // getuid
		return native(SC_getuid, 0, 0, 0, 0)
	case 104: // getgid
		return native(SC_getgid, 0, 0, 0, 0)
	case 105: // setuid
		return native(SC_setuid, a, 0, 0, 0)
	case 106: // setgid
		return native(SC_setgid, a, 0, 0, 0)
	case 107: // geteuid
		return native(SC_geteuid, 0, 0, 0, 0)
	case 108: // getegid
		return native(SC_getegid, 0, 0, 0, 0)
	case 109: // setpgid
		return native(SC_setpgid, a, b, 0, 0)
	case 110: // getppid
		return native(SC_getppid, 0, 0, 0, 0)
	case 111: // getpgrp
		return native(SC_getpgrp, 0, 0, 0, 0)
	case 112: // setsid
		return native(SC_setsid, 0, 0, 0, 0)
	case 113: // setreuid
		return setRealEffective(SC_getresuid, SC_setresuid, uint32(a), uint32(b))
	case 114: // setregid
		return setRealEffective(SC_getresgid, SC_setresgid, uint32(a), uint32(b))
	case 115: // getgroups
		return getGroups(a, b)
	case 116: // setgroups
		return native(SC_setgroups, a, b, 0, 0)
	case 117: // setresuid
		return native(SC_setresuid, a, b, c, 0)
	case 118: // getresuid
		return native(SC_getresuid, a, b, c, 0)
	case 119: // setresgid
		return native(SC_setresgid, a, b, c, 0)
	case 120: // getresgid
		return native(SC_getresgid, a, b, c, 0)
	case 121: // getpgid
		return native(SC_getpgid, a, 0, 0, 0)
	case 124: // getsid
		return native(SC_getsid, a, 0, 0, 0)
	}
	return -38
}
