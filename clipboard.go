package main

import (
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

// pasterFor returns the function that reads the system clipboard, or nil
// when no tool is installed. It is a variable so tests swap in a fake.
var pasterFor = systemPaster

// systemPaster reads with the first clipboard tool on PATH, or is nil. It
// mirrors systemCopier (app.go).
func systemPaster() func() (string, error) {
	for _, tool := range [][]string{{"pbpaste"}, {"wl-paste", "--no-newline"}, {"xclip", "-selection", "clipboard", "-o"}, {"xsel", "--clipboard", "--output"}} {
		path, err := exec.LookPath(tool[0])
		if err != nil {
			continue
		}
		args := tool[1:]
		return func() (string, error) {
			out, err := exec.Command(path, args...).Output()
			return string(out), err
		}
	}
	return nil
}

// readClipboard reads the clipboard through pasterFor.
func readClipboard() (string, error) {
	paste := pasterFor()
	if paste == nil {
		return "", errors.New("no clipboard tool found (pbpaste, wl-paste, xclip or xsel)")
	}
	text, err := paste()
	if err != nil {
		return "", fmt.Errorf("clipboard: %w", err)
	}
	return text, nil
}

// takeClipboard removes a --clipboard flag from args (words after "--" are
// left alone) and reports whether it was there. With the flag the subcommand
// reads "-" (stdin) fed with the clipboard text, so every subcommand gets
// --clipboard through the one FILE path.
func takeClipboard(args []string) (bool, []string) {
	var rest []string
	found := false
	for i, a := range args {
		if a == "--" {
			rest = append(rest, args[i:]...)
			break
		}
		switch a {
		case "--clipboard", "-clipboard", "--clipboard=true", "-clipboard=true":
			found = true
			continue
		}
		rest = append(rest, a)
	}
	return found, rest
}

// withClipboard turns "--clipboard" in args into a "-" FILE and a stdin that
// holds the clipboard text. Without the flag it returns its inputs.
func withClipboard(args []string, stdin io.Reader) ([]string, io.Reader, error) {
	found, rest := takeClipboard(args)
	if !found {
		return args, stdin, nil
	}
	text, err := readClipboard()
	if err != nil {
		return nil, nil, err
	}
	return append([]string{"-"}, rest...), strings.NewReader(text), nil
}
