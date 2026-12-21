package shell

import (
	"path/filepath"
	"strings"
)

// A read-only command is one whose whole effect is to print something: it
// writes no file, starts no program that is not itself on the list, changes no
// setting, and names nothing outside the workspace. `ls`, `grep -rn TODO .`,
// `git log | head -20`, `for f in *.csv; do wc -l "$f"; done`.
//
// The permission layer runs these without asking, for the same reason it has
// always run read_file and list_files without asking: a prompt that is
// approved every time carries no information, and reading a workspace is what
// the person started the session for.
//
// The command is parsed by script.go and walked by scripteval.go, which know
// what every argument will be; this file is the closed list of programs and
// what may be asked of each. Everything about it leans toward "not
// read-only", because that answer only costs a prompt:
//
//   - A program is on the list by name, and only when written as a bare name
//     or as the system's own copy. `./ls` is a file in the workspace.
//   - A flag that makes a listed program write or run something (`find
//     -delete`, `sort -o`, `rg --pre`, `git -c`) takes it off the list, in
//     every spelling the program accepts: alone, attached to its value,
//     bundled with other short flags, or as an abbreviated long flag.
//   - `find -exec` and `xargs` are as readable as what they run.
//   - An argument that names a path outside the workspace takes the command
//     off the list, and so does one nobody can work out: an environment
//     variable, or the output of another command used as a file name.
//   - A script may set variables of its own. One that is already in the
//     environment, or that the shell gives a meaning, may not be touched:
//     setting PATH decides what the next command runs.
//   - A redirection to anything but /dev/null takes it off the list.
//   - Programs that print the environment (`env`, `printenv`, `set`) are not
//     on it. The environment is where credentials live.
//   - A command the analysis treats as using the network is never read-only,
//     which leaves out `kubectl get`, `git ls-remote` and `curl`. Reading a
//     remote system with the user's credentials is a different question from
//     reading the workspace.
//
// Two limits are worth stating. A symlink inside the workspace that points
// outside it is followed, as it is by any command. And the list describes
// Unix tools; on Windows nothing is classified as read-only.

// reach describes a session that may read outside its workspace. A nil reach
// is the ordinary case, where any argument that leaves the workspace takes a
// command off the list.
type reach struct {
	// used records that some argument did leave the workspace, which is what
	// separates "reads the workspace" from "reads somewhere else".
	used bool
}

// namesOnly lists the programs that report on files without printing what is
// in them. Pointed at a home directory they show names and sizes; a program
// that prints contents would show what the credential stores in it hold.
var namesOnly = map[string]bool{
	"ls": true, "stat": true, "du": true, "df": true,
	"realpath": true, "readlink": true, "eza": true, "exa": true, "file": true, "tree": true,
	"find": true, "fd": true, "test": true, "[": true, "[[": true,
}

// printsContents lists the programs that print what is in the files they are
// given. With namesOnly it is the whole set reach applies to. Everything else
// on the read-only list stays inside the workspace: `git -C elsewhere status`
// reads that repository's configuration, which can name a program to run.
var printsContents = map[string]bool{
	"cat": true, "head": true, "tail": true, "wc": true, "nl": true, "tac": true, "rev": true,
	"cut": true, "tr": true, "column": true, "fold": true, "paste": true, "join": true, "comm": true,
	"diff": true, "cmp": true, "strings": true, "hexdump": true, "od": true, "xxd": true,
	"md5": true, "md5sum": true, "shasum": true, "sha1sum": true, "sha256sum": true, "sha512sum": true, "cksum": true,
	"grep": true, "egrep": true, "fgrep": true, "ag": true, "rg": true, "bat": true,
	"sort": true, "uniq": true, "sed": true, "awk": true, "jq": true,
}

// outsidePath reports one piece of an argument that names a path outside the
// directory the command starts in.
func outsidePath(piece string) bool {
	if strings.HasPrefix(piece, "/") || strings.HasPrefix(piece, "~") {
		return true
	}
	for _, component := range strings.Split(piece, "/") {
		if component == ".." {
			return true
		}
	}
	return false
}

