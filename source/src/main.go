package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/term"
	"opendecrypt"
)

var console = bufio.NewReader(os.Stdin)
var panicExit = errors.New("panic exit")
var cancel = errors.New("cancel")

const minSeedLength = 12

func readSeeds(count int, creating bool) ([]string, error) {
	if count < 1 || count > 3 {
		return nil, errors.New("неверное количество фраз")
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return nil, errors.New("для ввода фраз нужен терминал")
	}
	seeds := make([]string, count)
	visible := false
	if creating {
		fmt.Printf("Минимум %d символов на фразу\n", minSeedLength)
	}
	for i := range seeds {
		for attempt := 0; attempt < 2; attempt++ {
			if attempt == 1 && !creating {
				break
			}
			if attempt == 1 {
				fmt.Println("Повторите фразу")
			} else if count > 1 {
				fmt.Printf("Фраза %d из %d\n", i+1, count)
			}
			var seed string
			for {
				value, err := readInput(true, false, visible)
				if err != nil {
					return nil, err
				}
				seed = strings.TrimSpace(string(value))
				clear(value)
				if seed != "dd" && seed != "вв" {
					break
				}
				visible = !visible
			}
			if creating && utf8.RuneCountInString(seed) < minSeedLength {
				return nil, fmt.Errorf("нужно минимум %d символов", minSeedLength)
			}
			if attempt == 1 && seeds[i] != seed {
				return nil, errors.New("фразы не совпадают")
			}
			seeds[i] = seed
		}
	}
	return seeds, nil
}

func createSeeds() ([]string, error) {
	fmt.Println("Количество фраз [1–3, Enter = 1]")
	value, err := readInput(false, false, false)
	if err != nil {
		return nil, err
	}
	switch strings.TrimSpace(string(value)) {
	case "", "1":
		return readSeeds(1, true)
	case "2":
		return readSeeds(2, true)
	case "3":
		return readSeeds(3, true)
	}
	return nil, errors.New("укажите 1, 2 или 3")
}

func saveFile(path string, write func(io.Writer) error) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	err = write(file)
	if err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		if removeErr := os.Remove(path); removeErr != nil {
			return errors.Join(err, removeErr)
		}
	}
	return err
}

func process(action, path string) (string, error) {
	source, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer source.Close()
	info, err := source.Stat()
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("выберите обычный файл")
	}
	screen(opendecrypt.Key, "KEY", yellow)
	fmt.Printf("%s  |  %q\n", action, filepath.Base(path))
	if action == "encrypt" {
		seeds, err := createSeeds()
		if err != nil {
			return "", err
		}
		output := path + ".lock"
		isPip := strings.EqualFold(filepath.Ext(path), ".pip")
		err = saveFile(output, func(dest io.Writer) error {
			if isPip {
				return encryptPip(source, dest, seeds)
			}
			return encryptFile(source, dest, info.Size(), seeds)
		})
		if err == nil && isPip {
			if err = source.Close(); err != nil {
				return output, err
			}
			err = offerRemoval(path, info, seeds)
		}
		return output, err
	}
	if !term.IsTerminal(int(os.Stdout.Fd())) {
		return "", errors.New("для просмотра нужен терминал")
	}
	var magic [8]byte
	if _, err := io.ReadFull(source, magic[:]); err != nil {
		return "", err
	}
	switch string(magic[:]) {
	case pipMagic:
		return "", decryptPip(source, path)
	case fileMagic:
		var data bytes.Buffer
		defer func() { clear(data.Bytes()) }()
		if err := decryptFile(source, &data); err != nil {
			return "", err
		}
		return "", view(filepath.Base(path), data.Bytes())
	default:
		return "", errors.New("неизвестный формат контейнера")
	}
}

var prepareInput = func() error { return nil }

type spaceCounter struct {
	count int
	last  time.Time
}

func (s *spaceCounter) pressed(key rune) bool {
	if key != ' ' || time.Since(s.last) >= time.Second {
		s.count = 0
	}
	if key == ' ' {
		s.count++
		s.last = time.Now()
	}
	return s.count == 3
}

