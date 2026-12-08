// Package terminal owns the terminal program and tutorial capture transport.
package terminal

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"

	tea "charm.land/bubbletea/v2"
)

func Run(ctx context.Context, model any) error {
	m, ok := model.(tea.Model)
	if !ok {
		return errors.New("terminal run requires a tea.Model")
	}
	_, err := tea.NewProgram(m, tea.WithContext(ctx)).Run()
	return err
}

func vhsBinary() (string, error) {
	if path, err := exec.LookPath("vhs"); err == nil {
		return path, nil
	}
	const brewVHS = "/opt/homebrew/bin/vhs"
	if info, err := os.Stat(brewVHS); err == nil && !info.IsDir() {
		return brewVHS, nil
	}
	return "", errors.New("vhs binary not found on PATH or at /opt/homebrew/bin/vhs")
}

type Capture struct {
	Tape, Video, Dir string
	Stdout, Stderr   io.Writer
}

func RenderTutorial(ctx context.Context, capture Capture) error {
	path, err := vhsBinary()
	if err != nil {
		return err
	}
	cfg, err := os.MkdirTemp("", "o-json-tut-cfg-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(cfg)
	cmd := exec.CommandContext(ctx, path, capture.Tape, "-o", capture.Video)
	cmd.Dir, cmd.Stdout, cmd.Stderr = capture.Dir, capture.Stdout, capture.Stderr
	cmd.Env = append(os.Environ(), "XDG_CONFIG_HOME="+cfg)
	return cmd.Run()
}
