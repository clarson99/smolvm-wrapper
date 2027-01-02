package cli

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"svm/internal/buildimg"
	"svm/internal/config"
	"svm/internal/embedded"
	"svm/internal/machine"
	"svm/internal/smolvm"

	"gopkg.in/yaml.v3"
)

// --- config commands ------------------------------------------------------

func cmdConfigDefaults(out io.Writer) int {
	fmt.Fprint(out, string(embedded.ConfigYAML()))
	return 0
}

func (a *App) cmdConfig(args []string) int {
	if len(args) == 0 {
		return a.printConfig(config.DefaultProfile)
	}
	switch args[0] {
	case "default":
		return a.printConfig(config.DefaultProfile)
	case "validate":
		// Config was already loaded and validated in Run.
		fmt.Fprintln(a.out, "config is valid")
		return 0
	default:
		return a.printConfig(args[0])
	}
}

type printableConfig struct {
	ProfileName      string         `yaml:"SVM_PROFILE_NAME"`
	DefaultExe       string         `yaml:"SVM_DEFAULT_EXE"`
	ProvisionScripts []string       `yaml:"SVM_PROVISION_SCRIPTS"`
	ImageNamePrefix  string         `yaml:"SVM_IMAGE_NAME_PREFIX"`
	MountCwd         bool           `yaml:"SVM_MOUNT_CWD"`
	LogDir           string         `yaml:"SVM_LOG_DIR"`
	ImageDir         string         `yaml:"SVM_IMAGE_DIR"`
	MachinePrefix    string         `yaml:"SVM_MACHINE_PREFIX"`
	CPUs             string         `yaml:"SVM_CPUS"`
	Memory           string         `yaml:"SVM_MEMORY"`
	NetFlags         string         `yaml:"SVM_NET_FLAGS"`
	SSHAgent         string         `yaml:"SVM_SSH_AGENT"`
	ExtraFlags       string         `yaml:"SVM_EXTRA_FLAGS"`
	GuestUser        string         `yaml:"SVM_GUEST_USER"`
	GuestHome        string         `yaml:"SVM_GUEST_HOME"`
	BaseImage        string         `yaml:"SVM_BASE_IMAGE"`
	Mounts           []config.Mount `yaml:"MOUNTS"`
	ForwardEnvVars   []string       `yaml:"FORWARD_ENV_VARS"`
}

func (a *App) printConfig(profile string) int {
	eff, err := a.effective(profile)
	if err != nil {
		fmt.Fprintf(a.errOut, "svm: error: unknown profile: %s\n", profile)
		return 1
	}
	p := printableConfig{
		ProfileName:      profile,
		DefaultExe:       eff.DefaultExe,
		ProvisionScripts: eff.ProvisionScripts,
		ImageNamePrefix:  eff.ImageNamePrefix,
		MountCwd:         eff.MountCwd,
		LogDir:           eff.LogDir,
		ImageDir:         eff.ImageDir,
		MachinePrefix:    eff.MachinePrefix,
		CPUs:             eff.CPUs,
		Memory:           eff.Memory,
		NetFlags:         eff.NetFlags,
		SSHAgent:         eff.SSHAgent,
		ExtraFlags:       eff.ExtraFlags,
		GuestUser:        eff.GuestUser,
		GuestHome:        eff.GuestHome,
		BaseImage:        eff.BaseImage,
		Mounts:           eff.Mounts,
		ForwardEnvVars:   eff.ForwardEnvVars,
	}
	b, err := yaml.Marshal(struct {
		SVM printableConfig `yaml:"svm"`
	}{p})
	if err != nil {
		fmt.Fprintf(a.errOut, "svm: error: %v\n", err)
		return 1
	}
	fmt.Fprint(a.out, string(b))
	return 0
}

// --- VM lifecycle ----------------------------------------------------------

