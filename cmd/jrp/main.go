// Command jrp reformats JSON with a layout that follows the shape of the data:
// containers stay on one line unless they hold an object somewhere inside or
// optionally meet certain complexity criteria (number of members, line length).
package main

import (
	"bufio"
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"

	jrp "github.com/patrickbergner/json-really-pretty-go"
)

// version is filled in at build time with -ldflags "-X main.version=...".
var version = "dev"

// jrpVersion returns the version, for a binary made by go install the one of
// the module. A build in a checkout stays "dev": what Go derives for it from
// the repo's tags and state says little.
func jrpVersion() string {
	info, ok := debug.ReadBuildInfo()
	if version != "dev" || !ok || info.Main.Version == "" || info.Main.Version == "(devel)" {
		return version
	}
	if slices.ContainsFunc(info.Settings, func(s debug.BuildSetting) bool { return strings.HasPrefix(s.Key, "vcs") }) {
		return version
	}
	return strings.TrimPrefix(info.Main.Version, "v")
}

// maxIndent keeps a mistyped -i from filling the memory with spaces.
const maxIndent = 100

const usage = `jrp - JSON Really Pretty

Usage:
  jrp [flags] [file ...]

Reads from stdin when given no files or "-", and writes to stdout unless
-w/--write is set. Objects and arrays are collapsed onto one line unless they
hold an object somewhere inside them, so flat records stay compact and
structured data opens up. -x/--max-width and -n/--max-items add hard caps
that fall back to conventional one-member-per-line output.

Flags:
  -w, --write             rewrite each named file in place instead of writing to stdout
  -c, --check             only list the files that are not formatted, and exit with 1 if there are any
  -l, --lines             read JSON Lines: format each line as a document of its own
  -i, --indent int        number of spaces per indentation level (default 4)
  -t, --tab               indent with tabs instead of spaces
  -x, --max-width int     expand containers whose one-line form would pass this column (0 disables, default 0)
  -n, --max-items int     expand containers with more than this many members or elements (0 disables, default 0)
  -b, --tight-braces      write inline objects as {"a": 1} instead of { "a": 1 }
  -p, --padded-brackets   write inline arrays as [ 1, 2 ] instead of [1, 2]
  -s, --sort-keys         sort object keys instead of keeping the input order
  -v, --version           print the version and exit
  -h, --help              show this help message
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("jrp", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {} // printed below, as only a mistake belongs on stderr

	var (
		write        bool
		check        bool
		lines        bool
		indent       int
		tab          bool
		maxWidth     int
		maxItems     int
		tightBraces  bool
		paddedArrays bool
		sortKeys     bool
		showVersion  bool
	)
	for _, name := range []string{"w", "write"} {
		fs.BoolVar(&write, name, false, "rewrite each named file in place instead of writing to stdout")
	}
	for _, name := range []string{"c", "check"} {
		fs.BoolVar(&check, name, false, "only list the files that are not formatted, and exit with 1 if there are any")
	}
	for _, name := range []string{"l", "lines"} {
		fs.BoolVar(&lines, name, false, "read JSON Lines: format each line as a document of its own")
	}
	for _, name := range []string{"i", "indent"} {
		fs.IntVar(&indent, name, 4, "number of spaces per indentation level")
	}
	for _, name := range []string{"t", "tab"} {
		fs.BoolVar(&tab, name, false, "indent with tabs instead of spaces")
	}
	for _, name := range []string{"x", "max-width"} {
		fs.IntVar(&maxWidth, name, 0, "expand containers whose one-line form would pass this column (0 disables)")
	}
	for _, name := range []string{"n", "max-items"} {
		fs.IntVar(&maxItems, name, 0, "expand containers with more than this many members or elements (0 disables)")
	}
	for _, name := range []string{"b", "tight-braces"} {
		fs.BoolVar(&tightBraces, name, false, `write inline objects as {"a": 1} instead of { "a": 1 }`)
	}
	for _, name := range []string{"p", "padded-brackets"} {
		fs.BoolVar(&paddedArrays, name, false, "write inline arrays as [ 1, 2 ] instead of [1, 2]")
	}
	for _, name := range []string{"s", "sort-keys"} {
		fs.BoolVar(&sortKeys, name, false, "sort object keys instead of keeping the input order")
	}
	for _, name := range []string{"v", "version"} {
		fs.BoolVar(&showVersion, name, false, "print the version and exit")
	}

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(stdout, usage)
			return 0 // asking for help is not a failure
		}
		fmt.Fprint(stderr, usage)
		return 1 // flag already reported the problem
	}
	if showVersion {
		fmt.Fprintf(stdout, "jrp %s\n", jrpVersion())
		return 0
	}
	if indent < 0 {
		fmt.Fprintln(stderr, "jrp: -i/--indent cannot be negative")
		return 1
	}
	if indent > maxIndent {
		fmt.Fprintf(stderr, "jrp: -i/--indent cannot be more than %d\n", maxIndent)
		return 1
	}
	if maxWidth < 0 || maxItems < 0 {
		fmt.Fprintln(stderr, "jrp: -x/--max-width and -n/--max-items cannot be negative")
		return 1
	}
	if write && check {
		fmt.Fprintln(stderr, "jrp: -w/--write and -c/--check cannot be combined")
		return 1
	}
	if lines && (write || check) {
		// A document that opens up takes several lines, so the result is not JSON
		// Lines anymore and has no place in the file it came from.
		fmt.Fprintln(stderr, "jrp: -l/--lines only writes to stdout, it cannot be combined with -w/--write or -c/--check")
		return 1
	}

	opts := jrp.Default()
	opts.Indent = strings.Repeat(" ", indent)
	if tab {
		opts.Indent = "\t"
	}
	opts.MaxWidth = maxWidth
	opts.MaxItems = maxItems
	opts.SpaceInBraces = !tightBraces
	opts.SpaceInBrackets = paddedArrays
	opts.SortKeys = sortKeys

	files := fs.Args()
	if len(files) == 0 {
		files = []string{"-"}
	}
	if write && slices.Contains(files, "-") {
		fmt.Fprintln(stderr, "jrp: -w/--write needs file arguments, it cannot rewrite stdin")
		return 1
	}

	r := &runner{opts: opts, write: write, check: check, stdin: stdin, stdout: stdout, stderr: stderr}
	for _, arg := range files {
		names, err := expand(arg)
		if err != nil {
			r.fail(err)
		}
		for _, name := range names {
			if lines {
				r.lines(name)
			} else {
				r.file(name)
			}
		}
	}
	return r.status
}

// expand returns the files that an argument stands for. On Windows, cmd and
// PowerShell leave wildcards to the program. There is no mistaking them, since
// no file name can have a * or ? there; brackets it can have, so they are not
// taken for a pattern.
func expand(arg string) ([]string, error) {
	if runtime.GOOS != "windows" || !strings.ContainsAny(arg, "*?") {
		return []string{arg}, nil
	}
	names, err := filepath.Glob(strings.ReplaceAll(arg, "[", "[[]"))
	if err == nil && len(names) == 0 {
		err = errors.New("no such file")
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", arg, err)
	}
	return names, nil
}

// runner does what the flags ask for with one file after the other. A file that
// fails does not keep it from going on with the next.
type runner struct {
	opts         jrp.Options
	write, check bool
	stdin        io.Reader
	stdout       io.Writer
	stderr       io.Writer
	status       int
}

func (r *runner) fail(err error) {
	fmt.Fprintf(r.stderr, "jrp: %v\n", err)
	r.status = 1
}

// label is how messages refer to a file.
func label(name string) string {
	if name == "-" {
		return "<stdin>"
	}
	return name
}

// file formats a file as a whole.
func (r *runner) file(name string) {
	var (
		src []byte
		err error
	)
	if name == "-" {
		src, err = io.ReadAll(r.stdin)
	} else {
		src, err = os.ReadFile(name)
	}
	if err != nil {
		r.fail(err)
		return
	}

	out, err := jrp.Format(src, r.opts)
	if err != nil {
		r.fail(fmt.Errorf("%s:%w", label(name), err)) // err starts with line:column
		return
	}

	formatted := bytes.Equal(src, out)
	switch {
	case r.check:
		if !formatted {
			fmt.Fprintln(r.stdout, label(name))
			r.status = 1
		}
	case r.write:
		if !formatted {
			err = writeInPlace(name, out)
		}
	default:
		_, err = r.stdout.Write(out)
	}
	if err != nil {
		r.fail(err)
	}
}

// lines formats a file that has a document on each line. It does not wait for
// the end of the file, so it can follow a log that is still being written, and
// a line that is not JSON does not keep it from going on with the next.
func (r *runner) lines(name string) {
	in := r.stdin
	if name != "-" {
		f, err := os.Open(name)
		if err != nil {
			r.fail(err)
			return
		}
		defer f.Close()
		in = f
	}

	src, out := bufio.NewReader(in), bufio.NewWriter(r.stdout)
	for above := 0; ; above++ {
		line, readErr := src.ReadBytes('\n')
		line = bytes.TrimRight(line, " \t\r\n")
		if len(line) > 0 {
			doc, err := jrp.Format(line, r.opts)
			if err != nil {
				var at *jrp.SyntaxError
				if errors.As(err, &at) {
					at.Line += above
				}
				out.Flush() // the documents before it come first
				r.fail(fmt.Errorf("%s:%w", label(name), err))
			}
			out.Write(doc)
		}
		if src.Buffered() == 0 || readErr != nil { // the next line can be a while
			if err := out.Flush(); err != nil {
				r.fail(err)
				return
			}
		}
		if readErr != nil {
			if readErr != io.EOF {
				r.fail(readErr)
			}
			return
		}
	}
}
