package main

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"opendecrypt"
)

const overwritePasses = 4

func offerRemoval(path string, original os.FileInfo, seeds []string) error {
	screen(opendecrypt.Terminal, "TERMINAL", terminalBlue)
	fmt.Printf("Создан %q\n", filepath.Base(path)+".lock")
	fmt.Printf("Исходник %q\n", filepath.Base(path))
	fmt.Println("[0] Оставить исходник")
	fmt.Println("[1] Перезаписать случайными байтами")
	choice, err := readChoice(1)
	if err != nil || choice != 1 {
		return err
	}
	if err := verifyAndRemove(path, original, seeds); err != nil {
		return fmt.Errorf("контейнер сохранён, удаление исходника не завершено: %w", err)
	}
	fmt.Println("Исходник удалён")
	return nil
}

func verifyAndRemove(path string, original os.FileInfo, seeds []string) error {
	lock, err := os.Open(path + ".lock")
	if err != nil {
		return err
	}
	defer lock.Close()
	c, err := readPipFile(lock)
	if err != nil {
		return err
	}
	if c.Type != "text" || c.Name != filepath.Base(path) {
		return invalid
	}
	data, err := c.open(seeds)
	if err != nil {
		return err
	}
	defer clear(data)

	if err := checkSource(path, original); err != nil {
		return err
	}
	source, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer source.Close()
	info, err := source.Stat()
	if err != nil {
		return err
	}
	if !os.SameFile(original, info) || info.Size() != int64(len(data)) {
		return errors.New("исходный файл изменился")
	}
	buffer := make([]byte, blockSize)
	defer clear(buffer)
	for offset := 0; offset < len(data); {
		n := min(len(buffer), len(data)-offset)
		if _, err := io.ReadFull(source, buffer[:n]); err != nil {
			return err
		}
		if !bytes.Equal(buffer[:n], data[offset:offset+n]) {
			return errors.New("содержимое исходника отличается от контейнера")
		}
		offset += n
	}
	clear(data)
	for pass := 0; pass < overwritePasses; pass++ {
		if _, err := source.Seek(0, io.SeekStart); err != nil {
			return err
		}
		for remaining := info.Size(); remaining > 0; {
			chunk := buffer[:min(remaining, int64(len(buffer)))]
			rand.Read(chunk)
			if _, err := source.Write(chunk); err != nil {
				return err
			}
			remaining -= int64(len(chunk))
		}
		if err := source.Sync(); err != nil {
			return err
		}
	}
	if err := source.Close(); err != nil {
		return err
	}
	if err := checkSource(path, original); err != nil {
		return err
	}
	return os.Remove(path)
}

func checkSource(path string, original os.FileInfo) error {
	current, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !current.Mode().IsRegular() || !os.SameFile(original, current) {
		return errors.New("исходный файл изменился")
	}
	return nil
}