func (a *App) cmdSh(args []string) int {
	if len(args) == 0 {
		return a.launchDefaultExe()
	}
	if args[0] == "help" {
		fmt.Fprint(a.out, ShellHelp)
		return 0
	}

	profile := ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-p", "--profile":
			if i+1 >= len(args) {
				fmt.Fprintln(a.errOut, "usage: svm sh [-p|--profile <profile>]")
				return 2
			}
			profile = args[i+1]
			i++
		default:
			fmt.Fprintln(a.errOut, "usage: svm sh [-p|--profile <profile>]")
			return 2
		}
	}

	if profile == "" {
		return a.launchDefaultExe()
	}
	return a.launchShell(profile)
}

func (a *App) cmdExec(args []string) int {
	profile := config.DefaultProfile
	for len(args) >= 2 && (args[0] == "-p" || args[0] == "--profile") {
		profile = args[1]
		args = args[2:]
	}
	if len(args) == 1 && (args[0] == "-p" || args[0] == "--profile") {
		fmt.Fprintln(a.errOut, "usage: svm exec [-p|--profile <profile>] <command...>")
		return 2
	}
	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	}
	if len(args) == 0 {
		fmt.Fprintln(a.errOut, "usage: svm exec [-p|--profile <profile>] <command...>")
		return 2
	}
	eff, err := a.effective(profile)
	if err != nil {
		return a.err(err)
	}
	return a.launch(eff, args, false)
}

func (a *App) cmdStop(args []string) int {
	if len(args) > 0 && args[0] == "--all" {
		ms, err := a.mc.Managed(a.ctx)
		if err != nil {
			return a.err(err)
		}
		if len(ms) == 0 {
			fmt.Fprintln(a.out, "No managed VMs to stop.")
			return 0
		}
		for _, m := range ms {
			if m.State == "running" {
				if err := a.mc.Stop(a.ctx, m.Name); err != nil {
					return a.err(err)
				}
			} else {
				fmt.Fprintf(a.out, "VM %s is not running (%s).\n", m.Name, m.State)
			}
		}
		return 0
	}

	target := ""
	if len(args) > 0 {
		target = args[0]
	} else {
		eff, err := a.effective(config.DefaultProfile)
		if err != nil {
			return a.err(err)
		}
		target = machine.MachineName(eff.MachinePrefix, eff.Profile, a.cwd)
	}
	return a.stopOne(target)
}

func (a *App) stopOne(name string) int {
	state, exists := a.mc.State(a.ctx, name)
	if !exists {
		fmt.Fprintf(a.out, "No VM named %s.\n", name)
		return 0
	}
	if state == "running" {
		if err := a.mc.Stop(a.ctx, name); err != nil {
			return a.err(err)
		}
	} else {
		fmt.Fprintf(a.out, "VM %s is not running (%s).\n", name, state)
	}
	return 0
}

func (a *App) cmdRm(args []string) int {
	if len(args) > 0 && args[0] == "help" {
		fmt.Fprint(a.out, RmHelp)
		return 0
	}
	if len(args) > 0 && args[0] == "--all" {
		ms, err := a.mc.Managed(a.ctx)
		if err != nil {
			return a.err(err)
		}
		if len(ms) == 0 {
			fmt.Fprintln(a.out, "No managed VMs to delete.")
			return 0
		}
		for _, m := range ms {
			_ = a.mc.Stop(a.ctx, m.Name)
			if err := a.mc.Delete(a.ctx, m.Name); err != nil {
				return a.err(err)
			}
		}
		return 0
	}

	target := ""
	if len(args) > 0 {
		target = args[0]
	} else {
		eff, err := a.effective(config.DefaultProfile)
		if err != nil {
			return a.err(err)
		}
		target = machine.MachineName(eff.MachinePrefix, eff.Profile, a.cwd)
	}
	return a.rmOne(target)
}

func (a *App) rmOne(name string) int {
	if _, exists := a.mc.State(a.ctx, name); !exists {
		fmt.Fprintf(a.out, "No VM named %s.\n", name)
		return 0
	}
	_ = a.mc.Stop(a.ctx, name)
	if err := a.mc.Delete(a.ctx, name); err != nil {
		return a.err(err)
	}
	return 0
}

