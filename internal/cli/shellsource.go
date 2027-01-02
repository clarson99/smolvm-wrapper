package cli

import (
	"fmt"
	"strings"

	"svm/internal/config"
)

func (a *App) cmdShellSource(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(a.errOut, "usage: svm shell-source bash|zsh|fish")
		return 2
	}
	switch args[0] {
	case "help":
		fmt.Fprint(a.out, ShellSourceHelp)
		return 0
	case "bash", "zsh":
		a.emitPosixShell()
		return 0
	case "fish":
		a.emitFishShell()
		return 0
	default:
		fmt.Fprintln(a.errOut, "usage: svm shell-source bash|zsh|fish")
		return 2
	}
}

func (a *App) namedProfiles() []string {
	var out []string
	for _, p := range a.cfg.Profiles() {
		if p != config.DefaultProfile {
			out = append(out, p)
		}
	}
	return out
}

var shortAliases = [][2]string{
	{"svmbuild", "svm build"},
	{"svmclean", "svm clean"},
	{"svmimages", "svm images"},
	{"svmvms", "svm vms"},
	{"svmls", "svm ls"},
	{"svmstatus", "svm status"},
	{"svmsh", "svm sh"},
	{"svmstop", "svm stop"},
	{"svmrm", "svm rm"},
	{"svmreset", "svm reset vm"},
	{"svmdisks", "svm disks"},
}

func (a *App) emitPosixShell() {
	var b strings.Builder
	b.WriteString("# svm helpers — source from: svm shell-source\n")
	profiles := a.namedProfiles()
	if len(profiles) > 0 {
		b.WriteString("unalias " + strings.Join(profiles, " ") + " 2>/dev/null || true\n")
	}
	for _, p := range profiles {
		fmt.Fprintf(&b, "%s() { svm %s \"$@\"; }\n", p, p)
	}
	for _, al := range shortAliases {
		fmt.Fprintf(&b, "alias %s='%s'\n", al[0], al[1])
	}
	fmt.Fprint(a.out, b.String())
}

func (a *App) emitFishShell() {
	var b strings.Builder
	b.WriteString("# svm helpers — source from: svm shell-source fish | source\n")
	for _, p := range a.namedProfiles() {
		fmt.Fprintf(&b, "function %s; svm %s $argv; end\n", p, p)
	}
	for _, al := range shortAliases {
		fmt.Fprintf(&b, "alias %s '%s'\n", al[0], al[1])
	}
	fmt.Fprint(a.out, b.String())
}