// machineFacts are programs that report on this machine. Their arguments are
// names and settings rather than files, and they do not care which folder they
// are started in.
var machineFacts = map[string]bool{
	"whoami": true, "id": true, "groups": true, "uname": true, "uptime": true, "arch": true, "nproc": true,
	"sw_vers": true, "locale": true, "tty": true, "getconf": true, "free": true, "vm_stat": true, "lscpu": true, "lsblk": true,
	"pgrep": true, "hostname": true, "date": true, "which": true, "whereis": true, "type": true, "ps": true, "top": true,
	"lsof": true, "sysctl": true, "system_profiler": true, "diskutil": true, "ipconfig": true, "scutil": true, "pmset": true,
	"networksetup": true, "ifconfig": true, "netstat": true, "ss": true, "who": true, "w": true, "last": true, "cal": true,
	"systemctl": true, "launchctl": true, "crontab": true,
}

// scriptArguments marks the arguments that are a pattern or a program in the
// tool's own language rather than a path: grep's pattern, sed's script, awk's
// program, jq's filter. `/start/,/end/p` is not a path.
func scriptArguments(name string, args []string) map[int]bool {
	scripts := map[int]bool{}
	var valueFlags map[string]bool
	switch name {
	case "grep", "egrep", "fgrep", "rg", "ag":
		valueFlags = map[string]bool{"-e": true, "--regexp": true}
	case "sed":
		valueFlags = map[string]bool{"-e": true, "--expression": true}
	case "awk", "jq":
		valueFlags = map[string]bool{}
	default:
		return scripts
	}
	// When the pattern arrives through a flag, no operand is a pattern: every
	// operand is a file and must be checked as one. `grep --regexp=x
	// /etc/passwd` and `grep -f patterns /etc/passwd` are the cases this
	// exists for. Any spelling of such a flag counts, including a bundle of
	// short flags, so that an unusual spelling cannot exempt a path.
	byFlag := false
	for i, arg := range args {
		if (valueFlags[arg] || name == "sed" && sedScriptBundle(arg)) && i+1 < len(args) {
			scripts[i+1] = true
		}
		if len(valueFlags) > 0 && strings.HasPrefix(arg, "-") {
			if strings.HasPrefix(arg, "--") {
				byFlag = byFlag || strings.HasPrefix(arg, "--regexp") || strings.HasPrefix(arg, "--expression") || strings.HasPrefix(arg, "--file")
			} else {
				byFlag = byFlag || strings.ContainsAny(arg, "ef")
			}
		}
	}
	if byFlag {
		return scripts
	}
	// Otherwise the first argument that is not a flag, or the value of one.
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			if i+1 < len(args) {
				scripts[i+1] = true
			}
			break
		}
		if strings.HasPrefix(arg, "-") && arg != "-" {
			if takesValue(name, arg) {
				i++
			}
			continue
		}
		scripts[i] = true
		break
	}
	return scripts
}

// takesValue reports a flag of a pattern-taking tool whose value is the next
// argument, so the value is not mistaken for the pattern.
func takesValue(name, flag string) bool {
	switch name {
	case "grep", "egrep", "fgrep":
		switch flag {
		case "-A", "-B", "-C", "-m", "-f", "--include", "--exclude", "--exclude-dir", "--max-count", "--context", "--after-context", "--before-context", "--file", "--color", "--colour":
			return true
		}
	case "rg", "ag":
		switch flag {
		case "-A", "-B", "-C", "-m", "-g", "-t", "-T", "-f", "-j", "-M", "--glob", "--iglob", "--type", "--type-not", "--max-count", "--max-depth", "--context", "--after-context", "--before-context", "--file", "--color", "--colors", "--max-columns", "--sort", "--sortr", "--encoding", "-E", "--threads", "--max-filesize", "-d":
			return true
		}
	case "awk":
		switch flag {
		case "-F", "-v":
			return true
		}
	case "jq":
		return flag == "--indent"
	}
	return false
}

func hasAny(args []string, flags ...string) bool {
	for _, arg := range args {
		for _, flag := range flags {
			if arg == flag {
				return true
			}
		}
	}
	return false
}

