// Package buildimg implements `svm build`: provisioning a base image and
// publishing a per-profile .smolmachine sidecar.
package buildimg

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"svm/internal/config"
	"svm/internal/embedded"
	"svm/internal/machine"
	"svm/internal/smolvm"
)

var buildVersionVars = []string{
	"PI_VERSION",
	"OPENCODE_VERSION",
	"OMP_VERSION",
	"MAKI_VERSION",
	"GH_VERSION",
	"NTN_VERSION",
	"SMOLVM_VERSION",
}

// Build builds one profile, or all profiles when profile is "".
func Build(ctx context.Context, r smolvm.CommandRunner, cfg *config.SVM, profile, home string, environ []string, keep bool, logf func(string, ...any)) error {
	if _, ok := r.Which("smolvm"); !ok {
		return fmt.Errorf("smolvm is not installed or not on PATH")
	}

	var targets []string
	if profile != "" {
		if !cfg.HasProfile(profile) {
			return fmt.Errorf("unknown profile: %s", profile)
		}
		targets = []string{profile}
	} else {
		targets = cfg.Profiles()
	}

	effs := make(map[string]*config.Effective, len(targets))
	for _, p := range targets {
		e, err := cfg.Effective(p, home)
		if err != nil {
			return err
		}
		effs[p] = e
	}

	imageDir := config.ImageDir(home, environ)
	var defaultImage string

	for _, p := range targets {
		eff := effs[p]
		if err := validateImageName(eff.ImageName); err != nil {
			return err
		}

		// Reuse the default pack for profiles whose provision scripts are
		// identical (file copy: a later default rebuild must not change them).
		if profile == "" && p != config.DefaultProfile && defaultImage != "" &&
			sameStrings(effs[config.DefaultProfile].ProvisionScripts, eff.ProvisionScripts) {
			dst := machine.ImagePath(imageDir, eff.ImageName)
			if err := publish(defaultImage, dst); err != nil {
				return err
			}
			logf("svm: published image: %s (copied from svm-default)\n", dst)
			continue
		}

		built, err := provisionAndPack(ctx, r, eff, home, environ, keep, logf)
		if err != nil {
			return err
		}
		if p == config.DefaultProfile {
			defaultImage = built
		}
	}
	return nil
}

