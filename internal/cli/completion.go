package cli

import (
	"fmt"
	"strings"
)

var completionCommands = []string{
	"build", "images", "disks", "ls", "status", "sh", "exec",
	"stop", "rm", "clean", "reset", "config", "profile", "quickstart",
	"help", "auto-complete", "shell-source",
}

func (a *App) cmdAutoComplete(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(a.errOut, "usage: svm auto-complete bash|zsh|fish")
		return 2
	}
	switch args[0] {
	case "help":
		fmt.Fprint(a.out, AutoCompleteHelp)
		return 0
	case "bash":
		a.emitBashComplete()
		return 0
	case "zsh":
		a.emitZshComplete()
		return 0
	case "fish":
		a.emitFishComplete()
		return 0
	default:
		fmt.Fprintln(a.errOut, "usage: svm auto-complete bash|zsh|fish")
		return 2
	}
}

func (a *App) completeFirstWords() string {
	words := append([]string{}, completionCommands...)
	words = append(words, a.cfg.Profiles()[1:]...) // skip default (not a top-level launcher)
	return strings.Join(words, " ")
}

func (a *App) emitBashComplete() {
	fmt.Fprintf(a.out, `_svm() {
  local cur
  cur="${COMP_WORDS[COMP_CWORD]}"
  COMPREPLY=( $(compgen -W "%s" -- "$cur") )
  return 0
}
complete -F _svm svm
`, a.completeFirstWords())
}

func (a *App) emitZshComplete() {
	fmt.Fprintf(a.out, `#compdef svm
_svm() {
  local -a words
  words=(%s)
  _describe 'svm' words
}
_svm "$@"
`, a.completeFirstWords())
}

func (a *App) emitFishComplete() {
	fmt.Fprintf(a.out, "complete -c svm -f -a '%s'\n", a.completeFirstWords())
}