func hasPrefixAny(args []string, prefixes ...string) bool {
	for _, arg := range args {
		for _, prefix := range prefixes {
			if strings.HasPrefix(arg, prefix) {
				return true
			}
		}
	}
	return false
}

func positionals(args []string) []string {
	var out []string
	for _, arg := range args {
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			out = append(out, arg)
		}
	}
	return out
}

// subcommand returns the first positional argument and the ones after it.
func subcommand(args []string) (string, []string) {
	for i, arg := range args {
		if !strings.HasPrefix(arg, "-") {
			return arg, args[i+1:]
		}
	}
	return "", nil
}

func oneOf(value string, options ...string) bool {
	for _, option := range options {
		if value == option {
			return true
		}
	}
	return false
}

// opensNoFiles are programs whose arguments are text, never a path they
// open, so an argument that looks like an outside path is only a string.
var opensNoFiles = map[string]bool{
	"echo": true, "printf": true, "true": true, "false": true, "seq": true, "expr": true, "sleep": true,
	"basename": true, "dirname": true,
}

// versionProbes are programs that are only read-only when asked for their
// version or help: everything else they do runs code or changes something.
var versionProbes = map[string]bool{
	"python": true, "python3": true, "node": true, "ruby": true, "perl": true, "php": true,
	"rustc": true, "java": true, "javac": true, "gcc": true, "g++": true, "clang": true, "make": true,
	"cmake": true, "swift": true, "bash": true, "zsh": true, "curl": true, "wget": true, "openssl": true,
	"terraform": true, "aws": true, "gh": true, "pnpm": true, "yarn": true, "bun": true, "deno": true,
	"dotnet": true, "helm": true, "gcloud": true, "az": true, "ssh": true, "tmux": true, "cargo": true,
}

func isVersionProbe(args []string) bool {
	return len(args) == 1 && oneOf(args[0], "--version", "-V", "-version", "version", "--help", "-h")
}

// bundled reports whether a short flag is present in any spelling: alone, with
// its value attached, or among others (`-ro out`). A letter that takes a value
// ends the bundle, because the rest is that value.
func bundled(args []string, wanted, takeValue string) bool {
	for _, arg := range args {
		if len(arg) < 2 || arg[0] != '-' || arg[1] == '-' {
			continue
		}
		for _, letter := range arg[1:] {
			if strings.ContainsRune(wanted, letter) {
				return true
			}
			if strings.ContainsRune(takeValue, letter) {
				break
			}
		}
	}
	return false
}

// endsAtFirstOperand is for programs whose second operand is a file they
// write. BSD versions stop reading flags at the first operand, so in `uniq a
// -o` the output file is called -o.
func endsAtFirstOperand(args []string) bool {
	for i, arg := range args {
		if arg == "--" {
			return len(args)-i <= 2
		}
		if arg == "-" || !strings.HasPrefix(arg, "-") {
			return i == len(args)-1
		}
	}
	return true
}

