package main

import (
	"errors"
	"io"
	"os"
	"syscall"
)

func move(from string, to string) error {
	err := os.Rename(from, to)
	if !errors.Is(err, syscall.EXDEV) {
		return err
	}
	info, err := os.Lstat(from)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("cannot move non regular file across filesystems: " + from)
	}
	source, err := os.Open(from)
	if err != nil {
		return err
	}
	defer source.Close()
	target, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, info.Mode().Perm())
	if err != nil {
		return err
	}
	_, err = io.Copy(target, source)
	if err != nil {
		target.Close()
		return err
	}
	err = target.Close()
	if err != nil {
		return err
	}
	return os.Remove(from)
}
