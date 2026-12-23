package main

import (
	"errors"
	"io/fs"
	"os"
	"syscall"
	"unsafe"
)

var replaceFile = syscall.NewLazyDLL("kernel32.dll").NewProc("ReplaceFileW")

// replace puts the file tmp in the place of name. After a rename, the file would
// have the permissions of its folder; ReplaceFile lets it keep its own, along
// with its attributes and the time it was created.
func replace(name, tmp string, _ fs.FileInfo) error {
	to, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	from, err := syscall.UTF16PtrFromString(tmp)
	if err != nil {
		return err
	}
	ok, _, err := replaceFile.Call(uintptr(unsafe.Pointer(to)), uintptr(unsafe.Pointer(from)), 0, 0, 0, 0)
	if ok != 0 {
		return nil
	}
	// Not every file system has it, and it can fail with the original already
	// gone. In both cases a rename is what is left to do.
	if _, statErr := os.Lstat(name); errors.Is(statErr, fs.ErrNotExist) || errors.Is(err, errors.ErrUnsupported) {
		return os.Rename(tmp, name)
	}
	return &os.LinkError{Op: "replace", Old: tmp, New: name, Err: err}
}