// readOnlyPrograms is the closed list. A nil check means every use of the
// program is read-only once its arguments have been checked as paths. A check
// that is not nil must also be known to takesActingFlags.
var readOnlyPrograms = map[string]func(args []string) bool{
	// Listing and reading files.
	"ls": nil, "pwd": nil, "cat": nil, "head": nil, "wc": nil, "stat": nil, "du": nil, "df": nil,
	"nl": nil, "tac": nil, "rev": nil, "cut": nil, "tr": nil, "column": nil, "fold": nil, "paste": nil,
	"join": nil, "comm": nil, "diff": nil, "cmp": nil, "strings": nil, "hexdump": nil, "od": nil,
	"basename": nil, "dirname": nil, "realpath": nil, "readlink": nil, "eza": nil, "exa": nil,
	"md5": nil, "md5sum": nil, "shasum": nil, "sha1sum": nil, "sha256sum": nil, "sha512sum": nil, "cksum": nil,
	"grep": nil, "egrep": nil, "fgrep": nil,
	"ag": func(args []string) bool { return !hasPrefixAny(args, "--pag") },
	"tail": func(args []string) bool {
		return !bundled(args, "fF", "nc") && !hasPrefixAny(args, "--f")
	},
	"file": func(args []string) bool { return !bundled(args, "C", "eFfmP") && !hasPrefixAny(args, "--com") },
	"tree": func(args []string) bool { return !bundled(args, "o", "") && !hasPrefixAny(args, "--ou") },
	"bat":  func(args []string) bool { return !hasPrefixAny(args, "--pager") && !hasAny(args, "cache") },
	"sort": func(args []string) bool {
		return !bundled(args, "o", "ktST") && !hasPrefixAny(args, "--o", "--co")
	},
	// uniq and xxd take an output file as their second operand.
	"uniq": endsAtFirstOperand,
	"xxd": func(args []string) bool {
		return endsAtFirstOperand(args) && !hasPrefixAny(args, "-r", "-p")
	},
	"rg": func(args []string) bool { return !hasPrefixAny(args, "--pre", "--hostname-bin") },
	"fd": func(args []string) bool {
		return !bundled(args, "xX", "eEtdSjco") && !hasPrefixAny(args, "--exec")
	},
	"find": func(args []string) bool {
		// The -exec clauses have been checked and removed by findExec.
		return !hasAny(args, "-delete", "-exec", "-execdir", "-ok", "-okdir", "-fprint", "-fprint0", "-fprintf", "-fls")
	},
	"sed": readOnlySed,
	"awk": readOnlyAwk,
	"jq": func(args []string) bool {
		// `env` and `$ENV` are jq's view of the environment.
		for _, arg := range args {
			if strings.Contains(arg, "env") || strings.Contains(arg, "$ENV") || strings.Contains(arg, "input_filename") ||
				strings.Contains(arg, "import") || strings.Contains(arg, "include") {
				return false
			}
		}
		// The flags that take a name and a value would be mistaken for the
		// filter; nothing is lost by asking about them.
		return !hasAny(args, "-f", "--from-file", "--arg", "--argjson", "--slurpfile", "--rawfile", "--args", "--jsonargs")
	},

	// Shell built-ins and small utilities with no effect outside the shell.
	"echo": nil, "true": nil, "false": nil, "test": nil, "[": nil, "[[": nil,
	// printf -v sets a variable, and the variable can be PATH.
	"printf": func(args []string) bool {
		return len(args) > 0 && (args[0] == "--" || !strings.HasPrefix(args[0], "-"))
	},
	"seq": nil, "expr": nil, "sleep": nil, "which": nil, "whereis": nil, "type": nil,

	// Facts about the machine and the user.
	"whoami": nil, "id": nil, "groups": nil, "uname": nil, "uptime": nil, "arch": nil, "nproc": nil,
	"sw_vers": nil, "locale": nil, "tty": nil, "getconf": nil, "free": nil, "vm_stat": nil,
	"lscpu": nil, "lsblk": nil, "pgrep": nil, "who": nil, "w": nil, "last": nil, "cal": nil,
	"system_profiler": nil, "netstat": nil, "lsof": nil,
	"hostname": func(args []string) bool {
		return len(args) == 0 || len(args) == 1 && oneOf(args[0], "-f", "-s", "-d", "-i", "-I", "-A", "--fqdn", "--short")
	},
	"ps":  readOnlyPS,
	"top": func(args []string) bool { return len(args) > 0 && oneOf(args[0], "-l", "-l1", "-b", "-bn1", "-b1") },
	"ss": func(args []string) bool {
		return !bundled(args, "KDF", "") && !hasPrefixAny(args, "--k", "--di", "--f")
	},
	"sysctl": func(args []string) bool {
		for _, arg := range args {
			if strings.Contains(arg, "=") {
				return false
			}
		}
		return len(args) > 0 && !bundled(args, "wfp", "") && !hasPrefixAny(args, "--")
	},
	"diskutil": func(args []string) bool {
		return len(args) > 0 && (oneOf(args[0], "list", "info", "activity") || len(args) > 1 && args[0] == "apfs" && args[1] == "list")
	},
	"ipconfig": func(args []string) bool { return len(args) > 0 && strings.HasPrefix(args[0], "get") },
	"scutil":   func(args []string) bool { return len(args) > 0 && oneOf(args[0], "--nwi", "--dns", "--proxy", "--get") },
	"pmset":    func(args []string) bool { return len(args) > 0 && args[0] == "-g" },
	"networksetup": func(args []string) bool {
		return len(args) > 0 && (strings.HasPrefix(args[0], "-get") || strings.HasPrefix(args[0], "-list"))
	},
	"ifconfig": func(args []string) bool { return len(positionals(args)) <= 1 },
	"date":     readOnlyDate,
	"crontab":  func(args []string) bool { return len(args) == 1 && args[0] == "-l" },
	"systemctl": func(args []string) bool {
		if bundled(args, "HM", "tpnos") || hasPrefixAny(args, "--h", "--mac") {
			return false
		}
		verb, _ := subcommand(args)
		return oneOf(verb, "status", "is-active", "is-enabled", "is-failed", "list-units", "list-unit-files", "list-timers", "show", "cat")
	},
	"launchctl": func(args []string) bool {
		verb, _ := subcommand(args)
		// print shows the environment set for the login session.
		return oneOf(verb, "list", "blame", "print-disabled")
	},

	// Developer tools, by subcommand.
	"git": readOnlyGit,
	"go": func(args []string) bool {
		verb, rest := subcommand(args)
		switch verb {
		case "version", "doc":
			return true
		case "list":
			// These compile, or run a program of the caller's choosing.
			for _, arg := range rest {
				if hasPrefixAny([]string{"-" + strings.TrimLeft(arg, "-")}, "-export", "-compiled", "-toolexec", "-exec", "-overlay", "-mod") && strings.HasPrefix(arg, "-") {
					return false
				}
			}
			return true
		case "env":
			return !hasAny(rest, "-w", "-u")
		}
		return false
	},
	"npm": func(args []string) bool {
		verb, _ := subcommand(args)
		return oneOf(verb, "ls", "list", "root", "prefix", "bin") || isVersionProbe(args) || (len(args) == 1 && args[0] == "-v")
	},
	"pip":  readOnlyPip,
	"pip3": readOnlyPip,
	"uv": func(args []string) bool {
		verb, rest := subcommand(args)
		if verb == "pip" {
			return readOnlyPip(rest)
		}
		// `uv tree` may otherwise update the lock file.
		return verb == "tree" && hasAny(rest, "--frozen", "--locked") || isVersionProbe(args)
	},
	"brew": func(args []string) bool {
		verb, _ := subcommand(args)
		return oneOf(verb, "list", "ls", "info", "deps", "leaves", "desc", "config") || hasAny(args, "--version", "--prefix")
	},
	"docker":  readOnlyContainers,
	"podman":  readOnlyContainers,
	"nerdctl": readOnlyContainers,
}

