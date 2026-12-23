package main

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestRunFormatsStdin(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := run(nil, strings.NewReader(`{"a":1,"b":[2,3]}`), &stdout, &stderr)

	if code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, stderr.String())
	}
	if want := "{ \"a\": 1, \"b\": [2, 3] }\n"; stdout.String() != want {
		t.Errorf("got %q, want %q", stdout.String(), want)
	}
}

// TestRunFlags checks that every flag reaches the formatter, in both its short
// and its long spelling.
func TestRunFlags(t *testing.T) {
	tests := []struct {
		name  string
		args  []string
		stdin string
		want  string
	}{
		{"no flags", nil, `{"a":1,"b":[2,3]}`, "{ \"a\": 1, \"b\": [2, 3] }\n"},
		{"explicit stdin", []string{"-"}, `{"a":1}`, "{ \"a\": 1 }\n"},

		{"indent short", []string{"-i", "2"}, `{"o":{"a":1}}`, "{\n  \"o\": { \"a\": 1 }\n}\n"},
		{"indent long", []string{"--indent=2"}, `{"o":{"a":1}}`, "{\n  \"o\": { \"a\": 1 }\n}\n"},
		{"indent zero", []string{"-i", "0"}, `{"o":{"a":1}}`, "{\n\"o\": { \"a\": 1 }\n}\n"},

		{"tab short", []string{"-t"}, `{"o":{"a":1}}`, "{\n\t\"o\": { \"a\": 1 }\n}\n"},
		{"tab long", []string{"--tab"}, `{"o":{"a":1}}`, "{\n\t\"o\": { \"a\": 1 }\n}\n"},
		{"tab beats indent", []string{"-i", "2", "-t"}, `{"o":{"a":1}}`, "{\n\t\"o\": { \"a\": 1 }\n}\n"},

		{"max width short", []string{"-x", "20"}, `{"a":1,"b":[2,3]}`, "{\n    \"a\": 1,\n    \"b\": [2, 3]\n}\n"},
		{"max width long", []string{"--max-width=20"}, `{"a":1,"b":[2,3]}`, "{\n    \"a\": 1,\n    \"b\": [2, 3]\n}\n"},
		{"max width zero disables", []string{"-x", "0"}, `{"a":1,"b":[2,3]}`, "{ \"a\": 1, \"b\": [2, 3] }\n"},

		{"max items short", []string{"-n", "1"}, `{"a":1,"b":[2,3]}`, "{\n    \"a\": 1,\n    \"b\": [\n        2,\n        3\n    ]\n}\n"},
		{"max items long", []string{"--max-items=1"}, `{"a":1,"b":[2,3]}`, "{\n    \"a\": 1,\n    \"b\": [\n        2,\n        3\n    ]\n}\n"},
		{"max items zero disables", []string{"-n", "0"}, `{"a":1,"b":[2,3]}`, "{ \"a\": 1, \"b\": [2, 3] }\n"},

		{"tight braces short", []string{"-b"}, `{"a":1}`, "{\"a\": 1}\n"},
		{"tight braces long", []string{"--tight-braces"}, `{"a":1}`, "{\"a\": 1}\n"},

		{"padded brackets short", []string{"-p"}, `{"a":[1]}`, "{ \"a\": [ 1 ] }\n"},
		{"padded brackets long", []string{"--padded-brackets"}, `{"a":[1]}`, "{ \"a\": [ 1 ] }\n"},

		{"sort keys short", []string{"-s"}, `{"b":1,"a":2}`, "{ \"a\": 2, \"b\": 1 }\n"},
		{"sort keys long", []string{"--sort-keys"}, `{"b":1,"a":2}`, "{ \"a\": 2, \"b\": 1 }\n"},

		{"lines short", []string{"-l"}, "{\"a\":1}\n[2]\n", "{ \"a\": 1 }\n[2]\n"},
		{"lines long", []string{"--lines"}, "{\"a\":1}\n[2]\n", "{ \"a\": 1 }\n[2]\n"},

		{"flags combine", []string{"-s", "-b", "-p", "-i", "2"}, `{"b":{"z":1,"y":2},"a":[1]}`,
			"{\n  \"a\": [ 1 ],\n  \"b\": {\"y\": 2, \"z\": 1}\n}\n"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run(tc.args, strings.NewReader(tc.stdin), &stdout, &stderr)
			if code != 0 {
				t.Fatalf("exit %d, stderr: %s", code, stderr.String())
			}
			if stdout.String() != tc.want {
				t.Errorf("got\n%q\nwant\n%q", stdout.String(), tc.want)
			}
		})
	}
}

