// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package runtime

import (
	"internal/runtime/atomic"
	"internal/runtime/syscall/linux"
	"unsafe"
)

// Serenity's OpenFileDescriptions::max_open() is FD_SETSIZE.
const pollLimit = 1024
const (
	pollIn        = 1
	pollOut       = 4
	pollException = 8 | 16 | 32 // POLLERR, POLLHUP, POLLNVAL
)

type pollFD struct {
	fd              int32
	events, revents int16
}

type pollSet struct {
	fds  [pollLimit]pollFD
	tags [pollLimit]taggedPointer
}

var (
	pollLock  mutex
	pollSlots [pollLimit]struct {
		pd     *pollDesc
		events int16
	}
	pollReader, pollWriter int32 = -1, -1
	pollWake               atomic.Uint32
	// The scheduler allows only one blocking poll. Opportunistic polls
	// share a second snapshot so they never wait behind the blocking poll.
	blockingSet, quickSet pollSet
	quickBusy             atomic.Uint32
)

func netpollinit() {
	r, w, err := nonblockingPipe()
	if err != 0 {
		throw("runtime: netpoll pipe")
	}
	pollReader, pollWriter = r, w
}

func netpollIsPollDescriptor(fd uintptr) bool {
	return fd == uintptr(pollReader) || fd == uintptr(pollWriter)
}

func netpollopen(fd uintptr, pd *pollDesc) uintptr {
	if fd >= pollLimit {
		return 22
	}
	lock(&pollLock)
	if pollSlots[fd].pd != nil {
		unlock(&pollLock)
		return 17
	}
	pollSlots[fd].pd = pd
	unlock(&pollLock)
	return 0
}

func netpollclose(fd uintptr) uintptr {
	lock(&pollLock)
	slot := &pollSlots[fd]
	armed := slot.events != 0
	slot.pd, slot.events = nil, 0
	unlock(&pollLock)
	if armed {
		netpollBreak()
	}
	return 0
}

func netpollarm(pd *pollDesc, mode int) {
	lock(&pollLock)
	slot := &pollSlots[pd.fd]
	if mode == 'r' {
		slot.events |= pollIn
	} else {
		slot.events |= pollOut
	}
	unlock(&pollLock)
	netpollBreak()
}

func netpollBreak() {
	if !pollWake.CompareAndSwap(0, 1) {
		return
	}
	var b byte
	for {
		n := write(uintptr(pollWriter), noescape(unsafe.Pointer(&b)), 1)
		if n == 1 || n == -_EAGAIN {
			return
		}
		if n != -_EINTR {
			throw("runtime: netpoll pipe write")
		}
	}
}

//go:nowritebarrierrec
func netpoll(delay int64) (gList, int32) {
	set := &blockingSet
	if delay == 0 {
		if !quickBusy.CompareAndSwap(0, 1) {
			return gList{}, 0
		}
		set = &quickSet
	}
	set.fds[0] = pollFD{fd: pollReader, events: pollIn}
	n := 1
	lock(&pollLock)
	for i := range pollSlots {
		s := &pollSlots[i]
		if s.events == 0 {
			continue
		}
		set.fds[n] = pollFD{fd: int32(i), events: s.events}
		set.tags[n] = taggedPointerPack(unsafe.Pointer(s.pd), s.pd.fdseq.Load())
		n++
	}
	unlock(&pollLock)

	var ts timespec
	var timeout uintptr
	if delay >= 0 {
		ts.setNsec(delay)
		timeout = uintptr(unsafe.Pointer(&ts))
	}
	_, _, err := linux.Syscall6(linux.SYS_PPOLL, uintptr(unsafe.Pointer(&set.fds[0])), uintptr(n), timeout, 0, 0, 0)
	if err != 0 && err != _EINTR {
		println("poll errno", err)
		throw("runtime: poll failed")
	}
	var list gList
	var delta int32
	if err == 0 {
		if delay != 0 && set.fds[0].revents != 0 {
			var b byte
			for read(pollReader, noescape(unsafe.Pointer(&b)), 1) == -_EINTR {
			}
			pollWake.Store(0)
		}
		lock(&pollLock)
		for i := 1; i < n; i++ {
			p := &set.fds[i]
			if p.revents == 0 {
				continue
			}
			s := &pollSlots[p.fd]
			// A close and descriptor reuse can race the kernel snapshot.
			tag := set.tags[i]
			if s.pd == nil || unsafe.Pointer(s.pd) != tag.pointer() || s.pd.fdseq.Load() != tag.tag() {
				continue
			}
			ready := p.revents
			if ready&pollException != 0 {
				ready = p.events
			}
			ready &= s.events & p.events
			s.events &^= ready
			var mode int32
			if ready&pollIn != 0 {
				mode += 'r'
			}
			if ready&pollOut != 0 {
				mode += 'w'
			}
			if mode != 0 {
				delta += netpollready(&list, s.pd, mode)
			}
		}
		unlock(&pollLock)
	}
	if delay == 0 {
		quickBusy.Store(0)
	}
	return list, delta
}