func (a *App) cmdClean() int {
	ms, err := a.mc.Managed(a.ctx)
	if err != nil {
		return a.err(err)
	}
	if len(ms) == 0 {
		fmt.Fprintln(a.out, "No managed VMs to clean.")
		return 0
	}
	for _, m := range ms {
		if m.State == "running" {
			fmt.Fprintf(a.out, "VM %s is running; skipping (use 'svm stop %s' first).\n", m.Name, m.Name)
			continue
		}
		if err := a.mc.Delete(a.ctx, m.Name); err != nil {
			return a.err(err)
		}
		fmt.Fprintf(a.out, "Deleted VM %s.\n", m.Name)
	}
	return 0
}

func (a *App) cmdReset(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(a.errOut, "usage: svm reset vm|config|scripts")
		return 2
	}
	switch args[0] {
	case "help":
		fmt.Fprint(a.out, ResetHelp)
		return 0
	case "vm":
		return a.cmdResetVM(args[1:])
	case "config":
		return a.cmdResetConfig()
	case "scripts":
		return a.cmdResetScripts()
	default:
		fmt.Fprintln(a.errOut, "usage: svm reset vm|config|scripts")
		return 2
	}
}

func (a *App) cmdResetVM(args []string) int {
	profile := config.DefaultProfile
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-p", "--profile":
			if i+1 >= len(args) {
				fmt.Fprintln(a.errOut, "usage: svm reset vm [--profile <profile>]")
				return 2
			}
			profile = args[i+1]
			i++
		default:
			fmt.Fprintln(a.errOut, "usage: svm reset vm [--profile <profile>]")
			return 2
		}
	}

	eff, err := a.effective(profile)
	if err != nil {
		return a.err(err)
	}
	name := machine.MachineName(eff.MachinePrefix, eff.Profile, a.cwd)
	if _, exists := a.mc.State(a.ctx, name); !exists {
		fmt.Fprintf(a.out, "No VM for %s (%s).\n", a.cwd, name)
		return 0
	}
	_ = a.mc.Stop(a.ctx, name)
	if err := a.mc.Delete(a.ctx, name); err != nil {
		return a.err(err)
	}
	fmt.Fprintf(a.out, "VM %s removed; it will be recreated from the current image on next launch.\n", name)
	return 0
}

func (a *App) cmdResetConfig() int {
	path := config.ConfigPath(a.home)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return a.err(err)
	}
	if err := backupAndWrite(path, embedded.ConfigYAML(), 0o644, time.Now().Format("20060102-150405")); err != nil {
		return a.err(err)
	}
	fmt.Fprintf(a.out, "config reset: %s\n", path)
	return 0
}

func (a *App) cmdResetScripts() int {
	dir := config.ProvisionDir(a.home)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return a.err(err)
	}
	when := time.Now().Format("20060102-150405")
	for _, f := range embedded.ProvisionScripts() {
		if err := backupAndWrite(filepath.Join(dir, f.Name), f.Data, 0o644, when); err != nil {
			return a.err(err)
		}
	}
	fmt.Fprintf(a.out, "provision scripts reset: %s\n", dir)
	return 0
}

// backupAndWrite renames an existing file to <path>.<when>.bak, then writes
// data at path. A missing file is a plain write with no backup.
func backupAndWrite(path string, data []byte, mode os.FileMode, when string) error {
	if _, err := os.Stat(path); err == nil {
		backup := fmt.Sprintf("%s.%s.bak", path, when)
		if err := os.Rename(path, backup); err != nil {
			return err
		}
	}
	return os.WriteFile(path, data, mode)
}

// --- listing ----------------------------------------------------------------

func (a *App) cmdVms(args []string) int {
	if len(args) > 0 && args[0] == "help" {
		fmt.Fprint(a.out, VmsHelp)
		return 0
	}
	if err := a.listVMs(hasFlag(args, "--all")); err != nil {
		return a.err(err)
	}
	return 0
}

