package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"svm/internal/config"
	"svm/internal/machine"
	"svm/internal/testutil"
)

func runCLI(t *testing.T, fake *testutil.FakeRunner, home string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = run(context.Background(), args, strings.NewReader(""), &out, &errOut,
		[]string{"HOME=" + home}, func() (string, error) { return "/projects/foo", nil }, fake)
	return code, out.String(), errOut.String()
}

func writeMinimalConfig(t *testing.T, home string) string {
	t.Helper()
	dir := filepath.Join(home, ".config", "svm")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config.yaml")
	doc := `svm:
  SVM_DEFAULT_EXE: bash
  SVM_CPUS: "4"
  SVM_MEMORY: "8192"
  SVM_SSH_AGENT: auto
  PROFILES:
    - omp: {SVM_PROFILE_NAME: omp, SVM_DEFAULT_EXE: omp}
`
	if err := os.WriteFile(path, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestResetConfigBacksUpAndRestores(t *testing.T) {
	home := t.TempDir()
	writeMinimalConfig(t, home)
	fake := testutil.NewFake()
	code, out, _ := runCLI(t, fake, home, "reset", "config")
	if code != 0 {
		t.Fatalf("code = %d", code)
	}
	if !strings.Contains(out, "config reset") {
		t.Errorf("output = %q", out)
	}
	// The old file was backed up and the built-in one written in its place.
	baks, err := filepath.Glob(filepath.Join(home, ".config", "svm", "config.yaml.*.bak"))
	if err != nil || len(baks) != 1 {
		t.Fatalf("backup files = %v, err = %v (want exactly one)", baks, err)
	}
	data, err := os.ReadFile(config.ConfigPath(home))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "SVM_IMAGE_NAME_PREFIX") {
		t.Error("config.yaml was not restored to built-in defaults")
	}
}

func TestResetScriptsBacksUpAndRestores(t *testing.T) {
	home := t.TempDir()
	writeMinimalConfig(t, home)
	dir := filepath.Join(home, ".config", "svm", "provision")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Seed a script so the reset backs it up.
	if err := os.WriteFile(filepath.Join(dir, "default.sh"), []byte("#!/bin/sh\n# old\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	fake := testutil.NewFake()
	code, out, _ := runCLI(t, fake, home, "reset", "scripts")
	if code != 0 {
		t.Fatalf("code = %d", code)
	}
	if !strings.Contains(out, "provision scripts reset") {
		t.Errorf("output = %q", out)
	}
	baks, err := filepath.Glob(filepath.Join(dir, "default.sh.*.bak"))
	if err != nil || len(baks) != 1 {
		t.Fatalf("backup files = %v, err = %v (want exactly one)", baks, err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "default.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "Installing common developer tooling") {
		t.Error("default.sh was not restored to the built-in script")
	}
	if _, err := os.Stat(filepath.Join(dir, "omp.sh")); err != nil {
		t.Errorf("omp.sh not written: %v", err)
	}
}

func TestResetUsage(t *testing.T) {
	home := t.TempDir()
	writeMinimalConfig(t, home)
	fake := testutil.NewFake()
	code, _, errOut := runCLI(t, fake, home, "reset")
	if code != 2 {
		t.Fatalf("code = %d, want 2", code)
	}
	if !strings.Contains(errOut, "svm reset vm") {
		t.Errorf("stderr = %q", errOut)
	}
}

func TestResetVMDefaultProfile(t *testing.T) {
	home := t.TempDir()
	writeMinimalConfig(t, home)
	fake := testutil.NewFake()
	code, out, _ := runCLI(t, fake, home, "reset", "vm")
	if code != 0 {
		t.Fatalf("code = %d", code)
	}
	if !strings.Contains(out, "No VM for /projects/foo (svm-default-") {
		t.Errorf("output = %q", out)
	}
}

func TestResetVMProfileFlag(t *testing.T) {
	home := t.TempDir()
	writeMinimalConfig(t, home)
	fake := testutil.NewFake()
	code, out, _ := runCLI(t, fake, home, "reset", "vm", "--profile", "omp")
	if code != 0 {
		t.Fatalf("code = %d", code)
	}
	if !strings.Contains(out, "No VM for /projects/foo (svm-omp-") {
		t.Errorf("output = %q", out)
	}
}

func TestHelpDoesNotBootstrap(t *testing.T) {
	home := filepath.Join(t.TempDir(), "nope")
	fake := testutil.NewFake()
	code, out, _ := runCLI(t, fake, home, "help")
	if code != 0 {
		t.Fatalf("code = %d", code)
	}
	if !strings.Contains(out, "svm build") {
		t.Errorf("help output missing build line: %q", out)
	}
	if !strings.Contains(out, "Welcome to svm!") {
		t.Errorf("help output missing quickstart header: %q", out)
	}
	if !strings.Contains(out, "~/.local/bin") {
		t.Errorf("help output missing install path: %q", out)
	}
	if _, err := os.Stat(config.ConfigPath(home)); !os.IsNotExist(err) {
		t.Error("help must not create config")
	}
}

func TestConfigDefaultsDoesNotBootstrap(t *testing.T) {
	home := filepath.Join(t.TempDir(), "nope")
	fake := testutil.NewFake()
	code, out, _ := runCLI(t, fake, home, "config", "defaults")
	if code != 0 || !strings.Contains(out, "SVM_PROFILE_NAME") {
		t.Errorf("code=%d out=%q", code, out)
	}
	if _, err := os.Stat(config.ConfigPath(home)); !os.IsNotExist(err) {
		t.Error("config defaults must not create config")
	}
}

func TestBootstrapOnFirstLaunch(t *testing.T) {
	home := t.TempDir()
	fake := testutil.NewFake()
	code, _, errOut := runCLI(t, fake, home, "ls")
	if code != 0 {
		t.Fatalf("code = %d", code)
	}
	if !strings.Contains(errOut, "Welcome to svm!") {
		t.Errorf("missing quickstart on stderr: %q", errOut)
	}
	if _, err := os.Stat(config.ConfigPath(home)); err != nil {
		t.Errorf("config.yaml not created: %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, ".config", "svm", "provision", "default.sh")); err != nil {
		t.Errorf("default.sh not created: %v", err)
	}
	for _, d := range []string{filepath.Join(".local", "share", "svm", "images"), filepath.Join(".local", "logs", "svm")} {
		if _, err := os.Stat(filepath.Join(home, d)); err != nil {
			t.Errorf("dir %s not created: %v", d, err)
		}
	}
}

func TestSmolvmMissingBlocksBootstrap(t *testing.T) {
	home := t.TempDir()
	fake := testutil.NewFake()
	fake.Missing["smolvm"] = true
	code, _, errOut := runCLI(t, fake, home, "ls")
	if code != 1 {
		t.Fatalf("code = %d, want 1", code)
	}
	if !strings.Contains(errOut, "smolvm is not installed") {
		t.Errorf("stderr = %q", errOut)
	}
	if _, err := os.Stat(config.ConfigPath(home)); !os.IsNotExist(err) {
		t.Error("config must not be created when smolvm is missing")
	}
}

func TestUnknownProfile(t *testing.T) {
	home := t.TempDir()
	writeMinimalConfig(t, home)
	fake := testutil.NewFake()
	code, _, errOut := runCLI(t, fake, home, "bogus")
	if code != 1 || !strings.Contains(errOut, "unknown profile: bogus") || !strings.Contains(errOut, "available profiles:") {
		t.Errorf("code=%d stderr=%q", code, errOut)
	}
}

func TestExecAndShUsage(t *testing.T) {
	home := t.TempDir()
	writeMinimalConfig(t, home)
	fake := testutil.NewFake()

	code, _, errOut := runCLI(t, fake, home, "exec")
	if code != 2 || !strings.Contains(errOut, "usage: svm exec") {
		t.Errorf("exec: code=%d stderr=%q", code, errOut)
	}
	code, _, errOut = runCLI(t, fake, home, "sh", "zsh")
	if code != 2 || !strings.Contains(errOut, "usage: svm sh") {
		t.Errorf("sh: code=%d stderr=%q", code, errOut)
	}
}

func TestVmsEmpty(t *testing.T) {
	home := t.TempDir()
	writeMinimalConfig(t, home)
	fake := testutil.NewFake()

	code, out, _ := runCLI(t, fake, home, "vms")
	if code != 0 || !strings.Contains(out, "No smolvm VMs managed by svm") {
		t.Errorf("code=%d out=%q", code, out)
	}
	code, out, _ = runCLI(t, fake, home, "vms", "--all")
	if code != 0 || !strings.Contains(out, "No smolvm VMs.") {
		t.Errorf("--all: code=%d out=%q", code, out)
	}
}

func TestLsManagedTable(t *testing.T) {
	home := t.TempDir()
	writeMinimalConfig(t, home)
	fake := testutil.NewFake()
	fake.Script["machine\x00ls\x00--json"] = `[
	  {"name":"m1","state":"running","labels":{"svm.managed":"1","svm.cwd":"/p","svm.profile":"default","svm.image":"svm-default"}},
	  {"name":"other","state":"stopped","labels":{}}
	]`

	code, out, _ := runCLI(t, fake, home, "vms")
	if code != 0 {
		t.Fatalf("code = %d", code)
	}
	if !strings.Contains(out, "m1") || strings.Contains(out, "other") {
		t.Errorf("managed filter wrong: %q", out)
	}
	if !strings.Contains(out, "NAME") || !strings.Contains(out, "PROFILE") {
		t.Errorf("missing headers: %q", out)
	}
}

func TestLsCombinedSections(t *testing.T) {
	home := t.TempDir()
	writeMinimalConfig(t, home)
	fake := testutil.NewFake()

	code, out, _ := runCLI(t, fake, home, "ls")
	if code != 0 {
		t.Fatalf("code = %d", code)
	}
	for _, s := range []string{"Images:", "VMs:", "Disks:"} {
		if !strings.Contains(out, s) {
			t.Errorf("svm ls missing section %q: %q", s, out)
		}
	}
}

func TestBareSvmRunsBashAndLeavesRunning(t *testing.T) {
	home := t.TempDir()
	writeMinimalConfig(t, home)
	if err := os.MkdirAll(filepath.Join(home, ".local", "share", "svm", "images"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".local", "share", "svm", "images", "svm-default.smolmachine"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	fake := testutil.NewFake()

	code, _, _ := runCLI(t, fake, home)
	if code != 0 {
		t.Fatalf("code = %d", code)
	}
	var ranBash bool
	for _, c := range fake.Passthroughs {
		if len(c) >= 2 && c[len(c)-2] == "bash" && c[len(c)-1] == "-l" {
			ranBash = true
		}
	}
	if !ranBash {
		t.Errorf("passthroughs = %v, want a bash exec", fake.Passthroughs)
	}
	if c := fake.FindCall("machine", "stop", "--name"); c != nil && len(c) >= 5 && c[3] == "--force" {
		t.Errorf("bare svm must not force-stop the VM: %v", c)
	}
}

func TestBareSvmHonorsDefaultExe(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".config", "svm")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	doc := `svm:
  SVM_DEFAULT_EXE: omp
  SVM_CPUS: "4"
  SVM_MEMORY: "8192"
  SVM_SSH_AGENT: auto
`
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, ".local", "share", "svm", "images"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".local", "share", "svm", "images", "svm-default.smolmachine"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	fake := testutil.NewFake()

	code, _, errOut := runCLI(t, fake, home) // bare `svm`
	if code != 0 {
		t.Fatalf("code = %d stderr=%q", code, errOut)
	}
	var ranOmp bool
	for _, c := range fake.Passthroughs {
		if len(c) > 0 && c[len(c)-1] == "omp" {
			ranOmp = true
		}
	}
	if !ranOmp {
		t.Errorf("passthroughs = %v, want an omp exec honoring SVM_DEFAULT_EXE", fake.Passthroughs)
	}
}

func TestProfileLaunchStopsOnExit(t *testing.T) {
	home := t.TempDir()
	writeMinimalConfig(t, home)
	if err := os.MkdirAll(filepath.Join(home, ".local", "share", "svm", "images"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".local", "share", "svm", "images", "svm-omp.smolmachine"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	fake := testutil.NewFake()

	code, _, errOut := runCLI(t, fake, home, "omp")
	if code != 0 {
		t.Fatalf("code = %d stderr=%q", code, errOut)
	}
	var ranOmp bool
	for _, c := range fake.Passthroughs {
		if len(c) > 0 && c[len(c)-1] == "omp" {
			ranOmp = true
		}
	}
	if !ranOmp {
		t.Errorf("passthroughs = %v, want an omp exec", fake.Passthroughs)
	}
	name := machine.MachineName("svm", "omp", "/projects/foo")
	if c := fake.FindCall("machine", "stop", "--name", name, "--force"); c == nil {
		t.Errorf("profile launch must force-stop VM %q; calls=%v", name, fake.Calls)
	}
}

func TestShProfileFlag(t *testing.T) {
	for _, flag := range []string{"-p", "--profile"} {
		t.Run(flag, func(t *testing.T) {
			home := t.TempDir()
			writeMinimalConfig(t, home)
			if err := os.MkdirAll(filepath.Join(home, ".local", "share", "svm", "images"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(home, ".local", "share", "svm", "images", "svm-omp.smolmachine"), []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
			fake := testutil.NewFake()

			code, _, errOut := runCLI(t, fake, home, "sh", flag, "omp")
			if code != 0 {
				t.Fatalf("code = %d stderr=%q", code, errOut)
			}
			var ranBash bool
			for _, c := range fake.Passthroughs {
				if len(c) >= 2 && c[len(c)-2] == "bash" && c[len(c)-1] == "-l" {
					ranBash = true
				}
			}
			if !ranBash {
				t.Errorf("passthroughs = %v, want a bash -l exec in the omp VM", fake.Passthroughs)
			}
			for _, c := range fake.Passthroughs {
				if len(c) > 0 && c[len(c)-1] == "omp" {
					t.Errorf("svm sh -p must not exec %q: %v", "omp", fake.Passthroughs)
				}
			}
			if c := fake.FindCall("machine", "stop", "--name"); c != nil {
				t.Errorf("svm sh -p must not force-stop the VM: %v", c)
			}
		})
	}
}
func TestExecProfileFlag(t *testing.T) {
	for _, flag := range []string{"-p", "--profile"} {
		t.Run(flag, func(t *testing.T) {
			home := t.TempDir()
			writeMinimalConfig(t, home)
			if err := os.MkdirAll(filepath.Join(home, ".local", "share", "svm", "images"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(home, ".local", "share", "svm", "images", "svm-omp.smolmachine"), []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
			fake := testutil.NewFake()

			code, _, errOut := runCLI(t, fake, home, "exec", flag, "omp", "df", "-h")
			if code != 0 {
				t.Fatalf("code = %d stderr=%q", code, errOut)
			}
			var ranDf bool
			for _, c := range fake.Passthroughs {
				if len(c) >= 2 && c[len(c)-2] == "df" && c[len(c)-1] == "-h" {
					ranDf = true
				}
			}
			if !ranDf {
				t.Errorf("passthroughs = %v, want a df -h exec in the omp VM", fake.Passthroughs)
			}
			if c := fake.FindCall("machine", "stop", "--name"); c != nil {
				t.Errorf("svm exec -p must not stop the VM: %v", c)
			}
		})
	}
}
