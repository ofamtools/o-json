// Package browser opens a URL with the platform's registered handler.
package browser

import (
	"context"
	"os/exec"
	"runtime"
)

func find() (string, error) {
	if runtime.GOOS == "darwin" {
		return exec.LookPath("open")
	}
	return exec.LookPath("xdg-open")
}

func Available() bool {
	_, err := find()
	return err == nil
}

func Open(ctx context.Context, target string) error {
	path, err := find()
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, path, target)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
