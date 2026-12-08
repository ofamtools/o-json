// Package clipboard adapts the platform clipboard commands.
package clipboard

import (
	"context"
	"errors"
	"os/exec"
	"strings"
)

var readers = [][]string{{"pbpaste"}, {"wl-paste", "--no-newline"}, {"xclip", "-selection", "clipboard", "-o"}, {"xsel", "--clipboard", "--output"}}
var writers = [][]string{{"pbcopy"}, {"wl-copy"}, {"xclip", "-selection", "clipboard"}, {"xsel", "--clipboard", "--input"}}

func find(tools [][]string) (string, []string, bool) {
	for _, tool := range tools {
		if path, err := exec.LookPath(tool[0]); err == nil {
			return path, tool[1:], true
		}
	}
	return "", nil, false
}

func CanRead() bool {
	_, _, ok := find(readers)
	return ok
}

func CanWrite() bool {
	_, _, ok := find(writers)
	return ok
}

func Read(ctx context.Context) (string, error) {
	path, args, ok := find(readers)
	if !ok {
		return "", errors.New("no clipboard tool found (pbpaste, wl-paste, xclip or xsel)")
	}
	out, err := exec.CommandContext(ctx, path, args...).Output()
	return string(out), err
}

func Write(ctx context.Context, text string) error {
	path, args, ok := find(writers)
	if !ok {
		return errors.New("no clipboard tool found (pbcopy, wl-copy, xclip or xsel)")
	}
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}
