package main

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
	"unicode"

	"golang.org/x/term"
	"opendecrypt"
)

func editText(name string, data []byte, save func([]byte) error) error {
	if standaloneConsole {
		fmt.Print("\x1b[?1049h")
		defer fmt.Print("\x1b[?1049l")
	}
	defer clearScreen()
	newline := "\n"
	if strings.Contains(string(data), "\r\n") {
		newline = "\r\n"
	}
	text := []rune(strings.ReplaceAll(string(data), "\r\n", "\n"))
	defer func() { clear(text) }()
	cursor, top := 0, 0
	var spaces spaceCounter
	status := ""
	for {
		width, height, err := term.GetSize(int(os.Stdout.Fd()))
		if err != nil {
			return err
		}
		header := screen(opendecrypt.RAM, "RAM", purple)
		fmt.Printf("RAM ONLY  |  %q  %s\r\n", name, status)
		rows := editRows(text, max(1, width-1))
		row := 0
		for row+1 < len(rows) && rows[row+1] <= cursor {
			row++
		}
		col := cursor - rows[row]
		page := max(1, height-header-2)
		top = min(max(top, row-page+1), row)
		for index := top; index < min(top+page, len(rows)); index++ {
			end := rowEnd(text, rows, index)
			line := strings.Map(func(r rune) rune {
				if unicode.IsControl(r) {
					return ' '
				}
				return r
			}, string(text[rows[index]:end]))
			fmt.Printf("%s\r\n", line)
		}
		fmt.Printf("\x1b[%d;%dH", header+2+row-top, col+1)
		key, err := readNavigationKey()
		if err != nil {
			return err
		}
		// Some terminals send a complete press and release for each auto-repeat.
		if key == ' ' && time.Since(spaces.last) < 65*time.Millisecond {
			key = repeatedSpace
		}
		if spaces.pressed(key) {
			return panicExit
		}
		status = ""
		switch key {
		case repeatedSpace:
			spaces.last = time.Now()
			text = slices.Insert(text, cursor, ' ')
			cursor++
		case 3:
			return nil
		case 19:
			encoded := []byte(strings.ReplaceAll(string(text), "\n", newline))
			err := save(encoded)
			clear(encoded)
			if err != nil {
				status = "  |  Ошибка сохранения"
			} else {
				status = "  |  Сохранено"
			}
		case left:
			cursor = max(0, cursor-1)
		case right:
			cursor = min(len(text), cursor+1)
		case firstLine:
			cursor = rows[row]
		case lastLine:
			cursor = rowEnd(text, rows, row)
		case lineUp, wheelUp, pageUp, lineDown, wheelDown, pageDown:
			delta := map[rune]int{lineUp: -1, lineDown: 1, wheelUp: -3, wheelDown: 3, pageUp: -page, pageDown: page}[key]
			target := min(len(rows)-1, max(0, row+delta))
			cursor = min(rows[target]+col, rowEnd(text, rows, target))
		case 8, 127:
			if cursor > 0 {
				text = slices.Delete(text, cursor-1, cursor)
				cursor--
			}
		case deleteKey:
			if cursor < len(text) {
				text = slices.Delete(text, cursor, cursor+1)
			}
		default:
			if key == '\r' {
				key = '\n'
			}
			if key == '\n' || key == '\t' || key >= 32 {
				text = slices.Insert(text, cursor, key)
				cursor++
			}
		}
	}
}

func editRows(text []rune, width int) []int {
	rows := []int{0}
	for i, r := range text {
		if r == '\n' {
			rows = append(rows, i+1)
		} else if i-rows[len(rows)-1] == width {
			rows = append(rows, i)
		}
	}
	return rows
}

func rowEnd(text []rune, rows []int, row int) int {
	if row+1 == len(rows) {
		return len(text)
	}
	end := rows[row+1]
	if text[end-1] == '\n' {
		return end - 1
	}
	return end
}
