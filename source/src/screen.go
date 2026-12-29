package main

import (
	"fmt"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/term"
	"opendecrypt"
)

const (
	blue         = 96
	green        = 92
	terminalBlue = 94
	yellow       = 93
	purple       = 95
	red          = 91
)

func clearScreen() {
	fmt.Print("\x1b[2J\x1b[3J\x1b[H")
}

func screen(art, title string, color int) int {
	fd := int(os.Stdout.Fd())
	if !term.IsTerminal(fd) {
		return 0
	}
	width, height, err := term.GetSize(fd)
	if err != nil {
		width, height = 80, 24
	}
	lines := strings.Split(strings.TrimSpace(art), "\n")
	columns := utf8.RuneCountInString(strings.TrimSuffix(lines[0], "\r"))
	clearScreen()
	fmt.Printf("\x1b[%dm", color)
	if columns > width || height < len(lines)+5 {
		fmt.Println("TERY.INC  /  " + title)
		fmt.Print("\x1b[0m\n")
		return 2
	} else {
		for _, line := range lines {
			fmt.Println(strings.TrimSuffix(line, "\r"))
		}
	}
	fmt.Print("\x1b[0m\n")
	return len(lines) + 1
}

var finishBoot = func() {}

func vaultMenu() {
	if term.IsTerminal(int(os.Stdout.Fd())) {
		boot()
		finishBoot()
	}
	screen(opendecrypt.Vault, "VAULT", green)
}

func boot() {
	screen(opendecrypt.Boot, "OPENDECRYPT", blue)
	const spinner = "⠋⠙⠹⠸⠼⠴⠦⠧"
	for _, step := range []string{
		"Initializing console",
		"Loading SCRYPT engine",
		"Loading AES-256-GCM",
		"Mounting RAM viewer",
		"Scanning local .pip files",
		"Starting vault",
	} {
		for _, frame := range spinner {
			fmt.Printf("\r\x1b[96m%c\x1b[0m %s\x1b[K", frame, step)
			time.Sleep(51 * time.Millisecond)
		}
	}
}
