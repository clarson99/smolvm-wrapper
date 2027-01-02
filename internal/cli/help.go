package cli

// RootHelp is `svm help`.
const RootHelp = `Usage:
  svm help                print this help message

  svm                     Alias of 'svm sh'
  svm <profile>           launch a VM with the default exe specified in the profile.
  
  svm profile             List the profiles from config files
  svm profile help        print profile help

  svm sh                  Launch bash in the default VM.
  svm sh [-p profile]     Launch bash in the VM of the given profile.
  svm sh help             print shell help message.
  
  svm exec <command...>                Run a command in the default VM.
  svm exec [-p profile] <command...>   Run a command in the VM of the given profile.
  
  svm ls                  list images, vms, and disks
  svm ls help             print list help

  svm rm <name>           remove a VM by name
  svm rm --all            remove all VMs.
  svm rm help             print rm help
  
  svm build               build/rebuild the default image.
  svm build [-p profile]  build/rebuild the named profile's image.
  svm build help          print build help

  svm reset vm                     reset the VM used by this project/dir
  svm reset vm --profile <profile> reset the named profile's VM
  svm reset config                 back up and restore ~/.config/svm/config.yaml
  svm reset scripts                back up and restore ~/.config/svm/provision/*.sh
  svm reset help                   print reset help

  svm config              reads the ~/.config/svm/config.yaml file, prints default config to stdout
  svm config validate     validate config file
  svm config help         print config help
  svm config defaults     Dont read config file, print default configs to stdout
  svm config <profile>    reads config file, prints the config of the given profile to stdout
  
  svm images              List local images
  svm vms                 List local VMs
  svm disks [--all]       Show each VM's on-disk usage and the shared image size
  svm status [name]       Show this directory's VM status (or a named VM)
  svm stop [name|--all]   Stop this directory's VM (or a named VM / all)
  svm clean               Delete non-running managed VMs (running are skipped)
  
  svm auto-complete <shell> prints the auto-complete script for your shell
  svm auto-complete help   prints help message for auto-complete and setup instructions
  
  svm shell-source <shell> prints a script to source in your shell, contains helpers and aliases.
  svm shell-source help   prints shell-source help and setup instructions.

`

// ShellHelp is `svm sh help`.
const ShellHelp = `Launch this directory's VM.

Usage:
  svm sh                       launch SVM_DEFAULT_EXE in the default profile's VM
  svm sh -p <profile>          open a bash shell in the named profile's VM
  svm sh --profile <profile>   same as -p
  svm sh help                  print this message
`

// ConfigHelp is `svm config help`.
const ConfigHelp = `Read and inspect ~/.config/svm/config.yaml.

Usage:
  svm config              print the effective config for the default profile
  svm config defaults     print built-in defaults (no config file, no env)
  svm config validate     validate the config file
  svm config <profile>    print the effective config for a named profile
  svm config help         print this message
`

// BuildHelp is `svm build help`.
const BuildHelp = `Build a VM image.

Usage:
  svm build                       build the default image
  svm build <profile>             build a named profile's image
  svm build -p <profile>          build a named profile's image
  svm build --profile <profile>   same as -p
  svm build help                  print this message

Publishes a .smolmachine sidecar under the image directory (default
~/.local/share/svm/images), named <SVM_IMAGE_NAME_PREFIX>-<profile>.smolmachine.
`

// LsHelp is `svm ls help`.
const LsHelp = `List images, VMs, and disk usage.

Usage:
  svm ls           list local images, managed VMs, and disk usage
  svm ls --all     also include non-managed smolvm machines
  svm ls help      print this message
`

// VmsHelp is `svm vms help`.
const VmsHelp = `List local VMs.

Usage:
  svm vms          list VMs managed by svm
  svm vms --all    list every smolvm machine
  svm vms help     print this message
`

// RmHelp is `svm rm help`.
const RmHelp = `Remove VMs.

Usage:
  svm rm           remove this directory's VM
  svm rm <name>    remove a VM by name
  svm rm --all     remove all managed VMs
  svm rm help      print this message
`

// ResetHelp is `svm reset help`.
const ResetHelp = `Reset this directory's VM, the config file, or the bundled provision scripts.

Usage:
  svm reset vm                      reset this directory's VM (default profile)
  svm reset vm --profile <profile>  reset the named profile's VM
  svm reset config                  back up ~/.config/svm/config.yaml and restore the built-in one
  svm reset scripts                 back up ~/.config/svm/provision/*.sh and restore the built-in ones
  svm reset help                    print this message

The existing file is renamed to <file>.<timestamp>.bak before it is replaced.
`

// ProfileHelp is `svm profile help`.
const ProfileHelp = `List profiles defined in ~/.config/svm/config.yaml.

Usage:
  svm profile          print profile names (default first)
  svm profile help     print this message
`

// AutoCompleteHelp is `svm auto-complete help`.
const AutoCompleteHelp = `Print a completion script for your shell.

Usage:
  svm auto-complete bash|zsh|fish
  svm auto-complete help

Setup:
  bash:   source <(svm auto-complete bash)
  zsh:    source <(svm auto-complete zsh)
  fish:   svm auto-complete fish | source
`

// ShellSourceHelp is `svm shell-source help`.
const ShellSourceHelp = `Print a script to source in your shell. It defines one launcher function per
named profile plus short aliases, so the profile's SVM_DEFAULT_EXE runs inside
this directory's VM.

Usage:
  svm shell-source bash|zsh|fish
  svm shell-source help

Setup:
  bash:   source <(svm shell-source bash)
  zsh:    source <(svm shell-source zsh)
  fish:   svm shell-source fish | source
`

// QuickstartText is printed on first launch and at the top of `svm help`.
func QuickstartText(shell string) string {
	var setup string
	switch shell {
	case "zsh":
		setup = "  source <(svm auto-complete zsh)\n  source <(svm shell-source zsh)"
	case "fish":
		setup = "  svm auto-complete fish | source\n  svm shell-source fish | source"
	default:
		setup = "  source <(svm auto-complete bash)\n  source <(svm shell-source bash)"
	}
	return `Welcome to svm!

svm, is smollerVM, it is a small opinionated wrapper around smolvm 
to make creating agent sandboxes easy and safe.  svm gives you a command
to build a base image and an overlay image for 1 or more agent harneses.
You get to choose which host dirs are mounted on the VMs so you dont have
to give you agent access to your full disk.  By default svm mounts your 
current dir.  svm also refuses to start in your home dir, so you dont accidentally
share your keys and creds with an agent.  

Paths: 
  Config:    ~/.config/svm/config.yaml
  Provision: ~/.config/svm/provision/default.sh
  Images:    ~/.local/share/svm/images
  Install:   ~/.local/bin
  Logs:      ~/.local/logs/svm

Shell setup (` + shell + `): add these two lines to your rc file
` + setup + `

Quickstart:
  svm build        # build the default image — do this first
  svm sh           # open a shell in this directory's VM
  svm exec <cmd>   # run one command in this directory's VM
  svm omp          # start the omp agent
  svm vms          # list VMs
  svm ls           # list images, VMs, and disks
  svm stop --all   # stop all VMs
  svm rm --all.    # delete all VMs
`
}
