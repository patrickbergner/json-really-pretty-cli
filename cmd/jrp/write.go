package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// writeInPlace swaps in the formatted text through a temporary file in the
// same directory, so an interrupted run leaves the original intact rather than
// a half written file.
func writeInPlace(name string, out []byte) error {
	// A symbolic link stays, and the file it leads to gets the new text.
	if info, err := os.Lstat(name); err == nil && info.Mode()&fs.ModeSymlink != 0 {
		if name, err = filepath.EvalSymlinks(name); err != nil {
			return err
		}
	}
	info, err := os.Stat(name)
	if err != nil {
		return err
	}
	// Devices and pipes cannot be replaced. Files that Windows treats specially,
	// which is what irregular stands for, can.
	if info.Mode().Type()&^fs.ModeIrregular != 0 {
		return fmt.Errorf("%s is not a regular file, it cannot be rewritten", name)
	}
	// Most systems let a read-only file be replaced as long as its directory is
	// writable, so whether the file itself may be changed has to be asked.
	f, err := os.OpenFile(name, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	f.Close()

	tmp, err := os.CreateTemp(filepath.Dir(name), filepath.Base(name)+".jrp*")
	if err != nil {
		return err
	}
	defer func() {
		// Without the original, the temporary file would be all that is left.
		if _, err := os.Lstat(name); err == nil {
			os.Remove(tmp.Name())
		}
	}()

	_, err = tmp.Write(out)
	if err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return replace(name, tmp.Name(), info)
}