// listVMs prints the VM table (svm-managed, or every machine when showAll).
func (a *App) listVMs(showAll bool) error {
	var (
		ms  []machine.Machine
		err error
	)
	if showAll {
		ms, err = a.mc.List(a.ctx)
	} else {
		ms, err = a.mc.Managed(a.ctx)
	}
	if err != nil {
		return err
	}
	if len(ms) == 0 {
		if showAll {
			fmt.Fprintln(a.out, "No smolvm VMs.")
		} else {
			fmt.Fprintln(a.out, "No smolvm VMs managed by svm. Run a profile, or svm sh, to create one.")
		}
		return nil
	}
	t := newTable(a.out)
	t.header("NAME", "PROFILE", "STATE", "CWD", "IMAGE")
	for _, m := range ms {
		t.row(m.Name,
			orDash(m.Labels[machine.LabelProfile]),
			m.State,
			orDash(m.Labels[machine.LabelCWD]),
			orDash(m.Labels[machine.LabelImage]))
	}
	t.flush()
	return nil
}

func (a *App) cmdLs(args []string) int {
	if len(args) > 0 && args[0] == "help" {
		fmt.Fprint(a.out, LsHelp)
		return 0
	}
	showAll := hasFlag(args, "--all")

	fmt.Fprintln(a.out, "Images:")
	a.printImages()
	fmt.Fprintln(a.out, "\nVMs:")
	if err := a.listVMs(showAll); err != nil {
		return a.err(err)
	}
	fmt.Fprintln(a.out, "\nDisks:")
	if err := a.printDisks(showAll, false); err != nil {
		return a.err(err)
	}
	return 0
}

func (a *App) cmdStatus(args []string) int {
	name := ""
	if len(args) > 0 {
		name = args[0]
	} else {
		eff, err := a.effective(config.DefaultProfile)
		if err != nil {
			return a.err(err)
		}
		name = machine.MachineName(eff.MachinePrefix, eff.Profile, a.cwd)
	}
	if _, exists := a.mc.State(a.ctx, name); !exists {
		cwd := a.cwd
		if len(args) > 0 {
			cwd = name
		}
		fmt.Fprintf(a.out, "No VM for %s (%s).\n", cwd, name)
		fmt.Fprintln(a.out, "It will be created on the first launch of a profile (or 'svm sh').")
		return 0
	}
	out, err := a.mc.StatusCmd(a.ctx, name)
	if err != nil {
		return a.err(err)
	}
	fmt.Fprint(a.out, string(out))
	if len(out) > 0 && out[len(out)-1] != '\n' {
		fmt.Fprintln(a.out)
	}
	return 0
}

func (a *App) cmdImages() int {
	a.printImages()
	return 0
}

// printImages prints the published images in the image directory.
func (a *App) printImages() {
	dir := a.imageDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		fmt.Fprintf(a.out, "No images yet (%s does not exist). Run 'svm build'.\n", dir)
		return
	}
	t := newTable(a.out)
	t.header("NAME", "SIZE", "BUILT", "PATH")
	found := false
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".smolmachine") {
			continue
		}
		name := strings.TrimSuffix(e.Name(), ".smolmachine")
		p := filepath.Join(dir, e.Name())
		size, built := "-", "-"
		if info, err := e.Info(); err == nil {
			size = humanSizeKiB(info.Size() / 1024)
			built = info.ModTime().Format("2006-01-02 15:04")
		}
		t.row(name, size, built, p)
		found = true
	}
	if !found {
		fmt.Fprintf(a.out, "No images in %s. Run 'svm build'.\n", dir)
		return
	}
	t.flush()
}

func (a *App) cmdDisks(args []string) int {
	if err := a.printDisks(hasFlag(args, "--all"), true); err != nil {
		return a.err(err)
	}
	return 0
}