func readInput(secret, wait, visible bool) ([]byte, error) {
	fd := int(os.Stdin.Fd())
	state, err := term.MakeRaw(fd)
	if err != nil {
		return nil, err
	}
	defer term.Restore(fd, state)
	if err := prepareInput(); err != nil {
		return nil, err
	}
	if !wait {
		fmt.Print("root@opendecrypt:\\~$ ")
	}
	var input []byte
	var spaces spaceCounter
	var escape rune
	for {
		key, _, err := console.ReadRune()
		if err != nil {
			clear(input)
			return nil, err
		}
		// Ignore Esc and cursor sequences, even when delivered one key at a time.
		if key == 27 {
			escape = key
			spaces.count = 0
			continue
		}
		if escape == 27 && (key == '[' || key == 'O') {
			escape = key
			continue
		}
		if escape == '[' || escape == 'O' {
			if key >= '@' && key <= '~' {
				escape = 0
			}
			continue
		}
		escape = 0
		if spaces.pressed(key) {
			clear(input)
			return nil, panicExit
		}
		switch {
		case key == 3 || (!secret && (key == 'q' || key == 'Q')):
			clear(input)
			return nil, cancel
		case wait && (key == '\r' || key == '\n'):
			return nil, nil
		case wait:
			continue
		case key == '\r' || key == '\n':
			if visible && (string(input) == "dd" || string(input) == "вв") {
				fmt.Print("\r\x1b[2K")
			} else {
				fmt.Print("\r\n")
			}
			return input, nil
		case key == 8 || key == 127:
			if len(input) > 0 {
				_, size := utf8.DecodeLastRune(input)
				clear(input[len(input)-size:])
				input = input[:len(input)-size]
				if !secret || visible {
					fmt.Print("\b \b")
				}
			}
		case secret && key >= 32:
			input = utf8.AppendRune(input, key)
			if visible {
				fmt.Printf("%c", key)
			}
		case key >= '0' && key <= '9' && len(input) < 10:
			input = append(input, byte(key))
			fmt.Printf("%c", key)
		}
	}
}

func readChoice(maximum int) (int, error) {
	if maximum == 0 {
		_, err := readInput(false, true, false)
		return 0, err
	}
	for {
		value, err := readInput(false, false, false)
		if err != nil {
			return 0, err
		}
		index, err := strconv.Atoi(string(value))
		if err == nil && index <= maximum {
			return index, nil
		}
	}
}

func chooseNearby() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	dir := filepath.Dir(exe)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	vaultMenu()
	var files []string
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			continue
		}
		name := entry.Name()
		action := ""
		switch {
		case strings.HasSuffix(strings.ToLower(name), ".pip.lock"):
			action = "Расшифровать"
		case strings.EqualFold(filepath.Ext(name), ".pip"):
			action = "Зашифровать"
		default:
			continue
		}
		files = append(files, filepath.Join(dir, name))
		fmt.Printf("[%d] %s  %s\n", len(files), action, name)
	}
	if len(files) == 0 {
		fmt.Println("Рядом с программой нет файлов .pip или .pip.lock")
		_, err := readChoice(0)
		return "", err
	}
	index, err := readChoice(len(files))
	if err != nil || index == 0 {
		return "", err
	}
	return files[index-1], nil
}

func run(args []string) error {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Println("OpenDecrypt encrypt <файл>\nOpenDecrypt decrypt <контейнер>")
		return nil
	}
	if len(args) == 0 {
		path, err := chooseNearby()
		if err != nil || path == "" {
			return err
		}
		args = []string{path}
	}
	if len(args) == 1 {
		action := "encrypt"
		if strings.EqualFold(filepath.Ext(args[0]), ".lock") {
			action = "decrypt"
		}
		args = []string{action, args[0]}
	}
	if len(args) != 2 || (args[0] != "encrypt" && args[0] != "decrypt") {
		return errors.New("используйте encrypt <файл> или decrypt <контейнер>")
	}
	output, err := process(args[0], args[1])
	if err != nil {
		return err
	}
	if output != "" {
		screen(opendecrypt.Terminal, "TERMINAL", terminalBlue)
		fmt.Println("Готово:", filepath.Base(output))
		if len(os.Args) < 3 {
			_, err = readChoice(0)
		}
	}
	return err
}

var setTitle = func() func() {
	return func() {}
}

func main() {
	os.Exit(session())
}

func session() int {
	restore := setTitle()
	defer restore()
	args := os.Args[1:]
	if len(args) < 2 && term.IsTerminal(int(os.Stdout.Fd())) {
		fmt.Print("\x1b[?1049h")
		defer func() {
			clearScreen()
			fmt.Print("\x1b[?1049l")
		}()
	}
	err := run(args)
	if err != nil && err != panicExit && err != cancel {
		screen(opendecrypt.Terminal, "TERMINAL", red)
		var fileErr *os.PathError
		if errors.As(err, &fileErr) {
			fmt.Fprintln(os.Stderr, "Ошибка:", filepath.Base(fileErr.Path), "—", fileErr.Err)
		} else {
			fmt.Fprintln(os.Stderr, "Ошибка:", err)
		}
		if len(args) < 2 && term.IsTerminal(int(os.Stdin.Fd())) {
			_, err = readChoice(0)
		}
		if err != panicExit {
			return 1
		}
	}
	if err == panicExit {
		screen(opendecrypt.Panic, "PANIC", red)
		time.Sleep(450 * time.Millisecond)
		clearScreen()
	}
	return 0
}