func TestRunPrintsVersion(t *testing.T) {
	for _, arg := range []string{"-v", "--version"} {
		t.Run(arg, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := run([]string{arg}, strings.NewReader("not json"), &stdout, &stderr); code != 0 {
				t.Fatalf("exit %d, stderr: %s", code, stderr.String())
			}
			if want := "jrp dev\n"; stdout.String() != want {
				t.Errorf("got %q, want %q", stdout.String(), want)
			}
		})
	}
}

func TestRunPrintsHelp(t *testing.T) {
	for _, arg := range []string{"-h", "--help"} {
		t.Run(arg, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := run([]string{arg}, strings.NewReader(""), &stdout, &stderr); code != 0 {
				t.Errorf("asking for help is not a failure, got exit %d", code)
			}
			if stdout.String() != usage {
				t.Errorf("help should print the usage, got %q", stdout.String())
			}
			if stderr.Len() != 0 {
				t.Errorf("help should not write to stderr, got %q", stderr.String())
			}
		})
	}
}

// TestReleaseReadmeHasTheUsage keeps the readme in the release packages from
// falling behind the help message.
func TestReleaseReadmeHasTheUsage(t *testing.T) {
	readme, err := os.ReadFile("../../dist/readme.txt")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(readme), usage) {
		t.Error("dist/readme.txt should start with the text of jrp --help")
	}
}

func TestRunRejectsBadFlags(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		wantMsg string
	}{
		{"unknown flag", []string{"--nope"}, "flag provided but not defined"},
		{"non numeric indent", []string{"-i", "wide"}, "invalid value"},
		{"negative indent", []string{"-i", "-1"}, "cannot be negative"},
		{"negative max width", []string{"-x", "-1"}, "cannot be negative"},
		{"negative max items", []string{"-n", "-1"}, "cannot be negative"},
		{"indent beyond reason", []string{"-i", "9223372036854775807"}, "cannot be more than 100"},
		{"write and check", []string{"-w", "-c", "x.json"}, "cannot be combined"},
		{"lines and write", []string{"-l", "-w", "x.json"}, "cannot be combined"},
		{"lines and check", []string{"-l", "-c", "x.json"}, "cannot be combined"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := run(tc.args, strings.NewReader(`{"a":1}`), &stdout, &stderr); code != 1 {
				t.Errorf("exit %d, want 1", code)
			}
			if !strings.Contains(stderr.String(), tc.wantMsg) {
				t.Errorf("got %q, want it to contain %q", stderr.String(), tc.wantMsg)
			}
			if stdout.Len() != 0 {
				t.Errorf("nothing should have been written, got %q", stdout.String())
			}
		})
	}
}

func TestRunFormatsSeveralFilesToStdout(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "first.json")
	second := filepath.Join(dir, "second.json")
	for path, body := range map[string]string{first: `{"a":1}`, second: `[2,3]`} {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	var stdout, stderr bytes.Buffer
	code := run([]string{first, second}, strings.NewReader(""), &stdout, &stderr)

	if code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, stderr.String())
	}
	if want := "{ \"a\": 1 }\n[2, 3]\n"; stdout.String() != want {
		t.Errorf("got %q, want %q", stdout.String(), want)
	}
	// Without -w the inputs must be untouched.
	if body, err := os.ReadFile(first); err != nil || string(body) != `{"a":1}` {
		t.Errorf("input was modified: %q (%v)", body, err)
	}
}

