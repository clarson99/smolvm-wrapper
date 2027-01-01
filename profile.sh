# DEPRECATED_FILE: superseded by the Go rewrite (internal/). Kept only as rewrite reference; do not extend or execute.
# Source this from ~/.zshrc or ~/.bash_profile:
#   source ~/projects/smolvm-wrapper/profile.sh
#
# Loads the pi/oc/omp/maki agent launchers and the svm management command.

if [ -n "${ZSH_VERSION:-}" ]; then
  eval '_smolvm_src="${(%):-%x}"'
elif [ -n "${BASH_SOURCE:-}" ]; then
  _smolvm_src="${BASH_SOURCE[0]}"
else
  _smolvm_src="$0"
fi

SMOLVM_HOME="$(cd "$(dirname "$_smolvm_src")" && pwd)"
export SMOLVM_HOME
unset _smolvm_src

# Load defaults/overrides so all variables are available to the scripts.
if [ -f "$SMOLVM_HOME/config/smolvm.conf" ]; then
  set -a
  # shellcheck disable=SC1091
  . "$SMOLVM_HOME/config/smolvm.conf"
  set +a
fi

case ":$PATH:" in
  *":$SMOLVM_HOME/bin:"*) ;;
  *) PATH="$SMOLVM_HOME/bin:$PATH"; export PATH ;;
esac

# Drop any existing aliases with these names (e.g. old nono wrappers); in zsh
# an alias would otherwise be expanded while defining the functions below.
unalias pi oc omp maki svm svmbuild svmclean svmimages svmls svmstatus svmsh svmstop svmrm svmreset 2>/dev/null || true

# Agent launchers: pi, oc (opencode), omp, maki run inside the VM for the current directory.
pi() { "$SMOLVM_HOME/bin/smolvm-agent" pi "$@"; }
oc() { "$SMOLVM_HOME/bin/smolvm-agent" oc "$@"; }
omp() { "$SMOLVM_HOME/bin/smolvm-agent" omp "$@"; }
maki() { "$SMOLVM_HOME/bin/smolvm-agent" maki "$@"; }

# VM and image management.
svm() { "$SMOLVM_HOME/bin/svm" "$@"; }

# Short aliases.
alias svmbuild='svm build'
alias svmclean='svm clean'
alias svmimages='svm images'
alias svmls='svm ls'
alias svmstatus='svm status'
alias svmsh='svm shell'
alias svmstop='svm stop'
alias svmrm='svm rm'
alias svmreset='svm reset'
alias svmdisks='svm disks'


