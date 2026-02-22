package input

import (
	"errors"
	"fmt"
	"io"
	"os"
)

var ErrNoInput = errors.New("no markdown input provided")

// Read reads markdown from a file path or stdin.
// Path precedence:
// 1) Non-empty and not "-": read file.
// 2) "-" or empty with piped stdin: read stdin.
func Read(path string, stdin *os.File) ([]byte, error) {
	if path != "" && path != "-" {
		b, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", path, err)
		}
		return b, nil
	}

	isPipe, err := HasPipedData(stdin)
	if err != nil {
		return nil, err
	}
	if !isPipe {
		return nil, ErrNoInput
	}

	b, err := io.ReadAll(stdin)
	if err != nil {
		return nil, fmt.Errorf("read stdin: %w", err)
	}
	return b, nil
}

func HasPipedData(stdin *os.File) (bool, error) {
	info, err := stdin.Stat()
	if err != nil {
		return false, fmt.Errorf("stat stdin: %w", err)
	}
	return (info.Mode() & os.ModeCharDevice) == 0, nil
}
