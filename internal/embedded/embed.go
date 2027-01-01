// Package embedded holds the first-launch assets shipped inside the binary.
package embedded

import (
	"embed"
	"fmt"
)

//go:embed assets/*
var FS embed.FS

func read(name string) []byte {
	b, err := FS.ReadFile(name)
	if err != nil {
		panic(fmt.Sprintf("embedded asset %s unreadable: %v", name, err))
	}
	return b
}

// ConfigYAML returns the canonical built-in config.yaml.
func ConfigYAML() []byte { return read("assets/config.yaml") }

// DefaultSH returns the default profile provision script template.
func DefaultSH() []byte { return read("assets/default.sh") }

// ProvisionSH returns the base image provision script (build VM, as root).
func ProvisionSH() []byte { return read("assets/provision.sh") }
