# Go lang rewrite plan

I want to rewrite this application into a single go executable that has a single config file.


Here is partial output of the `svm help` command:

```

svm                     Build a VM, start a VM, Login with bash (alias of 'svm sh bash')
svm sh                  Login to VM with bash (alias of 'svm sh bash')
svm sh bash             Login to a VM with bash
svm sh help             print shell help message.
svm quickstart          prints the welcome message and quickstart commands

svm exec <command...>   Run a command in this directory's VM

svm help                print this help message

svm ls                  list of managed VMs on this host
svm ls help             print list help
svm rm <name>           remove a VM by name
svm rm --all            remove all VMs.
svm rm help             print rm help

svm build               build/rebuild the base VM
svm build help          print build help
svm reset               reset the VM used by this project/dir
svm reset help          print reset help

svm config              reads the ~/.config/svm/config.yml file, prints default config to stdout
svm config valildate    validate config file
svm config help         print config help
svm config defaults     Dont read config file, print default configs to stdout
svm config <profile>    reads config file, prints the config of the given profile to stdout

svm images              List published VM images
svm disks [--all]       Show each VM's on-disk usage and the shared image size
svm status              Show this directory's VM status
svm stop [name|--all]   Stop this directory's VM (or a named VM / all)
svm clean               Delete non-running managed VMs (running are skipped)

svm profile             Prints list of profiles from config files
svm profile help        print profile help
svm <profile>           launch a VM with the named profile

svm auto-complete <shell> prints the auto-complete script for your shell
svm auto-complete help   prints help message for auto-complete and setup instructions

svm shell-source <shell> prints a script to source in your shell, contains helpers and aliases.
svm shell-source help   prints shell-source help and setup instructions.


```

Sample ~/.config/svm/config.yaml file, These are overidable via ENV vars.

```
svm:
    # Name of the default profile when none is given
    # this is hard coded in the app and only listed here for reference. i.e. "$SMOLVM_IMAGE_NAME_PREFIX-default-<project>-<random>"
    SMOLVM_PROFILE_NAME: "default"

    # Name of the exe to run on 'svm' or 'svm sh'
    SMOLVM_DEFAULT_EXE: "bash"

    # Where the provision script lives for this profile. 
    # all scripts concatenated together, in the order listed below.
    SMOLVM_PROVISION_SCRIPTS: ["~/.config/svm/provision/default.sh"]

    # Name prefix of svm managed VMs. i.e. "svm-$SMOLVM_PROFILE_NAME-<project>-<random>"
    SMOLVM_IMAGE_NAME_PREFIX: "svm"

    # Automount the current working directory or not
    SMOLVM_MOUNT_CWD: "true"

    # Where the logs are written
    SMOLVM_LOG_DIR: "$HOME/.local/logs/svm"

    # Prefix for the persistent machines created per working directory.
    SMOLVM_MACHINE_PREFIX: "svm"

    # Resources given to each machine.
    SMOLVM_CPUS: "4"
    SMOLVM_MEMORY: "8192"

    # Network flags passed to `smolvm machine create`.
    # Examples: "--net", "--net --block-private", "--net --allow-host api.anthropic.com --allow-host api.openai.com"
    SMOLVM_NET_FLAGS: "--net"

    # SSH agent forwarding: auto (when SSH_AUTH_SOCK is set), on, or off.
    SMOLVM_SSH_AGENT: "auto"

    # Extra flags appended to `smolvm machine create` (space separated).
    SMOLVM_EXTRA_FLAGS: ""

    # User and HOME inside the guest image (created by build/provision.sh).
    SMOLVM_GUEST_USER: "$USER"
    SMOLVM_GUEST_HOME: "/home/$USER"

    # Base image used by `svm build`.
    SMOLVM_BASE_IMAGE: "debian:12"

    MOUNTS: [
        - [~/.agents, .agents, rw]
        - [~/.claude, .claude, rw]
        - [~/.config/git, .config/git, rw]
        - [~/.config/gh, .config/gh, rw]
    ]

    # if these are set on the host, the forward to the VM
    FORWARD_ENV_VARS: [
        - ANTHROPIC_API_KEY
        - ANTHROPIC_AUTH_TOKEN
        - ANTHROPIC_BASE_URL
        - OPENAI_API_KEY
        - OPENAI_BASE_URL
        - GEMINI_API_KEY
        - GOOGLE_API_KEY
        - OPENROUTER_API_KEY
        - DEEPSEEK_API_KEY
        - MISTRAL_API_KEY
        - TAVILY_API_KEY
        - FIRECRAWL_API_KEY
        - BRAVE_SEARCH_API_KEY
        - SOFYA_API_KEY
        - TYPESAFE_API_KEY
        - GH_TOKEN
        - GITHUB_TOKEN
        - LINEAR_API_KEY
        - NOTION_API_TOKEN
    ]

    # named profiles can override default values above
    PROFILES: [
        - omp: {
            SMOLVM_PROFILE_NAME: omp,
            SMOLVM_DEFAULT_EXE: omp,
            MOUNTS: [
                - [~/.omp, .omp, rw]
            ],
            FORWARD_ENV_VARS: [
                MY_ENV_VAR
            ]
        }
        - pi: {
            SMOLVM_PROFILE_NAME: pi,
            SMOLVM_DEFAULT_EXE: pi,
            MOUNTS: [
                - [~/.pi, .pi, rw]
            ],
            FORWARD_ENV_VARS: [
                MY_ENV_VAR
            ]
        }
    ]

```



## High level process.

- begin by adding a "DEPRECATED_FILE" comment to the existing scripts and configs. 
    - We will use this later to identify old code to remove, for now we keep every as reference.
- Enter PLAN mode and review the requirements, interactively discuss options with the user.
    - after all questions are settled, write the plan to TODO.md with checkboxes for each step. 
- Enter BUILD mode and begin implememntation


## Fetatures and Ideas

- Create a Taskfile.yaml in the root with tasks for: env-check, build, clean, test, run
- the env-check task looks at the host system and checks for required deps like go and smolvm
    - if env-check passes, then the software should build on this host.
- every command listed in the sample commands needs multiple unit tests to check: happy path, upper and lower bounds
- every env listed above needs multiple unit tests to ensure defaults are read from the config file and overridable via ENV vars.
- on first launch:
    - the app check for smolvm and exits if its not found (it must be present)
    - creates the config, images, and log dirs
    - create a ~/.config/svm/config.yaml and ~/.config/svm/provision/default.sh files
    - prints the quickstart message showing where the configs are and a couple of quickstart commands.