func TestRunKeepsGoingAfterAMissingFile(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.json")
	if err := os.WriteFile(good, []byte(`{"a":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "missing.json")

	var stdout, stderr bytes.Buffer
	code := run([]string{missing, good}, strings.NewReader(""), &stdout, &stderr)

	if code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "missing.json") {
		t.Errorf("error should name the file, got %q", stderr.String())
	}
	if want := "{ \"a\": 1 }\n"; stdout.String() != want {
		t.Errorf("the readable file should still be formatted, got %q", stdout.String())
	}
}

func TestRunRejectsWriteToStdin(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := run([]string{"-w"}, strings.NewReader(`{"a":1}`), &stdout, &stderr)

	if code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "cannot rewrite stdin") {
		t.Errorf("unhelpful error: %q", stderr.String())
	}
}

// TestRunReportsWhereTheErrorIs wants file:line:column, which terminals and
// editors turn into a link.
func TestRunReportsWhereTheErrorIs(t *testing.T) {
	const broken = "{\n    \"a\": 1\n    \"b\": 2\n}\n"
	path := filepath.Join(t.TempDir(), "broken.json")
	if err := os.WriteFile(path, []byte(broken), 0o644); err != nil {
		t.Fatal(err)
	}

	for arg, name := range map[string]string{path: path, "-": "<stdin>"} {
		var stdout, stderr bytes.Buffer
		if code := run([]string{arg}, strings.NewReader(broken), &stdout, &stderr); code != 1 {
			t.Errorf("exit %d, want 1", code)
		}
		want := "jrp: " + name + ":3:5: invalid character '\"' after object key:value pair\n"
		if stderr.String() != want {
			t.Errorf("got %q, want %q", stderr.String(), want)
		}
	}
}

func TestRunChecksFiles(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"good.json":   "{ \"a\": 1 }\n",
		"bad.json":    `{"a":1}`,
		"crlf.json":   "{ \"a\": 1 }\r\n",
		"broken.json": `{"a":`,
	}
	path := func(name string) string { return filepath.Join(dir, name) }
	for name, body := range files {
		if err := os.WriteFile(path(name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	tests := []struct {
		name       string
		args       []string
		stdin      string
		code       int
		wantOut    string
		wantErrMsg string
	}{
		{"formatted", []string{"-c", path("good.json")}, "", 0, "", ""},
		{"not formatted", []string{"--check", path("good.json"), path("bad.json"), path("crlf.json")}, "",
			1, path("bad.json") + "\n" + path("crlf.json") + "\n", ""},
		{"formatted for other options", []string{"-c", "-b", path("good.json")}, "", 1, path("good.json") + "\n", ""},
		{"broken", []string{"-c", path("broken.json"), path("bad.json")}, "",
			1, path("bad.json") + "\n", "unexpected end of JSON input"},
		{"stdin formatted", []string{"-c"}, "[1]\n", 0, "", ""},
		{"stdin not formatted", []string{"-c"}, "[ 1 ]\n", 1, "<stdin>\n", ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := run(tc.args, strings.NewReader(tc.stdin), &stdout, &stderr); code != tc.code {
				t.Errorf("exit %d, want %d", code, tc.code)
			}
			if stdout.String() != tc.wantOut {
				t.Errorf("got %q, want %q", stdout.String(), tc.wantOut)
			}
			if !strings.Contains(stderr.String(), tc.wantErrMsg) || tc.wantErrMsg == "" && stderr.Len() != 0 {
				t.Errorf("got %q on stderr, want %q", stderr.String(), tc.wantErrMsg)
			}
		})
	}
	for name, body := range files {
		if got, err := os.ReadFile(path(name)); err != nil || string(got) != body {
			t.Errorf("%s was modified: %q (%v)", name, got, err)
		}
	}
}

func TestRunFormatsJSONLines(t *testing.T) {
	tests := []struct{ name, in, want, wantErr string }{
		{"one document per line", "{\"a\":1}\n{\"o\":{\"b\":2}}\n[3]\n",
			"{ \"a\": 1 }\n{\n    \"o\": { \"b\": 2 }\n}\n[3]\n", ""},
		{"no line break at the end", "1\n2", "1\n2\n", ""},
		{"windows line breaks", "[1]\r\n[2]\r\n", "[1]\n[2]\n", ""},
		{"empty lines", "\n[1]\n  \n\n[2]\n\n", "[1]\n[2]\n", ""},
		{"byte order mark", "\xef\xbb\xbf[1]\n[2]\n", "[1]\n[2]\n", ""},
		{"no documents", "", "", ""},
		{"a broken line does not stop the others", "[1]\n\n  [2,\n[3]\n",
			"[1]\n[3]\n", "jrp: <stdin>:3:6: unexpected end of JSON input\n"},
		{"two documents on a line", "[1] [2]\n[3]\n",
			"[3]\n", "jrp: <stdin>:1:5: unexpected data after top-level JSON value\n"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			wantCode := 0
			if tc.wantErr != "" {
				wantCode = 1
			}
			var stdout, stderr bytes.Buffer
			if code := run([]string{"-l"}, strings.NewReader(tc.in), &stdout, &stderr); code != wantCode {
				t.Errorf("exit %d, want %d", code, wantCode)
			}
			if stdout.String() != tc.want {
				t.Errorf("got\n%q\nwant\n%q", stdout.String(), tc.want)
			}
			if stderr.String() != tc.wantErr {
				t.Errorf("got %q on stderr, want %q", stderr.String(), tc.wantErr)
			}
		})
	}

	t.Run("from files", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "data.jsonl")
		if err := os.WriteFile(path, []byte("[1]\n[2]\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		if code := run([]string{"-l", path, path + "x", path}, strings.NewReader(""), &stdout, &stderr); code != 1 {
			t.Errorf("exit %d, want 1 for the missing file", code)
		}
		if want := "[1]\n[2]\n[1]\n[2]\n"; stdout.String() != want {
			t.Errorf("got %q, want %q", stdout.String(), want)
		}
	})
}

// TestRunFollowsJSONLines checks that a document comes out as soon as it went
// in, as it has to when the input is a log that is still being written.
func TestRunFollowsJSONLines(t *testing.T) {
	in, feed := io.Pipe()
	result, out := io.Pipe()
	defer time.AfterFunc(10*time.Second, func() {
		out.CloseWithError(errors.New("nothing came out"))
	}).Stop()
	done := make(chan int, 1)
	go func() {
		done <- run([]string{"-l"}, in, out, io.Discard)
		out.Close()
	}()

	lines := bufio.NewReader(result)
	for _, doc := range []string{"[1]\n", "[2]\n"} {
		if _, err := io.WriteString(feed, doc); err != nil {
			t.Fatal(err)
		}
		if got, err := lines.ReadString('\n'); got != doc || err != nil {
			t.Fatalf("got %q (%v), want %q", got, err, doc)
		}
	}
	feed.Close()
	if code := <-done; code != 0 {
		t.Errorf("exit %d", code)
	}
}

func TestRunExpandsWildcardsOnWindows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("left to the shell elsewhere")
	}
	dir := t.TempDir()
	for name, body := range map[string]string{"a.json": "[1]", "b.json": "[2]", "c[1].json": "[3]", "d.txt": "x"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	tests := []struct{ name, pattern, want, wantErr string }{
		{"several files", "*.json", "[1]\n[2]\n[3]\n", ""},
		{"one character", "?.json", "[1]\n[2]\n", ""},
		{"brackets are part of the name", "c[1].*", "[3]\n", ""},
		{"brackets alone are no pattern", "c[1].json", "[3]\n", ""},
		{"nothing matches", "*.xml", "", "*.xml: no such file\n"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run([]string{filepath.Join(dir, tc.pattern)}, strings.NewReader(""), &stdout, &stderr)
			if want := min(len(tc.wantErr), 1); code != want {
				t.Errorf("exit %d, want %d, stderr: %s", code, want, stderr.String())
			}
			if stdout.String() != tc.want {
				t.Errorf("got %q, want %q", stdout.String(), tc.want)
			}
			if !strings.HasSuffix(stderr.String(), tc.wantErr) {
				t.Errorf("got %q on stderr, want %q", stderr.String(), tc.wantErr)
			}
		})
	}
}
