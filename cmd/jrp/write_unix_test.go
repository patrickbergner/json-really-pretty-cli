//go:build unix

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestRunKeepsOwnerAndPermissions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	if err := os.WriteFile(path, []byte(`{"a":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if os.Getuid() == 0 { // nobody else can set this up, or undo it by accident
		if err := os.Chown(path, 1234, 5678); err != nil {
			t.Fatal(err)
		}
	}
	status := func() (mode os.FileMode, uid, gid int) {
		t.Helper()
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		stat := info.Sys().(*syscall.Stat_t)
		return info.Mode(), int(stat.Uid), int(stat.Gid)
	}

	for _, mode := range []os.FileMode{0o600, 0o640, 0o664, 0o755} {
		// The mode is set afterwards, as the umask limits what WriteFile can do.
		if err := os.WriteFile(path, []byte(`{"a":1}`), 0); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
		_, uid, gid := status()
		var stdout, stderr bytes.Buffer
		if code := run([]string{"-w", path}, strings.NewReader(""), &stdout, &stderr); code != 0 {
			t.Fatalf("exit %d, stderr: %s", code, stderr.String())
		}
		newMode, newUID, newGID := status()
		if newMode != mode {
			t.Errorf("mode %v became %v", mode, newMode)
		}
		if newUID != uid || newGID != gid {
			t.Errorf("owner %d:%d became %d:%d", uid, gid, newUID, newGID)
		}
	}
}

func TestRunRejectsWritingToAPipe(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pipe")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Skip(err)
	}
	if err := writeInPlace(path, []byte("1\n")); err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Errorf("got %v", err)
	}
	if info, err := os.Lstat(path); err != nil || info.Mode()&os.ModeNamedPipe == 0 {
		t.Errorf("the pipe is gone (%v)", err)
	}
}
