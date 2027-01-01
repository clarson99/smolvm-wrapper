// Package machine manages smolvm machines on behalf of svm.
package machine

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"svm/internal/config"
	"svm/internal/smolvm"
)

// Label keys stored on machines created by svm.
const (
	LabelManaged    = "svm.managed"
	LabelCWD        = "svm.cwd"
	LabelImage      = "svm.image"
	LabelProfile    = "svm.profile"
	LabelMounts     = "svm.mounts"
	LabelMountsHash = "svm.mounts_hash"
)

// Machine is one element of `smolvm machine ls --json`.
type Machine struct {
	Name   string            `json:"name"`
	State  string            `json:"state"`
	Labels map[string]string `json:"labels"`
}

// Client issues machine operations through a CommandRunner.
type Client struct {
	runner smolvm.CommandRunner
}

// New wires a Client to the given runner.
func New(r smolvm.CommandRunner) *Client { return &Client{runner: r} }

// List returns every machine smolvm knows about.
func (c *Client) List(ctx context.Context) ([]Machine, error) {
	out, err := c.runner.Run(ctx, "machine", "ls", "--json")
	if err != nil {
		return nil, err
	}
	if len(strings.TrimSpace(string(out))) == 0 {
		return nil, nil
	}
	var ms []Machine
	if err := json.Unmarshal(out, &ms); err != nil {
		return nil, fmt.Errorf("parsing smolvm machine ls output: %w", err)
	}
	return ms, nil
}

// Managed returns machines this project manages (svm.managed=1).
func (c *Client) Managed(ctx context.Context) ([]Machine, error) {
	ms, err := c.List(ctx)
	if err != nil {
		return nil, err
	}
	var out []Machine
	for _, m := range ms {
		if m.Labels[LabelManaged] == "1" {
			out = append(out, m)
		}
	}
	return out, nil
}

// State returns a machine's state and whether it exists.
func (c *Client) State(ctx context.Context, name string) (string, bool) {
	ms, err := c.List(ctx)
	if err != nil {
		return "", false
	}
	for _, m := range ms {
		if m.Name == name {
			return m.State, true
		}
	}
	return "", false
}

// Label returns the value of key on a machine ("" if unset or absent).
func (c *Client) Label(ctx context.Context, name, key string) string {
	ms, err := c.List(ctx)
	if err != nil {
		return ""
	}
	for _, m := range ms {
		if m.Name == name {
			return m.Labels[key]
		}
	}
	return ""
}

// Stop stops a machine gracefully.
func (c *Client) Stop(ctx context.Context, name string) error {
	_, err := c.runner.Run(ctx, "machine", "stop", "--name", name)
	return err
}

// StopForce stops a machine immediately.
func (c *Client) StopForce(ctx context.Context, name string) error {
	_, err := c.runner.Run(ctx, "machine", "stop", "--name", name, "--force")
	return err
}

// Delete deletes a machine configuration.
func (c *Client) Delete(ctx context.Context, name string) error {
	_, err := c.runner.Run(ctx, "machine", "delete", "--name", name, "-f")
	return err
}

