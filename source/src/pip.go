package main

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"opendecrypt"
)

const pipMagic = "PWVAULT6"

type container struct {
	Version int    `json:"version"`
	Type    string `json:"type"`
	Name    string `json:"name"`
	Count   int    `json:"seed_count"`
	Mode    string `json:"seed_mode"`
	Real    struct {
		Salt  []byte `json:"salt"`
		Nonce []byte `json:"nonce"`
		Data  []byte `json:"data"`
	} `json:"real"`
}

func encryptPip(source *os.File, dest io.Writer, seeds []string) error {
	data, err := io.ReadAll(source)
	if err != nil {
		return err
	}
	defer clear(data)
	return writePip(dest, filepath.Base(source.Name()), data, seeds)
}

func writePip(dest io.Writer, name string, data []byte, seeds []string) error {
	c := container{Version: 6, Type: "text", Name: name, Count: len(seeds), Mode: "multi_v1"}
	c.Real.Salt = make([]byte, 16)
	c.Real.Nonce = make([]byte, 12)
	rand.Read(c.Real.Salt)
	rand.Read(c.Real.Nonce)
	aead, err := newCipher(seeds, c.Real.Salt)
	if err != nil {
		return err
	}
	c.Real.Data = aead.Seal(nil, c.Real.Nonce, data, nil)
	if _, err := io.WriteString(dest, pipMagic); err != nil {
		return err
	}
	return json.NewEncoder(dest).Encode(c)
}

func readPipFile(source io.Reader) (container, error) {
	var magic [len(pipMagic)]byte
	if _, err := io.ReadFull(source, magic[:]); err != nil || string(magic[:]) != pipMagic {
		return container{}, invalid
	}
	return readPip(source)
}

func readPip(source io.Reader) (container, error) {
	var c container
	if err := json.NewDecoder(source).Decode(&c); err != nil {
		return c, invalid
	}
	if c.Version != 6 || c.Mode != "multi_v1" {
		return c, errors.New("поддерживается только PWVAULT6 / multi_v1")
	}
	if len(c.Real.Salt) != 16 || len(c.Real.Nonce) != 12 {
		return c, invalid
	}
	return c, nil
}

func (c container) open(seeds []string) ([]byte, error) {
	if c.Count != len(seeds) {
		return nil, invalid
	}
	aead, err := newCipher(seeds, c.Real.Salt)
	if err != nil {
		return nil, err
	}
	data, err := aead.Open(nil, c.Real.Nonce, c.Real.Data, nil)
	if err != nil {
		return nil, invalid
	}
	return data, nil
}

func decryptPip(source *os.File, path string) error {
	hash := sha256.New()
	hash.Write([]byte(pipMagic))
	c, err := readPip(io.TeeReader(source, hash))
	if err != nil {
		return err
	}
	if _, err := io.Copy(hash, source); err != nil {
		return err
	}
	if err := source.Close(); err != nil {
		return err
	}
	seeds, err := readSeeds(c.Count, false)
	if err != nil {
		return err
	}
	data, err := c.open(seeds)
	if err != nil {
		return err
	}
	defer clear(data)
	switch c.Type {
	case "text":
		original := hash.Sum(nil)
		save := func(text []byte) error {
			return replacePip(path, c.Name, text, seeds, original)
		}
		return viewContent(filepath.Base(path), data, save)
	case "folder":
		return viewFolder(data)
	default:
		return invalid
	}
}

func viewFolder(data []byte) error {
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	screen(opendecrypt.Terminal, "TERMINAL", terminalBlue)
	var files []*zip.File
	for _, entry := range archive.File {
		if entry.Mode().IsRegular() {
			files = append(files, entry)
			fmt.Printf("[%d] %q\n", len(files), filepath.Base(entry.Name))
		}
	}
	if len(files) == 0 {
		return errors.New("папка пуста")
	}
	index, err := readChoice(len(files))
	if err != nil || index == 0 {
		return err
	}
	file := files[index-1]
	stream, err := file.Open()
	if err != nil {
		return err
	}
	defer stream.Close()
	content, err := io.ReadAll(stream)
	defer clear(content)
	if err != nil {
		return err
	}
	return view(filepath.Base(file.Name), content)
}
