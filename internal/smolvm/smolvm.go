// Package smolvm wraps the `smolvm` CLI so it can be faked in tests.
package smolvm

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

// CommandRunner is the seam between svm and the smolvm CLI.
type CommandRunner interface {
	// Run executes smolvm and returns captured stdout+stderr.
	Run(ctx context.Context, cmd ...string) ([]byte, error)
	// RunPassthrough executes smolvm with inherited stdio.
	RunPassthrough(ctx context.Context, cmd ...string) error
	// Which reports the resolved path of a program on PATH.
	Which(name string) (string, bool)
}

// CLI implements CommandRunner against the real smolvm binary.
type CLI struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

// Which resolves name on PATH.
func (c *CLI) Which(name string) (string, bool) {
	p, err := exec.LookPath(name)
	if err != nil {
		return "", false
	}
	return p, true
}

// Run executes smolvm with captured output.
func (c *CLI) Run(ctx context.Context, cmd ...string) ([]byte, error) {
	var out bytes.Buffer
	e := exec.CommandContext(ctx, "smolvm", cmd...)
	e.Stdout = &out
	e.Stderr = &out
	if err := e.Run(); err != nil {
		return out.Bytes(), fmt.Errorf("smolvm %s: %w: %s", strings.Join(cmd, " "), err, strings.TrimSpace(out.String()))
	}
	return out.Bytes(), nil
}

// RunPassthrough executes smolvm with inherited stdio.
func (c *CLI) RunPassthrough(ctx context.Context, cmd ...string) error {
	e := exec.CommandContext(ctx, "smolvm", cmd...)
	e.Stdin = c.Stdin
	e.Stdout = c.Stdout
	e.Stderr = c.Stderr
	return e.Run()
}

// ExitCode extracts the exit status from an error implementing ExitCode(),
// such as *exec.ExitError, or 0 for nil.
func ExitCode(err error) int {
	if err == nil {
		return 0
	}
	var ec interface{ ExitCode() int }
	if errors.As(err, &ec) {
		return ec.ExitCode()
	}
	return 1
}