func readOnlyPip(args []string) bool {
	if hasPrefixAny(args, "--lo", "--py", "--cache", "--index", "--extra", "--prox") {
		return false
	}
	verb, _ := subcommand(args)
	return oneOf(verb, "list", "show", "freeze", "check") || isVersionProbe(args)
}

// readOnlyContainers allows listings and version facts. `inspect` and `logs`
// are left out: a container's configuration is where its secrets are.
func readOnlyContainers(args []string) bool {
	if bundled(args, "Hc", "") || hasPrefixAny(args, "--host", "--context", "--config") {
		return false
	}
	verb, rest := subcommand(args)
	switch verb {
	case "ps", "images", "version", "info":
		return true
	case "container", "image", "volume", "network":
		noun, _ := subcommand(rest)
		return oneOf(noun, "ls", "list")
	}
	return false
}

func readOnlyGit(args []string) bool {
	// Options before the subcommand. -c sets configuration for the one
	// command, and several configuration keys name a program to run.
	i := 0
	for i < len(args) && strings.HasPrefix(args[i], "-") {
		switch args[i] {
		case "--no-pager", "--no-optional-locks", "--literal-pathspecs", "--version":
			i++
		case "-C":
			i += 2
		default:
			return false
		}
	}
	if i >= len(args) {
		return len(args) > 0 && args[len(args)-1] == "--version"
	}
	verb, rest := args[i], args[i+1:]
	for _, arg := range rest {
		// --ext-diff, which git also accepts cut short.
		if strings.HasPrefix(arg, "--ext") && !strings.HasPrefix(arg, "--exte") {
			return false
		}
	}
	if hasPrefixAny(rest, "--ou", "--op", "-O", "--exec", "--upload-pack", "--receive-pack") || verb == "grep" && bundled(rest, "O", "efABCm") {
		return false
	}
	operands := positionals(rest)
	switch verb {
	case "status", "log", "diff", "show", "rev-parse", "describe", "ls-files", "ls-tree", "blame",
		"shortlog", "cat-file", "grep", "whatchanged", "merge-base", "rev-list", "for-each-ref",
		"version", "name-rev", "count-objects", "check-ignore", "diff-tree", "show-ref":
		return true
	case "reflog":
		return len(operands) == 0 || operands[0] == "show"
	case "branch":
		// Anything not known to list is taken to change something.
		listing := false
		for _, arg := range rest {
			switch {
			case oneOf(arg, "-l", "--list", "--contains", "--no-contains", "--merged", "--no-merged", "--points-at", "--show-current"):
				listing = true
			case strings.HasPrefix(arg, "--"):
				if !oneOf(arg, "--all", "--remotes", "--verbose", "--no-color") && !hasPrefixAny([]string{arg}, "--sort", "--format=", "--color", "--abbrev", "--column", "--contains=", "--merged=", "--points-at=") {
					return false
				}
			case strings.HasPrefix(arg, "-") && strings.Trim(arg[1:], "arvi") != "":
				return false
			}
		}
		return len(operands) == 0 || listing
	case "tag":
		listing := false
		for _, arg := range rest {
			switch {
			case oneOf(arg, "-l", "--list", "--contains", "--no-contains", "--merged", "--no-merged", "--points-at"):
				listing = true
			case strings.HasPrefix(arg, "--"):
				if !hasPrefixAny([]string{arg}, "--sort", "--format=", "--color", "--column", "--contains=", "--merged=", "--points-at=") {
					return false
				}
			case strings.HasPrefix(arg, "-") && strings.Trim(arg[1:], "lni0123456789") != "":
				return false
			}
		}
		return len(operands) == 0 || listing
	case "remote":
		return len(operands) == 0 || operands[0] == "get-url"
	case "stash":
		return len(operands) > 0 && oneOf(operands[0], "list", "show")
	case "worktree":
		return len(operands) > 0 && operands[0] == "list"
	case "config":
		// Repository configuration only: the file is already readable in the
		// workspace. The user's global configuration is not.
		return hasAny(rest, "--local") && hasAny(rest, "--get", "--get-all", "--list", "-l")
	}
	return false
}

