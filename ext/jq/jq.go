// Package jq executes jq without exposing process management to its callers.
package jq

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"strings"
	"time"
)

// Invocation is the exact JSON input and jq expression supplied to the process.
type Invocation struct {
	Raw        string
	Expression string
}

// ProcessOutput holds jq's compact output stream.
type ProcessOutput struct {
	stdout string
}

func (o ProcessOutput) Stdout() string { return o.stdout }

// Run executes jq directly, captures output and respects context cancellation.
func Run(ctx context.Context, input Invocation) (ProcessOutput, error) {
	bin, err := exec.LookPath("jq")
	if err != nil {
		return ProcessOutput{}, errors.New("jq not found on PATH: install jq to run queries")
	}
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, bin, "-c", "--", input.Expression)
	cmd.Stdin = strings.NewReader(input.Raw)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.WaitDelay = time.Second
	err = cmd.Run()
	if ctx.Err() != nil {
		return ProcessOutput{}, ctx.Err()
	}
	if err != nil {
		return ProcessOutput{}, processError(stderr.String(), err)
	}
	return ProcessOutput{stdout: stdout.String()}, nil
}

// processError keeps jq's own message lines and drops its caret drawings and
// error counts.
func processError(stderr string, err error) error {
	var msgs []string
	for line := range strings.Lines(stderr) {
		line = strings.TrimSpace(line)
		rest, ok := strings.CutPrefix(line, "jq: ")
		if ok && !strings.HasSuffix(rest, "compile error") && !strings.HasSuffix(rest, "compile errors") {
			msgs = append(msgs, strings.TrimPrefix(rest, "error: "))
		}
	}
	if len(msgs) == 0 {
		if s := strings.TrimSpace(stderr); s != "" {
			msgs = append(msgs, strings.SplitN(s, "\n", 2)[0])
		} else {
			msgs = append(msgs, err.Error())
		}
	}
	return errors.New("jq: " + strings.Join(msgs, "; "))
}
