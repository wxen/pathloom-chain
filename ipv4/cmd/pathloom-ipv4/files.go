package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
)

var (
	errDir    = errors.New("use a private directory you own (0700 or a restricted Windows ACL)")
	errRead   = errors.New("cannot read the requested regular file, check its size and permissions")
	errCreate = errors.New("cannot create private output, choose a new file in a private directory")
)

// Hold a directory handle for the entire operation. No path inside a state
// directory is supplied by the registry, a device identifier or a grant.
func privateDir(path string) (*os.Root, error) {
	if path == "" {
		return nil, errDir
	}
	path = filepath.Clean(path)
	before, err := os.Lstat(path)
	if err != nil || !before.IsDir() {
		return nil, errDir
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, errDir
	}
	f, err := root.Open(".")
	if err == nil {
		defer f.Close()
		if info, e := f.Stat(); e == nil && os.SameFile(before, info) && private(f, info) {
			return root, nil
		}
	}
	root.Close()
	return nil, errDir
}

func readFile(root *os.Root, name string, limit int64, protect bool) ([]byte, error) {
	before, err := root.Lstat(name)
	if err != nil || !before.Mode().IsRegular() || before.Size() > limit {
		return nil, errRead
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, errRead
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !os.SameFile(before, info) || !info.Mode().IsRegular() ||
		(protect && !private(f, info)) {
		return nil, errRead
	}
	buf, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(buf) == 0 || int64(len(buf)) > limit {
		clear(buf)
		return nil, errRead
	}
	return buf, nil
}

func input(path string, limit int64, protect bool) ([]byte, error) {
	var root *os.Root
	var err error
	if protect {
		root, err = privateDir(filepath.Dir(path))
	} else {
		root, err = os.OpenRoot(filepath.Dir(path))
	}
	if err != nil {
		return nil, errRead
	}
	defer root.Close()
	return readFile(root, filepath.Base(path), limit, protect)
}

// Never open an existing output for writing, even if it is a link. On Windows
// check the inherited ACL *before* any secret bytes reach the empty file.
func exclusive(root *os.Root, name string, data []byte) error {
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return errCreate
	}
	ok := false
	defer func() {
		if !ok {
			f.Close()
			root.Remove(name)
		}
	}()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || !private(f, info) {
		return errCreate
	}
	if _, err = f.Write(data); err != nil || f.Sync() != nil || f.Close() != nil {
		return errCreate
	}
	ok = true
	return nil
}

func output(path string, data []byte) error {
	root, err := privateDir(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer root.Close()
	return exclusive(root, filepath.Base(path), data)
}