// readOnlyPS accepts the listings and refuses the forms that add each
// process's environment: a bare e among BSD-style letters, and -E on macOS.
func readOnlyPS(args []string) bool {
	for i, arg := range args {
		if strings.Contains(arg, "env") {
			return false
		}
		if i > 0 && len(args[i-1]) > 1 && args[i-1][0] == '-' && strings.ContainsRune("oOuUpCgGtks", rune(args[i-1][len(args[i-1])-1])) {
			continue
		}
		if strings.HasPrefix(arg, "--") {
			continue
		}
		if strings.HasPrefix(arg, "-") {
			if bundled([]string{arg}, "E", "oOuUpCgGtk") {
				return false
			}
			continue
		}
		if strings.Contains(arg, "e") {
			return false
		}
	}
	return true
}

// readOnlyDate accepts printing the date, or another one. Without -j, macOS
// date given a plain operand sets the clock.
func readOnlyDate(args []string) bool {
	parseOnly := hasAny(args, "-j", "-jn", "-ju", "-uj")
	if bundled(args, "s", "dfrvI") || hasPrefixAny(args, "--s", "--fi") {
		return false
	}
	for i := 0; i < len(args); i++ {
		switch arg := args[i]; {
		case arg == "-d" || arg == "-r" || arg == "-v":
			i++
		case arg == "-f" && parseOnly:
			i++
		case bundled([]string{arg}, "f", "drvI") && !parseOnly:
			return false
		case strings.HasPrefix(arg, "-") || strings.HasPrefix(arg, "+") || parseOnly:
		default:
			return false
		}
	}
	return true
}

