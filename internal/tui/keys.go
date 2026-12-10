package tui

import "io"

// Key represents a normalized terminal keystroke.
type Key int

const (
	KeyNone Key = iota
	KeyUp
	KeyDown
	KeySpace
	KeyEnter
	KeyBack
	KeyQuit
)

// ReadKey reads a single keystroke or ANSI escape sequence from r.
func ReadKey(r io.Reader) (Key, error) {
	var buf [4]byte
	n, err := r.Read(buf[:1])
	if err != nil {
		return KeyNone, err
	}
	if n == 0 {
		return KeyNone, nil
	}

	switch buf[0] {
	case 3: // Ctrl+C
		return KeyQuit, nil
	case 'q', 'Q':
		return KeyQuit, nil
	case 'b', 'B':
		return KeyBack, nil
	case ' ':
		return KeySpace, nil
	case '\r', '\n':
		return KeyEnter, nil
	case 'k', 'K':
		return KeyUp, nil
	case 'j', 'J':
		return KeyDown, nil
	case 0x1b: // Escape or ANSI arrow sequence
		n2, err := r.Read(buf[1:2])
		if err != nil || n2 == 0 {
			return KeyBack, nil
		}
		if buf[1] == '[' || buf[1] == 'O' {
			n3, err := r.Read(buf[2:3])
			if err != nil || n3 == 0 {
				return KeyBack, nil
			}
			switch buf[2] {
			case 'A':
				return KeyUp, nil
			case 'B':
				return KeyDown, nil
			}
		}
		return KeyBack, nil
	default:
		return KeyNone, nil
	}
}
