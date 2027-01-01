// Package testutil provides a fake smolvm.CommandRunner for tests.
package testutil

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
)

// ExitError is a minimal error carrying an exit code.
type ExitError struct{ Code int }

func (e *ExitError) Error() string { return fmt.Sprintf("exit status %d", e.Code) }
func (e *ExitError) ExitCode() int { return e.Code }

// FakeRunner records every invocation and returns scripted output.
type FakeRunner struct {
	mu sync.Mutex

	Calls        [][]string
	Passthroughs [][]string

	// Script is stdout for Run, keyed by arguments joined on \x00.
	Script map[string]string
	// RunErr is a non-nil error to return from Run.
	RunErr map[string]error
	// PassCode is the exit code returned by RunPassthrough (0 = success).
	PassCode map[string]int

	Found   map[string]string // Which() → path
	Missing map[string]bool   // Which() → not found

	// PackSidecar, when true, writes <out>.smolmachine for `pack create -o`.
	PackSidecar bool
}

func NewFake() *FakeRunner {
	return &FakeRunner{
		Script:   map[string]string{},
		RunErr:   map[string]error{},
		PassCode: map[string]int{},
		Found:    map[string]string{},
		Missing:  map[string]bool{},
	}
}

func key(args []string) string { return strings.Join(args, "\x00") }

func (f *FakeRunner) Run(_ context.Context, args ...string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Calls = append(f.Calls, args)
	if f.PackSidecar && len(args) >= 2 && args[0] == "pack" && args[1] == "create" {
		for i := 0; i < len(args)-1; i++ {
			if args[i] == "-o" {
				_ = os.WriteFile(args[i+1]+".smolmachine", []byte("sidecar"), 0o644)
			}
		}
	}
	k := key(args)
	if err := f.RunErr[k]; err != nil {
		return []byte(f.Script[k]), err
	}
	return []byte(f.Script[k]), nil
}

func (f *FakeRunner) RunPassthrough(_ context.Context, args ...string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Passthroughs = append(f.Passthroughs, args)
	if code := f.PassCode[key(args)]; code != 0 {
		return &ExitError{Code: code}
	}
	return nil
}

func (f *FakeRunner) Which(name string) (string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Missing[name] {
		return "", false
	}
	if p := f.Found[name]; p != "" {
		return p, true
	}
	return "/usr/bin/" + name, true
}

// CountCalls counts invocations matching prefix.
func (f *FakeRunner) CountCalls(prefix ...string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.Calls {
		if len(c) >= len(prefix) {
			ok := true
			for i := range prefix {
				if c[i] != prefix[i] {
					ok = false
					break
				}
			}
			if ok {
				n++
			}
		}
	}
	return n
}

// FindCall returns the first recorded invocation matching prefix, or nil.
func (f *FakeRunner) FindCall(prefix ...string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.Calls {
		if len(c) >= len(prefix) {
			ok := true
			for i := range prefix {
				if c[i] != prefix[i] {
					ok = false
					break
				}
			}
			if ok {
				return c
			}
		}
	}
	return nil
}