// sedScriptBundle reports short flags ending in e, whose next argument is the
// program: -e, -ne, -nEe.
func sedScriptBundle(arg string) bool {
	return len(arg) > 1 && arg[0] == '-' && arg[len(arg)-1] == 'e' && strings.Trim(arg[1:len(arg)-1], "nEr") == ""
}

func readOnlySed(args []string) bool {
	scripts := scriptArguments("sed", args)
	if len(scripts) == 0 {
		return false
	}
	for i, arg := range args {
		if scripts[i] {
			if !sedOnlyPrints(arg) {
				return false
			}
			continue
		}
		// Known flags only: -i edits in place, and long flags may be cut
		// short.
		if strings.HasPrefix(arg, "-") && arg != "-" && !sedScriptBundle(arg) && strings.Trim(arg[1:], "nErlsuz") != "" &&
			!oneOf(arg, "--quiet", "--silent", "--regexp-extended", "--expression", "--posix", "--unbuffered", "--null-data", "--separate") {
			return false
		}
	}
	return true
}

func readOnlyAwk(args []string) bool {
	scripts := scriptArguments("awk", args)
	if len(scripts) == 0 {
		return false
	}
	for i := 0; i < len(args); i++ {
		if scripts[i] {
			// What follows the program is files and assignments.
			return awkOnlyPrints(args[i])
		}
		switch arg := args[i]; {
		case arg == "-F":
			i++
		case strings.HasPrefix(arg, "-F"):
		case arg == "-v" && i+1 < len(args) && awkAssignment(args[i+1]):
			i++
		case strings.HasPrefix(arg, "-v") && awkAssignment(arg[2:]):
		default:
			// -f, -i and the long flags bring in a program from elsewhere.
			return false
		}
	}
	return false
}

// ClassifiesReadOnly reports whether this platform's commands are classified
// as read-only at all. The classification reads POSIX shell text and POSIX
// paths, so on Windows no command is ever marked read-only.
func ClassifiesReadOnly() bool { return filepath.Separator == '/' }

// classifyReadOnly is the whole-command answer. ReadOnly means the command
// only reads the workspace; ReadOnlyOutside means it only reads, but reads
// somewhere else too, and names no credential store. They are never both set.
//
// A command proven to only read has been understood completely, so whatever
// made the general analysis give up on it, such as a command substitution, no
// longer applies.
func classifyReadOnly(a *Analysis, workspace string) {
	if !ClassifiesReadOnly() || len(a.HardDenyReasons) > 0 || len(a.ConfirmReasons) > 0 ||
		len(a.PublicationTargets) > 0 || a.NetworkCommand {
		return
	}
	script, err := parseScript(a.Raw)
	if err != nil {
		return
	}
	reader := &scriptReader{workspace: workspace, credentials: a}
	if reader.readsOnly(script) {
		a.ReadOnly = true
	} else {
		if len(a.CredentialTargets) > 0 {
			return
		}
		wider := &reach{}
		reader = &scriptReader{workspace: workspace, reach: wider, credentials: a}
		if !reader.readsOnly(script) || !wider.used || len(a.CredentialTargets) > 0 {
			return
		}
		a.ReadOnlyOutside = true
	}
	a.Inspectable, a.Reasons = true, nil
	for _, program := range reader.programs {
		if !contains(a.Executables, program) {
			a.Executables = append(a.Executables, program)
		}
	}
	for _, operation := range reader.operations {
		if !contains(a.Operations, operation) {
			a.Operations = append(a.Operations, operation)
		}
	}
}