// DataDir returns the on-disk data directory for a machine.
func (c *Client) DataDir(ctx context.Context, name string) (string, error) {
	out, err := c.runner.Run(ctx, "machine", "data-dir", "--name", name)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// StatusCmd reports `smolvm machine status` for a machine.
func (c *Client) StatusCmd(ctx context.Context, name string) ([]byte, error) {
	return c.runner.Run(ctx, "machine", "status", "--name", name)
}

// Ensure creates or starts the VM for a directory+profile, returning its name.
func (c *Client) Ensure(ctx context.Context, eff *config.Effective, cwd, hostHome, imageDir string, allowHomeMount bool, environ []string, warn func(string, ...any)) (string, error) {
	name := MachineName(eff.MachinePrefix, eff.Profile, cwd)
	image := ImagePath(imageDir, eff.ImageName)

	if eff.MountCwd {
		if err := refuseHomeMount(cwd, hostHome, allowHomeMount); err != nil {
			return "", err
		}
	}

	specs := BuildMountSpecs(eff.Mounts, cwd, eff.MountCwd, hostHome, eff.GuestHome, warn)
	mountsLabel := MountsJoin(specs)
	mountsHash := MountsHash(specs)

	state, exists := c.State(ctx, name)
	created := false

	if !exists {
		if _, err := os.Stat(image); err != nil {
			return "", fmt.Errorf("VM image not found: %s (run 'svm build' first)", image)
		}
		warn("svm: creating VM '%s' for %s\n", name, cwd)

		args := []string{
			"machine", "create",
			"--name", name,
			"--from", image,
			"--user", eff.GuestUser,
			"--cpus", eff.CPUs,
			"--mem", eff.Memory,
			"--label", LabelManaged + "=1",
			"--label", LabelCWD + "=" + cwd,
			"--label", LabelProfile + "=" + eff.Profile,
			"--label", LabelImage + "=" + eff.ImageName,
			"--label", LabelMounts + "=" + mountsLabel,
			"--label", LabelMountsHash + "=" + mountsHash,
		}
		args = append(args, strings.Fields(eff.NetFlags)...)
		sshArgs, err := SSHAgentFlag(eff.SSHAgent, envValue(environ, "SSH_AUTH_SOCK"))
		if err != nil {
			return "", err
		}
		args = append(args, sshArgs...)
		args = append(args, strings.Fields(eff.ExtraFlags)...)
		for _, spec := range specs {
			args = append(args, "-v", spec)
		}
		args = append(args, "--", "sleep", "infinity")
		if _, err := c.runner.Run(ctx, args...); err != nil {
			return "", err
		}
		created = true
		state = "stopped"
	} else {
		currentHash := c.Label(ctx, name, LabelMountsHash)
		if currentHash != mountsHash {
			if state == "running" {
				warn("svm: warning: mounts changed since VM '%s' was created; stop it (svm stop) and relaunch to apply the new mounts\n", name)
			} else {
				currentLabel := c.Label(ctx, name, LabelMounts)
				warn("svm: updating mounts for VM '%s'\n", name)
				if err := c.ReconcileMounts(ctx, name, currentLabel, mountsLabel, currentLabel != ""); err != nil {
					return "", err
				}
				if _, err := c.runner.Run(ctx, "machine", "update", "--name", name,
					"--label", LabelMounts+"="+mountsLabel,
					"--label", LabelMountsHash+"="+mountsHash,
				); err != nil {
					return "", err
				}
			}
		}
	}

	if state != "running" {
		warn("svm: starting VM '%s'\n", name)
		if _, err := c.runner.Run(ctx, "machine", "start", "--name", name); err != nil {
			return "", err
		}
	}

	if created {
		c.copyGitConfig(ctx, name, eff, hostHome)
	}
	return name, nil
}

// Exec runs cmd inside a machine as the configured user.
func (c *Client) Exec(ctx context.Context, name, workdir, user string, tty bool, envArgs, secretArgs []string, cmd ...string) error {
	args := []string{"machine", "exec", "--name", name}
	if workdir != "" {
		args = append(args, "--workdir", workdir)
	}
	args = append(args, "--user", user, "-i")
	if tty {
		args = append(args, "-t")
	}
	args = append(args, envArgs...)
	args = append(args, secretArgs...)
	args = append(args, cmd...)
	return c.runner.RunPassthrough(ctx, args...)
}

// ReconcileMounts ports svm_update_machine_mounts: remove specs no longer
// configured, add newly configured ones.
func (c *Client) ReconcileMounts(ctx context.Context, name, oldJoined, newJoined string, oldRecorded bool) error {
	old := splitSemi(oldJoined)
	newSpecs := splitSemi(newJoined)
	for _, spec := range old {
		if spec == "" || contains(newSpecs, spec) {
			continue
		}
		if _, err := c.runner.Run(ctx, "machine", "update", "--name", name, "--remove-volume", spec); err != nil {
			if oldRecorded {
				return fmt.Errorf("failed to update mounts for VM '%s' (run 'svm reset' to recreate it)", name)
			}
			continue
		}
	}
	for _, spec := range newSpecs {
		if spec == "" || contains(old, spec) {
			continue
		}
		if _, err := c.runner.Run(ctx, "machine", "update", "--name", name, "-v", spec); err != nil {
			return fmt.Errorf("failed to update mounts for VM '%s' (run 'svm reset' to recreate it)", name)
		}
	}
	return nil
}

func (c *Client) copyGitConfig(ctx context.Context, name string, eff *config.Effective, hostHome string) {
	src := filepath.Join(hostHome, ".gitconfig")
	if _, err := os.Stat(src); err != nil {
		return
	}
	dst := name + ":" + filepath.Join(eff.GuestHome, ".gitconfig")
	if _, err := c.runner.Run(ctx, "machine", "cp", src, dst); err == nil {
		// Best effort: fix ownership now that the guest user exists.
		c.runner.Run(ctx, "machine", "exec", "--name", name, "chown",
			eff.GuestUser+":"+eff.GuestUser, filepath.Join(eff.GuestHome, ".gitconfig"))
	}
}

func refuseHomeMount(cwd, hostHome string, allow bool) error {
	if allow {
		return nil
	}
	cwdAbs, err := filepath.Abs(cwd)
	if err != nil {
		cwdAbs = cwd
	}
	homeReal := hostHome
	if r, err := filepath.EvalSymlinks(hostHome); err == nil {
		homeReal = r
	}
	contains := false
	if rel, err := filepath.Rel(cwdAbs, homeReal); err == nil {
		contains = rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)))
	}
	if contains {
		return fmt.Errorf("refusing to mount %s into a VM because it contains $HOME (%s); cd into a project directory (or set %s=1)", cwdAbs, homeReal, config.EnvAllowHomeMount)
	}
	return nil
}
