package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestRunWritesSeveralFilesInPlace(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		filepath.Join(dir, "a.json"): `{"a":1}`,
		filepath.Join(dir, "b.json"): `{"o":{"b":2}}`,
	}
	var args []string
	for path, body := range files {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		args = append(args, path)
	}

	var stdout, stderr bytes.Buffer
	if code := run(append([]string{"--write"}, args...), strings.NewReader(""), &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, stderr.String())
	}

	want := map[string]string{
		filepath.Join(dir, "a.json"): "{ \"a\": 1 }\n",
		filepath.Join(dir, "b.json"): "{\n    \"o\": { \"b\": 2 }\n}\n",
	}
	for path, body := range want {
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != body {
			t.Errorf("%s: got %q, want %q", filepath.Base(path), got, body)
		}
	}
}

func TestRunWriteIsIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	if err := os.WriteFile(path, []byte(`{"o":{"a":1},"b":[1,2]}`), 0o644); err != nil {
		t.Fatal(err)
	}

	var first []byte
	for pass := range 2 {
		var stdout, stderr bytes.Buffer
		if code := run([]string{"-w", path}, strings.NewReader(""), &stdout, &stderr); code != 0 {
			t.Fatalf("pass %d: exit %d, stderr: %s", pass, code, stderr.String())
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if pass == 0 {
			first = got
		} else if !bytes.Equal(first, got) {
			t.Errorf("second pass changed the file\n--- first ---\n%s\n--- second ---\n%s", first, got)
		}
	}
}

func TestRunWritesInPlace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	if err := os.WriteFile(path, []byte(`{"o":{"a":1},"b":2}`), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := run([]string{"-w", path}, strings.NewReader(""), &stdout, &stderr)

	if code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, stderr.String())
	}
	if stdout.Len() != 0 {
		t.Errorf("-w should not write to stdout, got %q", stdout.String())
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := "{\n    \"o\": { \"a\": 1 },\n    \"b\": 2\n}\n"
	if string(got) != want {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}

	// The temporary file used for the swap must not be left behind.
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("expected only the input file to remain, got %d entries", len(entries))
	}
}

func TestRunReportsBadInputWithoutTouchingTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "broken.json")
	const original = `{"a":`
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := run([]string{"-w", path}, strings.NewReader(""), &stdout, &stderr)

	if code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "broken.json") {
		t.Errorf("error should name the file, got %q", stderr.String())
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != original {
		t.Errorf("file was modified despite the error: %q", got)
	}
}

// TestRunLeavesFormattedFilesAlone looks at the time, which tools that watch
// files or decide what to rebuild go by.
func TestRunLeavesFormattedFilesAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	if err := os.WriteFile(path, []byte("{ \"a\": 1 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if code := run([]string{"-w", path}, strings.NewReader(""), &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, stderr.String())
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(old) {
		t.Errorf("the file was written again, its time is now %v", info.ModTime())
	}
}

func TestRunWritesThroughASymlink(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "sub", "target.json")
	if err := os.WriteFile(target, []byte(`{"a":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.json")
	if err := os.Symlink(filepath.Join("sub", "target.json"), link); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("only some users can create symbolic links on Windows: %v", err)
		}
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if code := run([]string{"-w", link}, strings.NewReader(""), &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, stderr.String())
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the link is gone (%v)", err)
	}
	if got, err := os.ReadFile(target); err != nil || string(got) != "{ \"a\": 1 }\n" {
		t.Errorf("the target should be formatted, got %q (%v)", got, err)
	}
	if entries, err := os.ReadDir(filepath.Dir(target)); err != nil || len(entries) != 1 {
		t.Errorf("expected only the target in its folder, got %d entries (%v)", len(entries), err)
	}
}

func TestRunRejectsReadOnlyFiles(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root can write to any file")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "data.json")
	if err := os.WriteFile(path, []byte(`{"a":1}`), 0o444); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if code := run([]string{"-w", path}, strings.NewReader(""), &stdout, &stderr); code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	if got := stderr.String(); !strings.HasPrefix(got, "jrp: ") || !strings.Contains(got, "data.json") || strings.Count(got, "\n") != 1 {
		t.Errorf("expected one line that names the file, got %q", got)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != `{"a":1}` {
		t.Errorf("the file was modified: %q (%v)", got, err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Errorf("expected only the input file to remain, got %d entries (%v)", len(entries), err)
	}
}
