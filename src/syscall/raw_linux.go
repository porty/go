// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !serenity

package syscall

func rawSyscallNoError(trap, a1, a2, a3 uintptr) (r1, r2 uintptr)
func rawVforkSyscall(trap, a1, a2, a3 uintptr) (r1 uintptr, err Errno)

func ReadDirent(fd int, buf []byte) (n int, err error) {
	return Getdents(fd, buf)
}

func forgetDirectory(fd int) {}

func seekDirectory(fd int, offset int64, whence int) error { return nil }

func openFile(dirfd int, path string, flags int, mode uint32) (fd int, err error) {
	return openat(dirfd, path, flags, mode)
}

func rmdirPath(path string) (string, error) { return path, nil }

func renamePaths(oldpath, newpath string) (string, string, error) { return oldpath, newpath, nil }
