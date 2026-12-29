package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"

	"golang.org/x/crypto/scrypt"
)

const (
	fileMagic = "PWVAULT7"
	blockSize = 1024 * 1024
)

var invalid = errors.New("неверные фразы или повреждённый контейнер")

func newCipher(seeds []string, salt []byte) (cipher.AEAD, error) {
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(seeds); err != nil {
		return nil, err
	}
	// Python ensure_ascii=False writes these two separators literally.
	material := bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
	material = bytes.ReplaceAll(material, []byte("\\u2028"), []byte("\u2028"))
	material = bytes.ReplaceAll(material, []byte("\\u2029"), []byte("\u2029"))
	defer clear(material)
	key, err := scrypt.Key(material, salt, 1<<15, 8, 1, 32)
	if err != nil {
		return nil, err
	}
	defer clear(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// Header: magic, seed count, salt, plaintext length. Each block authenticates
// the entire header. The block number is unique under the per-file key.
type header [33]byte

func encryptFile(source io.Reader, dest io.Writer, size int64, seeds []string) error {
	var h header
	copy(h[:], fileMagic)
	h[8] = byte(len(seeds))
	rand.Read(h[9:25])
	binary.BigEndian.PutUint64(h[25:], uint64(size))
	if _, err := dest.Write(h[:]); err != nil {
		return err
	}
	return transfer(source, dest, h, seeds, true)
}

func decryptFile(source io.Reader, dest io.Writer) error {
	var h header
	copy(h[:], fileMagic)
	if _, err := io.ReadFull(source, h[8:]); err != nil {
		return invalid
	}
	seeds, err := readSeeds(int(h[8]), false)
	if err != nil {
		return err
	}
	return transfer(source, dest, h, seeds, false)
}

func transfer(source io.Reader, dest io.Writer, h header, seeds []string, encrypt bool) error {
	aead, err := newCipher(seeds, h[9:25])
	if err != nil {
		return err
	}
	remaining := binary.BigEndian.Uint64(h[25:])
	buf := make([]byte, blockSize+aead.Overhead())
	defer clear(buf)
	var nonce [12]byte
	for index := uint64(0); ; index++ {
		size := int(min(remaining, blockSize))
		inputSize := size
		if !encrypt {
			inputSize += aead.Overhead()
		}
		if _, err := io.ReadFull(source, buf[:inputSize]); err != nil {
			return err
		}
		binary.BigEndian.PutUint64(nonce[4:], index)
		var data []byte
		if encrypt {
			data = aead.Seal(buf[:0], nonce[:], buf[:inputSize], h[:])
		} else {
			data, err = aead.Open(buf[:0], nonce[:], buf[:inputSize], h[:])
			if err != nil {
				return invalid
			}
		}
		if _, err := dest.Write(data); err != nil {
			return err
		}
		remaining -= uint64(size)
		if remaining == 0 {
			break
		}
	}
	var extra [1]byte
	if n, err := source.Read(extra[:]); n != 0 || err != io.EOF {
		return errors.New("размер файла не совпадает")
	}
	return nil
}