// printDisks prints per-VM disk usage, optionally the shared images, and the
// total. includeImages=false is used by `svm ls`, which lists images on its own.
func (a *App) printDisks(showAll, includeImages bool) error {
	var (
		ms  []machine.Machine
		err error
	)
	if showAll {
		ms, err = a.mc.List(a.ctx)
	} else {
		ms, err = a.mc.Managed(a.ctx)
	}
	if err != nil {
		return err
	}
	if len(ms) == 0 {
		fmt.Fprintln(a.out, "No smolvm VMs to report.")
		return nil
	}
	t := newTable(a.out)
	t.header("NAME", "SIZE", "STATE", "CWD")
	var total int64
	count := 0
	for _, m := range ms {
		size := "-"
		if dir, err := a.mc.DataDir(a.ctx, m.Name); err == nil && dir != "" {
			kib := dirSizeKiB(dir)
			size = humanSizeKiB(kib)
			total += kib
			count++
		}
		t.row(m.Name, size, m.State, orDash(m.Labels[machine.LabelCWD]))
	}
	t.flush()

	if includeImages {
		fmt.Fprintln(a.out, "\nshared image(s):")
		imgDir := a.imageDir()
		entries, _ := os.ReadDir(imgDir)
		found := false
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".smolmachine") {
				continue
			}
			size := "-"
			if info, err := e.Info(); err == nil {
				size = humanSizeKiB(info.Size() / 1024)
			}
			fmt.Fprintf(a.out, "  %-16s %8s  %s\n",
				strings.TrimSuffix(e.Name(), ".smolmachine"), size, filepath.Join(imgDir, e.Name()))
			found = true
		}
		if !found {
			fmt.Fprintf(a.out, "  (none in %s; run 'svm build')\n", imgDir)
		}
	}

	suffix := "s"
	if count == 1 {
		suffix = ""
	}
	fmt.Fprintf(a.out, "\ntotal VM disk: %s across %d VM%s\n", humanSizeKiB(total), count, suffix)
	return nil
}

// --- build / profiles / completion -----------------------------------------

func (a *App) cmdBuild(args []string) int {
	if len(args) > 0 && args[0] == "help" {
		fmt.Fprint(a.out, BuildHelp)
		return 0
	}
	profile := ""
	for len(args) >= 2 && (args[0] == "-p" || args[0] == "--profile") {
		profile = args[1]
		args = args[2:]
	}
	if len(args) == 1 && (args[0] == "-p" || args[0] == "--profile") {
		fmt.Fprintln(a.errOut, "usage: svm build [-p|--profile <profile>]")
		return 2
	}
	if profile == "" && len(args) > 0 {
		profile = args[0]
	}
	keep := envValue(a.environ, "SVM_BUILD_KEEP") == "1"
	if err := buildimg.Build(a.ctx, a.runner, a.cfg, profile, a.home, a.environ, keep, a.log.Logf); err != nil {
		return a.err(err)
	}
	return 0
}

func (a *App) cmdProfile(args []string) int {
	if len(args) > 0 && args[0] == "help" {
		fmt.Fprint(a.out, ProfileHelp)
		return 0
	}
	for _, p := range a.cfg.Profiles() {
		fmt.Fprintln(a.out, p)
	}
	return 0
}

func (a *App) cmdProfileLaunch(profile string, args []string) int {
	if !a.cfg.HasProfile(profile) {
		fmt.Fprintf(a.errOut, "svm: error: unknown profile: %s\n", profile)
		fmt.Fprintln(a.errOut, "available profiles:")
		for _, p := range a.cfg.Profiles() {
			fmt.Fprintf(a.errOut, "  %s\n", p)
		}
		return 1
	}
	eff, err := a.effective(profile)
	if err != nil {
		return a.err(err)
	}
	cmd := append([]string{eff.DefaultExe}, args...)
	return a.launch(eff, cmd, true)
}

// --- shared exec plumbing ---------------------------------------------------

// launchDefaultExe runs the default profile's SVM_DEFAULT_EXE in its VM.
func (a *App) launchDefaultExe() int {
	return a.launchProfileExe(config.DefaultProfile)
}

