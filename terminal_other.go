//go:build !windows

package main

import "os"

// enableTerminalColors does nothing here: other terminals understand ANSI
// escape codes already. (See terminal_windows.go.)
func enableTerminalColors(terminal *os.File) {}
