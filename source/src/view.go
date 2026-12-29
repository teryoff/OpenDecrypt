package main

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/term"
	"opendecrypt"
)

const (
	lineUp rune = -1 - iota
	lineDown
	wheelUp
	wheelDown
	pageUp
	pageDown
	firstLine
	lastLine
	resizeView
	left
	right
	deleteKey
	repeatedSpace
)

var editRequested = errors.New("edit")
var prepareView = func() error { return nil }
var standaloneConsole bool
var readViewKey = func() (rune, error) {
	key, _, err := console.ReadRune()
	return key, err
}

func readNavigationKey() (rune, error) {
	key, err := readViewKey()
	if err != nil || key != 27 {
		return key, err
	}
	prefix, err := readViewKey()
	if err != nil || (prefix != '[' && prefix != 'O') {
		return prefix, err
	}
	var sequence strings.Builder
	for sequence.Len() < 32 {
		key, err = readViewKey()
		if err != nil {
			return 0, err
		}
		sequence.WriteRune(key)
		if key >= '@' && key <= '~' {
			break
		}
	}
	switch sequence.String() {
	case "A":
		return lineUp, nil
	case "B":
		return lineDown, nil
	case "C":
		return right, nil
	case "D":
		return left, nil
	case "3~":
		return deleteKey, nil
	case "5~":
		return pageUp, nil
	case "6~":
		return pageDown, nil
	case "H", "1~":
		return firstLine, nil
	case "F", "4~":
		return lastLine, nil
	}
	return 0, nil
}

func view(name string, data []byte) error {
	return viewContent(name, data, nil)
}

func viewContent(name string, data []byte, save func([]byte) error) error {
	if standaloneConsole && len(os.Args) < 3 {
		fmt.Print("\x1b[?1049l")
		defer fmt.Print("\x1b[?1049h")
	} else if !standaloneConsole && len(os.Args) >= 3 {
		fmt.Print("\x1b[?1049h")
		defer fmt.Print("\x1b[?1049l")
	}
	defer clearScreen()
	state, err := term.MakeRaw(int(os.Stdin.Fd()))
	if err != nil {
		return err
	}
	defer term.Restore(int(os.Stdin.Fd()), state)
	editable := save != nil && utf8.Valid(data) && bytes.IndexByte(data, 0) < 0
	if standaloneConsole {
		if err := prepareInput(); err != nil {
			return err
		}
		err = fullView(name, data, editable)
		if err == editRequested {
			return editText(name, data, save)
		}
		return err
	}
	if err := prepareView(); err != nil {
		return err
	}
	text := string(data)
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		text = "Двоичный файл. Первые 256 байт\n" + hex.Dump(data[:min(len(data), 256)])
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.ReplaceAll(text, "\t", "    ")
	text = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' {
			return '?'
		}
		return r
	}, text)
	err = scrollText(name, len(data), text, editable)
	if err == editRequested {
		return editText(name, data, save)
	}
	return err
}

func fullView(name string, data []byte, editable bool) error {
	screen(opendecrypt.RAM, "RAM", purple)
	fmt.Printf("RAM ONLY  |  %q  |  %d байт\n", name, len(data))
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		fmt.Println("Двоичный файл. Первые 256 байт")
		fmt.Print(hex.Dump(data[:min(len(data), 256)]))
	} else {
		for i, r := range string(data) {
			if unicode.IsControl(r) && r != '\n' && r != '\t' && r != '\r' {
				data[i] = '?'
				if r >= 128 {
					data[i+1] = '?'
				}
			}
		}
		if _, err := os.Stdout.Write(data); err != nil {
			return err
		}
		fmt.Println()
	}
	var spaces spaceCounter
	for {
		key, err := readViewKey()
		if err != nil {
			return err
		}
		if spaces.pressed(key) {
			return panicExit
		}
		if key == 5 && editable {
			return editRequested
		}
		if key == 'q' || key == 'Q' || key == 3 {
			return nil
		}
	}
}

func wrapLines(text string, width int) []string {
	var rows []string
	for _, line := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
		start, columns := 0, 0
		for i, r := range line {
			if columns == width {
				rows = append(rows, line[start:i])
				start, columns = i, 0
			}
			if !unicode.Is(unicode.Mn, r) {
				columns++
			}
		}
		rows = append(rows, line[start:])
	}
	return rows
}

func scrollText(name string, size int, text string, editable bool) error {
	var spaces spaceCounter
	var rows []string
	var top, page, header int
	for {
		if rows == nil {
			width, height, err := term.GetSize(int(os.Stdout.Fd()))
			if err != nil {
				return err
			}
			header = screen(opendecrypt.RAM, "RAM", purple) + 2
			title := fmt.Sprintf("RAM ONLY  |  %q  |  %d байт", name, size)
			if utf8.RuneCountInString(title) >= width {
				title = "RAM ONLY"
			}
			fmt.Printf("%s\r\n", title)
			page = max(1, height-header-2)
			rows = wrapLines(text, max(1, width-1))
		}
		top = max(0, min(top, len(rows)-page))
		end := min(top+page, len(rows))
		fmt.Printf("\x1b[%d;1H\x1b[J", header)
		fmt.Printf("%d-%d / %d\r\n", top+1, end, len(rows))
		fmt.Print(strings.Join(rows[top:end], "\r\n"))
		for {
			key, err := readNavigationKey()
			if err != nil {
				return err
			}
			if spaces.pressed(key) {
				return panicExit
			}
			switch key {
			case 5:
				if editable {
					return editRequested
				}
				continue
			case 'q', 'Q', 3:
				return nil
			case lineUp:
				top--
			case lineDown:
				top++
			case wheelUp:
				top -= 3
			case wheelDown:
				top += 3
			case pageUp:
				top -= page
			case pageDown:
				top += page
			case firstLine:
				top = 0
			case lastLine:
				top = len(rows)
			case resizeView:
				rows = nil
			default:
				continue
			}
			break
		}
	}
}
