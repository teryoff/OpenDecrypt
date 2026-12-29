package main

import (
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

func init() {
	finishBoot = func() {
		windows.FlushConsoleInputBuffer(windows.Handle(os.Stdin.Fd()))
	}
	var process uint32
	count, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetConsoleProcessList").Call(uintptr(unsafe.Pointer(&process)), 1)
	standaloneConsole = count == 1
	readViewKey = windowsViewKey
	prepareView = func() error {
		handle := windows.Handle(os.Stdin.Fd())
		var mode uint32
		if err := windows.GetConsoleMode(handle, &mode); err != nil {
			return err
		}
		mode &^= windows.ENABLE_QUICK_EDIT_MODE | windows.ENABLE_VIRTUAL_TERMINAL_INPUT
		mode |= windows.ENABLE_EXTENDED_FLAGS | windows.ENABLE_MOUSE_INPUT | windows.ENABLE_WINDOW_INPUT
		return windows.SetConsoleMode(handle, mode)
	}
	prepareInput = func() error {
		handle := windows.Handle(os.Stdin.Fd())
		var mode uint32
		if err := windows.GetConsoleMode(handle, &mode); err != nil {
			return err
		}
		// In the alternate screen the wheel can generate arrow keys.
		// Keep them as native keys instead of turning them into ESC sequences.
		return windows.SetConsoleMode(handle, mode&^windows.ENABLE_VIRTUAL_TERMINAL_INPUT)
	}
	handle := windows.Handle(os.Stdout.Fd())
	var mode uint32
	if windows.GetConsoleMode(handle, &mode) == nil {
		windows.SetConsoleMode(handle, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING)
		setTitle = setWindowsTitle
	}
}

var readConsoleInput = windows.NewLazySystemDLL("kernel32.dll").NewProc("ReadConsoleInputW")
var spaceHeld bool

func windowsViewKey() (rune, error) {
	// INPUT_RECORD contains a 16-byte union after the event type and padding.
	var record struct {
		eventType uint16
		_         uint16
		data      [4]uint32
	}
	var count uint32
	for {
		ok, _, err := readConsoleInput.Call(os.Stdin.Fd(), uintptr(unsafe.Pointer(&record)), 1, uintptr(unsafe.Pointer(&count)))
		if ok == 0 {
			return 0, err
		}
		switch record.eventType {
		case windows.MOUSE_EVENT:
			if record.data[3] == windows.MOUSE_WHEELED {
				delta := int16(record.data[1] >> 16)
				if delta > 0 {
					return wheelUp, nil
				}
				if delta < 0 {
					return wheelDown, nil
				}
			}
		case windows.WINDOW_BUFFER_SIZE_EVENT:
			return resizeView, nil
		case windows.KEY_EVENT:
			virtualKey := record.data[1] >> 16
			ch := rune(record.data[2] >> 16)
			if virtualKey == 32 || ch == ' ' {
				if record.data[0] == 0 {
					spaceHeld = false
					continue
				}
				if spaceHeld || uint16(record.data[1]) > 1 {
					spaceHeld = true
					return repeatedSpace, nil
				}
				spaceHeld = true
				return ' ', nil
			}
			if record.data[0] == 0 {
				continue
			}
			switch virtualKey {
			case 37:
				return left, nil
			case 39:
				return right, nil
			case 46:
				return deleteKey, nil
			case 67:
				if record.data[3]&0x1c == 0x18 || record.data[3]&0x1c == 0x14 {
					continue
				}
			case 38:
				return lineUp, nil
			case 40:
				return lineDown, nil
			case 33:
				return pageUp, nil
			case 34:
				return pageDown, nil
			case 36:
				return firstLine, nil
			case 35:
				return lastLine, nil
			}
			if ch != 0 {
				return ch, nil
			}
		}
	}
}

func setWindowsTitle() func() {
	kernel := windows.NewLazySystemDLL("kernel32.dll")
	get := kernel.NewProc("GetConsoleTitleW")
	set := kernel.NewProc("SetConsoleTitleW")
	var previous [32768]uint16
	get.Call(uintptr(unsafe.Pointer(&previous[0])), uintptr(len(previous)))
	title := windows.StringToUTF16("opendecrypt")
	set.Call(uintptr(unsafe.Pointer(&title[0])))
	return func() {
		set.Call(uintptr(unsafe.Pointer(&previous[0])))
	}
}
