package main

import (
	"os"

	"golang.org/x/sys/windows"
)

// enableTerminalColors switches on ANSI escape codes in the Windows console,
// so colors and cursor control also work in a real cmd.exe (design.md §10).
func enableTerminalColors(terminal *os.File) {
	handle := windows.Handle(terminal.Fd())
	var mode uint32
	if windows.GetConsoleMode(handle, &mode) == nil {
		_ = windows.SetConsoleMode(handle, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING)
	}
}
