package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"
)

func replacePip(path, name string, text []byte, seeds []string, original []byte) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("нужен обычный файл")
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".opendecrypt-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	next := sha256.New()
	if err := writePip(io.MultiWriter(tmp, next), name, text, seeds); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return err
	}
	c, err := readPipFile(tmp)
	if err != nil {
		return err
	}
	verified, err := c.open(seeds)
	if err != nil {
		return err
	}
	defer clear(verified)
	if !bytes.Equal(verified, text) {
		return invalid
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	current, err := os.Open(path)
	if err != nil {
		return err
	}
	hash := sha256.New()
	_, err = io.Copy(hash, current)
	current.Close()
	if err != nil {
		return err
	}
	if !bytes.Equal(hash.Sum(nil), original) {
		return errors.New("контейнер изменился после открытия")
	}
	if err := checkSource(path, info); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return err
	}
	copy(original, next.Sum(nil))
	return nil
}