// launchProfileExe runs the named profile's SVM_DEFAULT_EXE in its VM
// (bash keeps login-shell semantics; anything else runs as-is).
func (a *App) launchProfileExe(profile string) int {
	eff, err := a.effective(profile)
	if err != nil {
		return a.err(err)
	}
	cmd := []string{eff.DefaultExe}
	if eff.DefaultExe == "bash" {
		cmd = []string{"bash", "-l"}
	}
	return a.launch(eff, cmd, false)
}

// launchShell runs a bash login shell in the named profile's VM.
func (a *App) launchShell(profile string) int {
	eff, err := a.effective(profile)
	if err != nil {
		return a.err(err)
	}
	return a.launch(eff, []string{"bash", "-l"}, false)
}

func (a *App) launch(eff *config.Effective, cmd []string, stopOnExit bool) int {
	name, err := a.ensure(eff)
	if err != nil {
		return a.err(err)
	}
	gitName, gitEmail := a.gitIdentity()
	envArgs := machine.GitEnvArgs(a.environ, gitName, gitEmail)
	secretArgs := machine.SecretEnvArgs(eff.ForwardEnvVars, a.environ)
	tty := isTerminal(a.in) && isTerminal(a.out)
	execErr := a.mc.Exec(a.ctx, name, a.cwd, eff.GuestUser, tty, envArgs, secretArgs, cmd...)
	if stopOnExit {
		_ = a.mc.StopForce(a.ctx, name)
	}
	return smolvm.ExitCode(execErr)
}

func (a *App) ensure(eff *config.Effective) (string, error) {
	allow := envValue(a.environ, config.EnvAllowHomeMount) == "1"
	return a.mc.Ensure(a.ctx, eff, a.cwd, a.home, eff.ImageDir, allow, a.environ, a.log.Logf)
}

func (a *App) effective(profile string) (*config.Effective, error) {
	return a.cfg.Effective(profile, a.home)
}

// imageDir resolves the configured image directory for the default profile,
// falling back to the bootstrap default if resolution fails.
func (a *App) imageDir() string {
	if eff, err := a.effective(config.DefaultProfile); err == nil {
		return eff.ImageDir
	}
	return config.ImageDir(a.home, a.environ)
}

func (a *App) gitIdentity() (string, string) {
	name := envValue(a.environ, "GIT_AUTHOR_NAME")
	email := envValue(a.environ, "GIT_AUTHOR_EMAIL")
	if name == "" {
		name = a.gitConfig("user.name")
	}
	if email == "" {
		email = a.gitConfig("user.email")
	}
	return name, email
}

func (a *App) gitConfig(key string) string {
	e := exec.CommandContext(a.ctx, "git", "config", "--global", key)
	b, err := e.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func (a *App) err(err error) int {
	fmt.Fprintf(a.errOut, "svm: error: %v\n", err)
	return 1
}

// --- helpers ----------------------------------------------------------------

func hasFlag(args []string, flag string) bool {
	for _, a := range args {
		if a == flag {
			return true
		}
	}
	return false
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

type table struct {
	out  io.Writer
	rows [][]string
}

func newTable(out io.Writer) *table { return &table{out: out} }

func (t *table) header(cols ...string) { t.rows = append(t.rows, cols) }

func (t *table) row(cols ...string) { t.rows = append(t.rows, cols) }

func (t *table) flush() {
	ncol := 0
	for _, r := range t.rows {
		if len(r) > ncol {
			ncol = len(r)
		}
	}
	widths := make([]int, ncol)
	for _, r := range t.rows {
		for i, c := range r {
			if len(c) > widths[i] {
				widths[i] = len(c)
			}
		}
	}
	for _, r := range t.rows {
		var line strings.Builder
		for i := range ncol {
			c := ""
			if i < len(r) {
				c = r[i]
			}
			if i > 0 {
				line.WriteString("  ")
			}
			line.WriteString(c)
			if i < ncol-1 {
				line.WriteString(strings.Repeat(" ", widths[i]-len(c)))
			}
		}
		fmt.Fprintln(t.out, strings.TrimRight(line.String(), " "))
	}
}