func provisionAndPack(ctx context.Context, r smolvm.CommandRunner, eff *config.Effective, home string, environ []string, keep bool, logf func(string, ...any)) (string, error) {
	buildVM := fmt.Sprintf("svm-build-%s-%d", eff.Profile, time.Now().UnixNano())
	tmpDir, err := os.MkdirTemp(os.TempDir(), "svm-build.")
	if err != nil {
		return "", err
	}
	defer func() {
		if !keep {
			r.Run(ctx, "machine", "stop", "--name", buildVM, "--force")
			r.Run(ctx, "machine", "delete", "--name", buildVM, "-f")
			os.RemoveAll(tmpDir)
		}
	}()

	provPath := filepath.Join(tmpDir, "provision.sh")
	if err := os.WriteFile(provPath, embedded.ProvisionSH(), 0o755); err != nil {
		return "", err
	}

	logf("svm: creating build VM '%s' from %s\n", buildVM, eff.BaseImage)
	if _, err := r.Run(ctx, "machine", "create", "--name", buildVM, "--image", eff.BaseImage, "--net", "--cpus", "4", "--mem", "4096"); err != nil {
		return "", err
	}
	if _, err := r.Run(ctx, "machine", "start", "--name", buildVM); err != nil {
		return "", err
	}

	logf("svm: copying provisioning script into build VM\n")
	if _, err := r.Run(ctx, "machine", "cp", provPath, buildVM+":/tmp/provision.sh"); err != nil {
		return "", err
	}

	logf("svm: provisioning dev tooling and agent harnesses (this takes a few minutes)\n")
	baseArgs := []string{"machine", "exec", "--name", buildVM,
		"-e", "SVM_GUEST_USER=" + eff.GuestUser,
		"-e", "SVM_GUEST_HOME=" + eff.GuestHome,
	}
	baseArgs = append(baseArgs, versionEnv(environ)...)
	baseArgs = append(baseArgs, "bash", "/tmp/provision.sh")
	if err := r.RunPassthrough(ctx, baseArgs...); err != nil {
		return "", err
	}

	if len(eff.ProvisionScripts) > 0 {
		profileScript := filepath.Join(tmpDir, "profile-provision.sh")
		if err := concatenateScripts(eff.ProvisionScripts, profileScript); err != nil {
			return "", err
		}
		if _, err := r.Run(ctx, "machine", "cp", profileScript, buildVM+":/tmp/profile-provision.sh"); err != nil {
			return "", err
		}
		logf("svm: applying provision scripts for profile '%s'\n", eff.Profile)
		if err := r.RunPassthrough(ctx, "machine", "exec", "--name", buildVM, "bash", "/tmp/profile-provision.sh"); err != nil {
			return "", err
		}
	}

	if dirs := mountGuestDirs(eff); len(dirs) > 0 {
		logf("svm: creating guest mount directories\n")
		args := append([]string{"machine", "exec", "--name", buildVM, "--user", eff.GuestUser, "mkdir", "-p"}, dirs...)
		if _, err := r.Run(ctx, args...); err != nil {
			return "", err
		}
	}

	logf("svm: stopping build VM\n")
	if _, err := r.Run(ctx, "machine", "stop", "--name", buildVM); err != nil {
		return "", err
	}

	logf("svm: packing image from build VM\n")
	out := filepath.Join(tmpDir, "out")
	if _, err := r.Run(ctx, "pack", "create", "--from-vm", buildVM, "--no-sign", "--cpus", eff.CPUs, "--mem", eff.Memory, "-o", out); err != nil {
		return "", err
	}
	sidecar := out + ".smolmachine"
	if _, err := os.Stat(sidecar); err != nil {
		return "", fmt.Errorf("packing failed: no .smolmachine produced")
	}

	imageDir := config.ImageDir(home, environ)
	if err := os.MkdirAll(imageDir, 0o755); err != nil {
		return "", err
	}
	final := machine.ImagePath(imageDir, eff.ImageName)
	if err := publish(sidecar, final); err != nil {
		return "", err
	}
	logf("svm: published image: %s\n", final)
	return final, nil
}

// mountGuestDirs returns the deduplicated absolute in-guest targets of every
// configured mount (excluding the cwd mount), so they exist in the packed
// image before `machine start` mounts over them.
func mountGuestDirs(eff *config.Effective) []string {
	seen := map[string]bool{}
	var dirs []string
	for _, m := range eff.Mounts {
		p := machine.GuestPath(m.Guest, eff.GuestHome)
		if !seen[p] {
			seen[p] = true
			dirs = append(dirs, p)
		}
	}
	return dirs
}

func versionEnv(environ []string) []string {
	env := envMap(environ)
	var args []string
	for _, k := range buildVersionVars {
		if v := env[k]; v != "" {
			args = append(args, "-e", k+"="+v)
		}
	}
	return args
}

func concatenateScripts(paths []string, dest string) error {
	var b strings.Builder
	for _, p := range paths {
		if _, err := os.Stat(p); err != nil {
			return fmt.Errorf("provision script not found: %s", p)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		b.Write(data)
		b.WriteByte('\n')
	}
	return os.WriteFile(dest, []byte(b.String()), 0o755)
}

func publish(src, dest string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	tmp := fmt.Sprintf("%s.tmp.%d", dest, os.Getpid())
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, dest)
}

func validateImageName(name string) error {
	if name == "" || strings.Contains(name, "/") {
		return fmt.Errorf("invalid image name: %q", name)
	}
	return nil
}

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func envMap(environ []string) map[string]string {
	out := make(map[string]string, len(environ))
	for _, kv := range environ {
		if i := strings.IndexByte(kv, '='); i >= 0 {
			out[kv[:i]] = kv[i+1:]
		}
	}
	return out
}
