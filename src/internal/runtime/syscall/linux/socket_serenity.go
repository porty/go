// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package linux

import "unsafe"

// Kernel/API/POSIX/sys/socket.h uses 32-bit socklen_t and int.
// sockaddr_in and sockaddr_un have the same layout and family numbers
// as on Linux/amd64, as do iovec and the two socket creation flags.
type socketMessage struct {
	name       uintptr
	namelen    uint32
	iov        uintptr
	iovlen     int32
	control    uintptr
	controllen uint32
	flags      int32
}

//go:nosplit
func socketSyscall(num, a, b, c, d, e, f uintptr) int {
	switch num {
	case 20: // LibC writev uses pwritev with a negative offset.
		return native(SC_pwritev, a, b, c, ^uintptr(0))
	case 41, 53: // socket, socketpair
		if a != 1 && a != 2 {
			return -97
		} // EAFNOSUPPORT
		// Serenity selects TCP or UDP by type alone. Reject other protocols
		// so probes for MPTCP do not mistake ordinary TCP for support.
		if a == 2 && c != 0 && (b&255 == 1 && c != 6 || b&255 == 2 && c != 17) {
			return -93
		}
		if a == 1 && b&255 != 1 {
			return -94
		} // LocalSocket only implements streams
		if num == 41 {
			return native(SC_socket, a, b, c, 0)
		}
		p := struct {
			domain, typ, proto int32
			sv                 uintptr
		}{int32(a), int32(b), int32(c), d}
		return native(SC_socketpair, ptr(unsafe.Pointer(&p)), 0, 0, 0)
	case 42, 49: // connect, bind
		if c >= 2 && *(*uint16)(unsafe.Pointer(b)) == 1 && (c == 2 || *(*byte)(unsafe.Pointer(b + 2)) == 0) {
			return -95
		} // no abstract namespace
		if num == 42 {
			return native(SC_connect, a, b, c, 0)
		}
		return native(SC_bind, a, b, c, 0)
	case 43, 288: // accept, accept4
		if num == 43 {
			d = 0
		}
		p := struct {
			addr, length uintptr
			fd, flags    int32
		}{b, c, int32(a), int32(d)}
		return native(SC_accept4, ptr(unsafe.Pointer(&p)), 0, 0, 0)
	case 44, 45, 46, 47:
		return socketIO(num, a, b, c, d, e, f)
	case 48:
		return native(SC_shutdown, a, b, 0, 0)
	case 50:
		return native(SC_listen, a, b, 0, 0)
	case 51, 52:
		sc := uintptr(SC_getsockname)
		if num == 52 {
			sc = SC_getpeername
		}
		p := [3]uintptr{a, b, c}
		return native(sc, ptr(unsafe.Pointer(&p)), 0, 0, 0)
	case 54, 55:
		return socketOption(num, a, b, c, d, e)
	}
	return -38
}

//go:nosplit
func socketIO(num, fd, b, c, flags, addr, length uintptr) int {
	var m socketMessage
	var iov [2]uintptr
	if num == 44 || num == 45 { // sendto, recvfrom
		iov = [2]uintptr{b, c}
		m.iov, m.iovlen = ptr(unsafe.Pointer(&iov)), 1
		m.name = addr
		if num == 44 {
			m.namelen = uint32(length)
		} else if length != 0 {
			m.namelen = *(*uint32)(unsafe.Pointer(length))
		}
	} else {
		m = *(*socketMessage)(unsafe.Pointer(b))
		flags = c
	}
	if flags&^(0x40|0x4000|2|32) != 0 {
		return -95
	}
	nativeFlags := flags&0x40 | (flags&0x4000)>>7 | (flags&2)<<1
	if num == 44 || num == 46 {
		return native(SC_sendmsg, fd, ptr(unsafe.Pointer(&m)), nativeFlags, 0)
	}
	n := native(SC_recvmsg, fd, ptr(unsafe.Pointer(&m)), nativeFlags, 0)
	if n < 0 {
		return n
	}
	if num == 45 {
		if length != 0 {
			*(*uint32)(unsafe.Pointer(length)) = m.namelen
		}
	} else {
		h := (*socketMessage)(unsafe.Pointer(b))
		h.namelen = m.namelen
		*(*uint64)(unsafe.Pointer(b + 40)) = uint64(m.controllen)
		*(*int32)(unsafe.Pointer(b + 48)) = (m.flags&1)<<5 | (m.flags&2)<<2
	}
	// Serenity reports the original datagram length even without MSG_TRUNC.
	if size := (*[2]uintptr)(unsafe.Pointer(m.iov))[1]; flags&32 == 0 && uintptr(n) > size {
		return int(size)
	}
	return n
}

//go:nosplit
func socketOption(num, fd, level, opt, value, size uintptr) int {
	var option int32
	switch level {
	case 1: // SOL_SOCKET. SO_KEEPALIVE and SO_REUSEADDR are kernel stubs.
		switch opt {
		case 2: // SO_REUSEADDR is readable (always disabled), but cannot be set.
			if num == 54 {
				return -92
			}
			option = 8
		case 3:
			option = 2 // SO_TYPE
		case 4:
			option = 3 // SO_ERROR
		case 5:
			option = 15 // SO_DONTROUTE
		case 6:
			option = 12 // SO_BROADCAST
		case 7:
			option = 6 // SO_SNDBUF
		case 8:
			option = 5 // SO_RCVBUF
		case 17:
			option = 4 // SO_PEERCRED
		case 20:
			option = 0 // SO_RCVTIMEO
		case 21:
			option = 1 // SO_SNDTIMEO
		case 25:
			option = 9 // SO_BINDTODEVICE
		case 29:
			option = 11 // SO_TIMESTAMP
		case 30:
			option = 14 // SO_ACCEPTCONN
		default:
			return -92
		}
	case 0: // IPPROTO_IP
		switch opt {
		case 1, 2:
			option = int32(opt) // IP_TOS, IP_TTL
		case 34, 35, 36:
			option = int32(opt - 31) // multicast loop, add/drop membership
		default:
			return -92
		}
	default:
		return -92 // ENOPROTOOPT
	}
	if num == 54 {
		p := struct {
			value             uintptr
			fd, level, option int32
			size              uint32
		}{value, int32(fd), int32(level), option, uint32(size)}
		return native(SC_setsockopt, ptr(unsafe.Pointer(&p)), 0, 0, 0)
	}
	p := struct {
		fd, level, option int32
		value, size       uintptr
	}{int32(fd), int32(level), option, value, size}
	r := native(SC_getsockopt, ptr(unsafe.Pointer(&p)), 0, 0, 0)
	if r == 0 && level == 1 && opt == 4 {
		err := (*uint32)(unsafe.Pointer(value))
		if *err < uint32(len(serenityErrno)) {
			*err = uint32(serenityErrno[*err])
		}
	}
	return r
}
