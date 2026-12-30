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

// seekDirectory makes the next ReadDirent call start over after a seek to the
// start. The kernel has no positions within a directory.
func seekDirectory(fd int, offset int64, whence int) error {
	if _, found := directories.Load(fd); !found {
		return nil
	}
	if offset != 0 || whence != 0 {
		return EINVAL
	}
	directories.Delete(fd)
	return nil
}

// The kernel follows a symlink in the last component of a path, but then looks
// for the name of the link next to the target. followLink returns a path whose
// last component is not a symlink. A trailing slash is kept.
func followLink(dirfd int, path string) (string, error) {
	buf := make([]byte, PathMax)
	for range 40 {
		end := len(path)
		for end > 0 && path[end-1] == '/' {
			end--
		}
		n, err := readlinkat(dirfd, path[:end], buf)
		if end == 0 || err != nil {
			return path, nil // Not a symlink. Other errors will show up again.
		}
		target := string(buf[:n])
		if target != "" && target[0] != '/' {
			target = path[:lastSlash(path[:end])+1] + target
		}
		path = target + path[end:]
	}
	return "", ELOOP
}

func lastSlash(s string) int {
	i := len(s) - 1
	for i >= 0 && s[i] != '/' {
		i--
	}
	return i
}

func hasTrailingSlash(path string) bool { return path != "" && path[len(path)-1] == '/' }

// openFile creates the target of a dangling symlink.
func openFile(dirfd int, path string, flags int, mode uint32) (int, error) {
	if flags&(O_CREAT|O_EXCL|O_NOFOLLOW|O_DIRECTORY) == O_CREAT {
		// The kernel decides whether the links may be followed.
		fd, err := openat(dirfd, path, flags&^O_CREAT, mode)
		if err != ENOENT {
			return fd, err
		}
		if path, err = followLink(dirfd, path); err != nil {
			return -1, err
		}
	}
	return openat(dirfd, path, flags, mode)
}

// rmdirPath returns the directory that rmdir(path) removes.
func rmdirPath(path string) (string, error) {
	if !hasTrailingSlash(path) {
		return path, nil
	}
	var st Stat_t
	if err := Lstat(path, &st); err != nil {
		return "", err
	}
	return followLink(_AT_FDCWD, path)
}

// renamePaths handles trailing slashes, which require a directory.
func renamePaths(oldpath, newpath string) (string, string, error) {
	if !hasTrailingSlash(oldpath) && !hasTrailingSlash(newpath) {
		return oldpath, newpath, nil
	}
	var st Stat_t
	err := Lstat(oldpath, &st)
	if err == nil && st.Mode&S_IFMT != S_IFDIR {
		err = ENOTDIR
	}
	if err == nil && hasTrailingSlash(oldpath) {
		oldpath, err = followLink(_AT_FDCWD, oldpath)
	}
	if err == nil && hasTrailingSlash(newpath) {
		if err = Lstat(newpath, &st); err == nil || err == ENOENT {
			newpath, err = followLink(_AT_FDCWD, newpath)
		}
		// The kernel does not accept a slash after a new name.
		for len(newpath) > 1 && hasTrailingSlash(newpath) {
			newpath = newpath[:len(newpath)-1]
		}
	}
	return oldpath, newpath, err
}
