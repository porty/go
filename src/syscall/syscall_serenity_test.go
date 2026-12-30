// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package syscall_test

import (
	"errors"
	"fmt"
	"internal/testenv"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

func wantErr(t *testing.T, op string, got, want error) {
	t.Helper()
	if !errors.Is(got, want) {
		t.Errorf("%s: got error %v, want %v", op, got, want)
	}
}

// dirContents lists all files below dir.
func dirContents(t *testing.T, dir string) string {
	t.Helper()
	var names []string
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err == nil && path != dir {
			names = append(names, strings.TrimPrefix(path, dir+"/"))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(names, " ")
}

// The kernel looks for the name of a symlink next to its target.
func TestSymlinkInLastComponent(t *testing.T) {
	setup := func(t *testing.T) string {
		dir := t.TempDir()
		for _, d := range []string{"a", "b", "b/dir", "b/dirlink", "b/dirlink/keep"} {
			if err := os.Mkdir(dir+"/"+d, 0o777); err != nil {
				t.Fatal(err)
			}
		}
		for link, target := range map[string]string{
			"a/chain": "missing", "a/missing": "../b/new", "a/abs": dir + "/b/new", "a/dirlink": "../b/dir",
		} {
			if err := os.Symlink(target, dir+"/"+link); err != nil {
				t.Fatal(err)
			}
		}
		return dir
	}
	const before = "a a/abs a/chain a/dirlink a/missing b b/dir b/dirlink b/dirlink/keep"

	t.Run("exists", func(t *testing.T) {
		dir := setup(t)
		link := dir + "/a/missing"
		_, err := syscall.Open(link, syscall.O_CREAT|syscall.O_EXCL|syscall.O_WRONLY, 0o666)
		wantErr(t, "open", err, syscall.EEXIST)
		wantErr(t, "symlink", syscall.Symlink("x", link), syscall.EEXIST)
		wantErr(t, "mkfifo", syscall.Mkfifo(link, 0o666), syscall.EEXIST)
		wantErr(t, "mkdir", syscall.Mkdir(link, 0o777), syscall.EEXIST)
		wantErr(t, "mkdir slash", syscall.Mkdir(link+"/", 0o777), syscall.EEXIST)
		wantErr(t, "rmdir", syscall.Rmdir(dir+"/a/dirlink"), syscall.ENOTDIR)
		wantErr(t, "rename slash", syscall.Rename(link+"/", dir+"/x"), syscall.ENOENT)
		if got := dirContents(t, dir); got != before {
			t.Errorf("got files %s, want %s", got, before)
		}
	})
	for _, link := range []string{"missing", "chain", "abs"} {
		t.Run("create/"+link, func(t *testing.T) {
			dir := setup(t)
			if err := os.WriteFile(dir+"/a/"+link, []byte("data"), 0o666); err != nil {
				t.Fatal(err)
			}
			if b, err := os.ReadFile(dir + "/b/new"); err != nil || string(b) != "data" {
				t.Errorf("target contains %q, %v", b, err)
			}
			if got, want := dirContents(t, dir), before+" b/new"; got != want {
				t.Errorf("got files %s, want %s", got, want)
			}
		})
	}
	t.Run("rmdir slash", func(t *testing.T) {
		dir := setup(t)
		if err := syscall.Rmdir(dir + "/a/dirlink/"); err != nil {
			t.Fatal(err)
		}
		if got, want := dirContents(t, dir), strings.Replace(before, "b/dir ", "", 1); got != want {
			t.Errorf("got files %s, want %s", got, want)
		}
	})
	t.Run("rename slash", func(t *testing.T) {
		dir := setup(t)
		if err := syscall.Rename(dir+"/a/dirlink/", dir+"/b/moved/"); err != nil {
			t.Fatal(err)
		}
		if got, want := dirContents(t, dir), strings.Replace(before, "b/dir ", "", 1)+" b/moved"; got != want {
			t.Errorf("got files %s, want %s", got, want)
		}
	})
}

func TestFlockConversion(t *testing.T) {
	name := filepath.Join(t.TempDir(), "lock")
	var fds [2]int
	for i := range fds {
		fd, err := syscall.Open(name, syscall.O_CREAT|syscall.O_RDWR, 0o666)
		if err != nil {
			t.Fatal(err)
		}
		defer syscall.Close(fd)
		fds[i] = fd
	}
	lock := func(i, how int, want error) {
		t.Helper()
		if err := syscall.Flock(fds[i], how|syscall.LOCK_NB); err != want {
			t.Errorf("flock(%d, %d) = %v, want %v", i, how, err, want)
		}
	}
	lock(0, syscall.LOCK_SH, nil)
	lock(0, syscall.LOCK_SH, nil)
	lock(1, syscall.LOCK_SH, nil)
	lock(1, syscall.LOCK_EX, syscall.EWOULDBLOCK)
	lock(1, syscall.LOCK_UN, nil)
	lock(0, syscall.LOCK_EX, nil)
	lock(1, syscall.LOCK_SH, syscall.EWOULDBLOCK)
	done := make(chan error)
	go func() { done <- syscall.Flock(fds[1], syscall.LOCK_EX) }()
	select {
	case err := <-done:
		t.Fatalf("got a second exclusive lock: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	lock(0, syscall.LOCK_UN, nil)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	lock(0, syscall.LOCK_SH, syscall.EWOULDBLOCK)
}

func TestDirectorySeek(t *testing.T) {
	fd, err := syscall.Open("/", syscall.O_RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.Close(fd)
	buf := make([]byte, 64)
	if n, err := syscall.ReadDirent(fd, buf); err != nil || n == 0 {
		t.Fatalf("ReadDirent = %d, %v", n, err)
	}
	first := slices.Clone(buf)
	if _, err := syscall.Seek(fd, 1, 0); err != syscall.EINVAL {
		t.Errorf("seek to the middle: %v, want EINVAL", err)
	}
	if _, err := syscall.Seek(fd, 0, 0); err != nil {
		t.Fatal(err)
	}
	if n, err := syscall.ReadDirent(fd, buf); err != nil || !slices.Equal(first, buf) {
		t.Errorf("different entries after seek: %d, %v", n, err)
	}
}

func TestUnsupportedClone(t *testing.T) {
	cmd := testenv.Command(t, "/bin/id")
	cmd.SysProcAttr = &syscall.SysProcAttr{Cloneflags: syscall.CLONE_NEWNS}
	wantErr(t, "clone(CLONE_NEWNS)", cmd.Run(), syscall.ENOSYS)
}

func TestTruncatePath(t *testing.T) {
	dir := t.TempDir()
	wantErr(t, "negative", syscall.Truncate(dir, -1), syscall.EINVAL)
	wantErr(t, "directory", syscall.Truncate(dir, 0), syscall.EISDIR)
	if err := syscall.Mkfifo(dir+"/fifo", 0o666); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Truncate(dir+"/fifo", 0); err == nil {
		t.Error("truncating a FIFO succeeded")
	}
}

// The kernel changes credentials for the whole process.
func TestSetCredentials(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER_PROCESS") == "1" {
		check := func(err error) {
			if err != nil {
				fmt.Println(err)
				os.Exit(1)
			}
		}
		check(syscall.Setgroups([]int{7, 8}))
		check(syscall.Setregid(100, 0))
		check(syscall.Setregid(-1, 100))
		check(syscall.Setreuid(0, 100))
		check(syscall.Setreuid(100, 100))
		groups, err := syscall.Getgroups()
		check(err)
		slices.Sort(groups)
		fmt.Println(syscall.Getuid(), syscall.Geteuid(), syscall.Getgid(), syscall.Getegid(), groups)
		if err := syscall.Setuid(0); err != syscall.EPERM {
			fmt.Println("Setuid(0):", err)
		}
		os.Exit(0)
	}
	if os.Getuid() != 0 {
		wantErr(t, "setuid", syscall.Setuid(0), syscall.EPERM)
		wantErr(t, "setgroups", syscall.Setgroups([]int{0}), syscall.EPERM)
		t.Skip("skipping the rest of the test: not root")
	}
	cmd := testenv.Command(t, testenv.Executable(t), "-test.run=^TestSetCredentials$")
	cmd.Env = append(cmd.Environ(), "GO_WANT_HELPER_PROCESS=1")
	out, err := cmd.CombinedOutput()
	if got, want := string(out), "100 100 100 100 [7 8]\n"; err != nil || got != want {
		t.Errorf("got %q, %v, want %q", got, err, want)
	}

	cmd = testenv.Command(t, "/bin/id")
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: 100, Gid: 100, Groups: []uint32{7}}}
	out, err = cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "uid=100") || !strings.Contains(string(out), "gid=100") {
		t.Errorf("id: %q, %v", out, err)
	}
	t.Logf("%s", out)
}

func TestNanosleep(t *testing.T) {
	const d = 20 * time.Millisecond
	left := syscall.NsecToTimespec(int64(d))
	start := time.Now()
	for {
		// A preemption signal may interrupt the sleep.
		err := syscall.Nanosleep(&left, &left)
		if err == nil {
			break
		}
		if err != syscall.EINTR {
			t.Fatal(err)
		}
	}
	if got := time.Since(start); got < d-5*time.Millisecond {
		t.Errorf("slept for %v, want %v", got, d)
	}
}
