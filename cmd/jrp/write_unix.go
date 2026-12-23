//go:build unix

package main

import (
	"io/fs"
	"os"
	"syscall"
)

// replace puts the file tmp in the place of name and gives it the owner and the
// permissions of the original, which info describes.
func replace(name, tmp string, info fs.FileInfo) error {
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		// Only root can give a file to somebody else, but a group that the user is
		// in is always possible. Beyond that there is nothing to be done.
		if os.Chown(tmp, int(stat.Uid), int(stat.Gid)) != nil {
			os.Chown(tmp, -1, int(stat.Gid))
		}
	}
	if err := os.Chmod(tmp, info.Mode().Perm()); err != nil {
		return err
	}
	return os.Rename(tmp, name)
}
