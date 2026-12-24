package interpreter

import (
	"bufio"
	"fmt"
	"io"
)

// Keys, for terminal games: cmd_read_key and cmd_wait_key (design.md §10).
//
// At a terminal, the keyboard is switched to key-by-key reading (raw mode,
// through RawMode, set up by main), and a goroutine reads keys into a
// channel, so cmd_read_key can look without waiting. Otherwise (a file, a
// test) keys are read from the input in order, when asked for: that keeps
// tests the same on every run.

// keyReader reads keys; see startKeys.
type keyReader struct {
	input *bufio.Reader
	keys  chan string // at a terminal: keys read in the background (closed at the end of the input)
}

// startKeys gets ready to read keys, the first time a key is asked for.
func (in *Interpreter) startKeys(builtin string) error {
	if in.keyboard != nil {
		return nil
	}
	if in.Input == nil {
		return fmt.Errorf("%s: this program has no input to read keys from", builtin)
	}
	if in.inputReader == nil {
		in.inputReader = bufio.NewReader(in.Input)
	}
	in.keyboard = &keyReader{input: in.inputReader}
	if !in.Terminal || in.RawMode == nil {
		return nil
	}

	restore := in.RawMode()
	if restore == nil {
		return nil // the keyboard couldn't be switched; keys still arrive after Enter
	}
	in.rawRestore = restore
	// In raw mode, a new line doesn't go back to the start of the line by
	// itself, so every "\n" written gets a "\r" before it.
	in.out = &newLineWriter{to: in.out}

	in.keyboard.keys = make(chan string, 64)
	go func() {
		defer close(in.keyboard.keys)
		for {
			key, err := readKey(in.keyboard.input)
			if err != nil {
				return
			}
			// Raw mode turns Ctrl+C into a key; it must still end the program.
			if key == "ctrl+c" && in.OnInterrupt != nil {
				in.OnInterrupt()
				return
			}
			in.keyboard.keys <- key
		}
	}()
	return nil
}

// nextKey gives the next key: waiting for one, or (if wait is false) only
// one that's already been pressed. ended says the input has ended.
func (k *keyReader) nextKey(wait bool) (key string, pressed, ended bool) {
	if k.keys == nil {
		// Not a terminal: read the next key from the input, in order.
		key, err := readKey(k.input)
		return key, err == nil, err != nil
	}
	if wait {
		key, open := <-k.keys
		return key, open, !open
	}
	select {
	case key, open := <-k.keys:
		return key, open, !open
	default:
		return "", false, false
	}
}

// readKey reads one key press and gives its name: "a", "up", "enter", ...
func readKey(input *bufio.Reader) (string, error) {
	ch, _, err := input.ReadRune()
	if err != nil {
		return "", err
	}
	switch {
	case ch == '\r' || ch == '\n':
		return "enter", nil
	case ch == ' ':
		return "space", nil
	case ch == '\t':
		return "tab", nil
	case ch == 127 || ch == 8:
		return "backspace", nil
	case ch == 27:
		return escapeSequence(input), nil
	case ch < 27:
		return "ctrl+" + string(rune('a'+ch-1)), nil // Ctrl+A is 1, Ctrl+C is 3
	}
	return string(ch), nil
}

// escapeSequence reads what comes after an ESC. Arrow keys send ESC [ A
// (or ESC O A); the Escape key alone sends only ESC, with nothing right
// behind it.
func escapeSequence(input *bufio.Reader) string {
	if input.Buffered() == 0 {
		return "escape"
	}
	next, _ := input.ReadByte()
	if next != '[' && next != 'O' {
		_ = input.UnreadByte()
		return "escape"
	}
	// The sequence ends with a byte from @ to ~: A, B, C, D for the arrows.
	var last byte
	for input.Buffered() > 0 {
		last, _ = input.ReadByte()
		if last >= '@' && last <= '~' {
			break
		}
	}
	switch last {
	case 'A':
		return "up"
	case 'B':
		return "down"
	case 'C':
		return "right"
	case 'D':
		return "left"
	}
	return "unknown" // a key ezlang doesn't name yet (like F1 or Home)
}

// newLineWriter writes "\r\n" for every "\n": needed while the keyboard is
// in raw mode, which also stops the terminal from doing it.
type newLineWriter struct {
	to io.Writer
}

func (w *newLineWriter) Write(text []byte) (int, error) {
	fixed := make([]byte, 0, len(text)+8)
	for _, b := range text {
		if b == '\n' {
			fixed = append(fixed, '\r')
		}
		fixed = append(fixed, b)
	}
	if _, err := w.to.Write(fixed); err != nil {
		return 0, err
	}
	return len(text), nil
}
