// Package cli implements the svm command surface.
package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"svm/internal/config"
	"svm/internal/machine"
	"svm/internal/smolvm"
)

// Version is printed by `svm --version`.
const Version = "svm dev"

// App carries state for one invocation.
type App struct {
	ctx     context.Context
	runner  smolvm.CommandRunner
	mc      *machine.Client
	cfg     *config.SVM
	environ []string
	home    string
	cwd     string
	in      io.Reader
	out     io.Writer
	errOut  io.Writer
	log     *logger
}

// Run is the entry point; returns the process exit code.
func Run(ctx context.Context, args []string, in io.Reader, out, errOut io.Writer, environ []string, getwd func() (string, error)) int {
	runner := &smolvm.CLI{Stdin: in, Stdout: out, Stderr: errOut}
	return run(ctx, args, in, out, errOut, environ, getwd, runner)
}

func run(ctx context.Context, args []string, in io.Reader, out, errOut io.Writer, environ []string, getwd func() (string, error), runner smolvm.CommandRunner) int {
	home := homeDir(environ)
	cwd := currentDir(getwd)

	a := args
	if len(a) == 0 {
		a = []string{"sh"}
	}

	// Commands that never read or create config.
	switch a[0] {
	case "help", "-h", "--help":
		fmt.Fprintf(out, "%s\n%s", QuickstartText(detectShell(environ)), RootHelp)
		return 0
	case "--version", "version":
		fmt.Fprintln(out, Version)
		return 0
	case "config":
		if len(a) > 1 {
			switch a[1] {
			case "defaults":
				return cmdConfigDefaults(out)
			case "help":
				fmt.Fprint(out, ConfigHelp)
				return 0
			}
		}
	}

	cfg, ok := loadConfig(home, environ, runner, out, errOut)
	if !ok {
		return 1
	}

	app := &App{
		ctx:     ctx,
		runner:  runner,
		mc:      machine.New(runner),
		cfg:     cfg,
		environ: environ,
		home:    home,
		cwd:     cwd,
		in:      in,
		out:     out,
		errOut:  errOut,
	}
	app.log = newLogger(errOut, config.LogDirFor(cfg, home))

	switch a[0] {
	case "config":
		return app.cmdConfig(a[1:])
	case "build":
		return app.cmdBuild(a[1:])
	case "images", "image":
		return app.cmdImages()
	case "vms":
		return app.cmdVms(a[1:])
	case "ls", "list":
		return app.cmdLs(a[1:])
	case "disks":
		return app.cmdDisks(a[1:])
	case "status":
		return app.cmdStatus(a[1:])
	case "sh", "shell":
		return app.cmdSh(a[1:])
	case "exec":
		return app.cmdExec(a[1:])
	case "stop":
		return app.cmdStop(a[1:])
	case "rm", "remove", "delete":
		return app.cmdRm(a[1:])
	case "clean":
		return app.cmdClean()
	case "reset":
		return app.cmdReset(a[1:])
	case "profile":
		return app.cmdProfile(a[1:])
	case "auto-complete":
		return app.cmdAutoComplete(a[1:])
	case "shell-source":
		return app.cmdShellSource(a[1:])
	default:
		return app.cmdProfileLaunch(a[0], a[1:])
	}
}

// loadConfig bootstraps on first launch, then loads ~/.config/svm/config.yaml.
func loadConfig(home string, environ []string, runner smolvm.CommandRunner, out, errOut io.Writer) (*config.SVM, bool) {
	cfgPath := config.ConfigPath(home)
	if _, err := os.Stat(cfgPath); err != nil {
		if _, ok := runner.Which("smolvm"); !ok {
			fmt.Fprintln(errOut, "svm: error: smolvm is not installed or not on PATH")
			return nil, false
		}
		if err := config.Bootstrap(home, environ); err != nil {
			fmt.Fprintf(errOut, "svm: error: %v\n", err)
			return nil, false
		}
		// stderr so script-emitting commands stay pipe/source-clean on stdout.
		fmt.Fprint(errOut, QuickstartText(detectShell(environ)))
	}
	cfg, err := config.Load(cfgPath, environ)
	if err != nil {
		fmt.Fprintf(errOut, "svm: error: %v\n", err)
		return nil, false
	}
	return cfg, true
}

func homeDir(environ []string) string {
	for _, kv := range environ {
		if len(kv) > 5 && kv[:5] == "HOME=" {
			return kv[5:]
		}
	}
	h, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	return h
}

func currentDir(getwd func() (string, error)) string {
	if getwd != nil {
		if cwd, err := getwd(); err == nil {
			return cwd
		}
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "."
	}
	return cwd
}

func isTerminal(f any) bool {
	file, ok := f.(*os.File)
	if !ok {
		return false
	}
	fi, err := file.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

func envValue(environ []string, key string) string {
	for _, kv := range environ {
		if len(kv) > len(key) && kv[:len(key)] == key && kv[len(key)] == '=' {
			return kv[len(key)+1:]
		}
	}
	return ""
}

// detectShell names the caller's shell from $SHELL (bash, zsh, or fish).
func detectShell(environ []string) string {
	s := envValue(environ, "SHELL")
	if s == "" {
		s = os.Getenv("SHELL")
	}
	switch filepath.Base(s) {
	case "zsh", "fish":
		return filepath.Base(s)
	default:
		return "bash"
	}
}
