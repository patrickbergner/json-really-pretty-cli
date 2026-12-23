package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// TestRunKeepsPermissionsAndAttributes uses a file that has permissions of its
// own instead of the ones of its folder, as one with a password in it should.
func TestRunKeepsPermissionsAndAttributes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "secret.json")
	if err := os.WriteFile(path, []byte(`{"password":"x"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	icacls := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("icacls", append([]string{path}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("icacls: %v\n%s", err, out)
		}
		return string(out)
	}
	icacls("/inheritance:r", "/grant:r", os.Getenv("USERDOMAIN")+`\`+os.Getenv("USERNAME")+":(F)")
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.SetFileAttributes(name, syscall.FILE_ATTRIBUTE_HIDDEN); err != nil {
		t.Fatal(err)
	}
	permissions := icacls()

	var stdout, stderr bytes.Buffer
	if code := run([]string{"-w", path}, strings.NewReader(""), &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, stderr.String())
	}

	if got, err := os.ReadFile(path); err != nil || string(got) != "{ \"password\": \"x\" }\n" {
		t.Errorf("got %q (%v)", got, err)
	}
	if got := icacls(); got != permissions {
		t.Errorf("the permissions changed from\n%s\nto\n%s", permissions, got)
	}
	if attributes, err := syscall.GetFileAttributes(name); err != nil || attributes&syscall.FILE_ATTRIBUTE_HIDDEN == 0 {
		t.Errorf("the file is not hidden anymore (%v)", err)
	}
}

func TestRunWritesToLongPaths(t *testing.T) {
	dir := filepath.Join(t.TempDir(), strings.Repeat("a", 120), strings.Repeat("b", 120))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Skip(err)
	}
	path := filepath.Join(dir, "data.json")
	if err := os.WriteFile(path, []byte("[ 1 ]"), 0o644); err != nil {
		t.Skip(err)
	}

	var stdout, stderr bytes.Buffer
	if code := run([]string{"-w", path}, strings.NewReader(""), &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, stderr.String())
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "[1]\n" {
		t.Errorf("got %q (%v)", got, err)
	}
}
