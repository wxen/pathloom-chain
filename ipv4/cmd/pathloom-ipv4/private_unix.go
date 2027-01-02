//go:build unix

package main

import (
	"os"
	"syscall"
)

func private(_ *os.File, info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(stat.Uid) == os.Geteuid() && info.Mode().Perm()&0077 == 0 &&
		(info.IsDir() || stat.Nlink == 1)
}
