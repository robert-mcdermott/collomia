package shell

import (
	"path/filepath"
	"strings"

	"github.com/robert-mcdermott/collomia/internal/secrets"
)

// A read-only command is one whose whole effect is to print something: it
// writes no file, starts no other program, changes no setting, and names
// nothing outside the directory it was started in. `ls`, `grep -rn TODO .`,
// `git status`, `git log | head -20`.
//
// The permission layer runs these without asking, for the same reason it has
// always run read_file and list_files without asking: a prompt that is
// approved every time carries no information, and reading a workspace is what
// the person started the session for.
//
// The classification is a closed list, and everything about it leans toward
// "not read-only", because that answer only costs a prompt:
//
//   - A program is on the list by name, and only when written as a bare name.
//     `./ls` is a file in the workspace, not the system's ls.
//   - A flag that makes a listed program write or run something (`find
//     -exec`, `sort -o`, `rg --pre`, `git -c`) takes it off the list.
//   - Any argument that could name a path outside the starting directory
//     takes the command off the list: an absolute path, `~`, a `..`
//     component, a variable. The analysis cannot see what a variable expands
//     to.
//   - A leading assignment (`PAGER=x git log`) takes it off the list, because
//     environment variables are how a reader is told to run something else.
//   - A redirection to anything but /dev/null takes it off the list.
//   - Programs that print the environment (`env`, `printenv`, `set`) or the
//     process table with its environment (`ps`) are not on it. The
//     environment is where credentials live.
//   - A command the analysis treats as using the network is never read-only,
//     which leaves out `kubectl get`, `git ls-remote` and `curl`. Reading a
//     remote system with the user's credentials is a different question from
//     reading the workspace.
//
// Two limits are worth stating. A symlink inside the workspace that points
// outside it is followed, as it is by any command. And the list describes
// Unix tools; on Windows nothing is classified as read-only.

// readOnlySegment reports whether one simple command is read-only.
func readOnlySegment(tokens []string, reach *reach) bool {
	if len(tokens) == 0 {
		return true
	}
	for depth := 0; depth < 4; depth++ {
		if len(tokens) == 0 || isAssignment(tokens[0]) {
			return false
		}
		word := tokens[0]
		if word != "[" && strings.ContainsAny(word, `/\$*?[`) {
			return false
		}
		name, args := strings.ToLower(word), tokens[1:]
		switch name {
		case "time", "command", "nice", "nohup", "timeout", "stdbuf":
			if name == "command" && len(args) > 0 && (args[0] == "-v" || args[0] == "-V") {
				// `command -v go` asks where a program is; it runs nothing.
				for _, arg := range args[1:] {
					if leavesWorkspace(arg) {
						return false
					}
				}
				return true
			}
			// Transparent wrappers: what matters is the command they run.
			next, _, uncertain := wrapperTarget(name, args)
			if uncertain != "" || next < 0 || next >= len(args) {
				return false
			}
			tokens = args[next:]
			continue
		}
		return readOnlyInvocation(name, args, reach)
	}
	return false
}

// reach describes a session that may read outside its workspace. A nil reach
// is the ordinary case, where any argument that leaves the workspace takes a
// command off the list.
type reach struct {
	// workspace resolves a relative argument such as ../notes.
	workspace string
	// used records that some argument did leave the workspace, which is what
	// separates "reads the workspace" from "reads somewhere else".
	used bool
}

// namesOnly lists the programs that report on files without printing what is
// in them. Pointed at a home directory they show names and sizes; a program
// that prints contents would show what the credential stores in it hold.
var namesOnly = map[string]bool{
	"ls": true, "stat": true, "du": true, "df": true, "basename": true, "dirname": true,
	"realpath": true, "readlink": true, "eza": true, "exa": true, "file": true, "tree": true,
	"find": true, "fd": true, "test": true, "[": true,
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

// allows reports whether an argument that leaves the workspace is one a
// session with reach may read without asking.
//
// It is narrower than "anything outside". The credential analysis reads
// whole arguments as written, so the forms it cannot see are refused here: a
// path behind `--flag=`, a pattern the shell would expand into names nobody
// has read, and a directory that holds a credential store when the program
// prints what it finds there.
func (r *reach) allows(name, arg string) bool {
	if r == nil || !(namesOnly[name] || printsContents[name]) || strings.Contains(arg, `\`) || expands(arg) {
		return false
	}
	for _, piece := range strings.FieldsFunc(arg, func(r rune) bool { return r == '=' || r == '{' || r == '}' || r == ',' || r == ':' }) {
		if strings.HasPrefix(piece, "-") {
			at := strings.IndexAny(piece, "/~.")
			if at < 0 {
				continue
			}
			piece = piece[at:]
		}
		if piece == "/dev/null" || !outsidePath(piece) {
			continue
		}
		if strings.HasPrefix(piece, "~") && piece != "~" && !strings.HasPrefix(piece, "~/") {
			// ~other is another user's home; nothing here resolves it.
			return false
		}
		if secrets.ClassifyArgument(piece, r.workspace) != "" {
			return false
		}
		if namesOnly[name] {
			continue
		}
		if strings.ContainsAny(piece, "*?[") || secrets.EnclosesArgument(piece, r.workspace) != "" {
			return false
		}
	}
	r.used = true
	return true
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

func readOnlyInvocation(name string, args []string, reach *reach) bool {
	check, known := readOnlyPrograms[name]
	if !known {
		if versionProbes[name] {
			return isVersionProbe(args)
		}
		return false
	}
	if opensNoFiles[name] {
		// Their arguments are not paths, but `echo $AWS_SECRET_ACCESS_KEY`
		// prints the environment as surely as printenv does.
		for _, arg := range args {
			if expands(arg) {
				return false
			}
		}
		return true
	}
	scripts := scriptArguments(name, args)
	for i, arg := range args {
		if scripts[i] {
			continue
		}
		if leavesWorkspace(arg) && !reach.allows(name, arg) {
			return false
		}
	}
	return check == nil || check(args)
}

// leavesWorkspace reports an argument that names, or could expand to, a path
// outside the directory the command starts in.
func leavesWorkspace(arg string) bool {
	if strings.Contains(arg, `\`) || expands(arg) {
		return true
	}
	// A path can hide behind `--flag=`, inside braces, or after a colon, so
	// every piece is checked rather than the argument as a whole.
	for _, piece := range strings.FieldsFunc(arg, func(r rune) bool { return r == '=' || r == '{' || r == '}' || r == ',' || r == ':' }) {
		if strings.HasPrefix(piece, "-") {
			// A value attached to a short flag: -f/etc/passwd, -I../x.
			at := strings.IndexAny(piece, "/~.")
			if at < 0 {
				continue
			}
			piece = piece[at:]
		}
		if piece == "/dev/null" {
			continue
		}
		if outsidePath(piece) {
			return true
		}
	}
	return false
}

// expands reports an argument the shell would rewrite before the program
// sees it: $HOME, ${X}, $(…), a backquote. The text does not show the result.
// A trailing or isolated $ is a regular-expression anchor and is left alone.
func expands(arg string) bool {
	if strings.Contains(arg, "`") {
		return true
	}
	for i := 0; i < len(arg)-1; i++ {
		if arg[i] != '$' {
			continue
		}
		next := arg[i+1]
		if next == '{' || next == '(' || next == '_' || next == '?' || next == '@' || next == '*' || next == '#' || next == '!' ||
			next >= '0' && next <= '9' || next >= 'a' && next <= 'z' || next >= 'A' && next <= 'Z' {
			return true
		}
	}
	return false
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
		if valueFlags[arg] && i+1 < len(args) {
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
var opensNoFiles = map[string]bool{"echo": true, "printf": true, "true": true, "false": true, "seq": true, "expr": true, "sleep": true}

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

// readOnlyPrograms is the closed list. A nil check means every use of the
// program is read-only once its arguments have passed leavesWorkspace.
var readOnlyPrograms = map[string]func(args []string) bool{
	// Listing and reading files.
	"ls": nil, "pwd": nil, "cat": nil, "head": nil, "wc": nil, "stat": nil, "du": nil, "df": nil,
	"nl": nil, "tac": nil, "rev": nil, "cut": nil, "tr": nil, "column": nil, "fold": nil, "paste": nil,
	"join": nil, "comm": nil, "diff": nil, "cmp": nil, "strings": nil, "hexdump": nil, "od": nil,
	"basename": nil, "dirname": nil, "realpath": nil, "readlink": nil, "eza": nil, "exa": nil,
	"md5": nil, "md5sum": nil, "shasum": nil, "sha1sum": nil, "sha256sum": nil, "sha512sum": nil, "cksum": nil,
	"grep": nil, "egrep": nil, "fgrep": nil, "ag": nil,
	"tail": func(args []string) bool {
		return !hasAny(args, "-f", "-F", "--follow") && !hasPrefixAny(args, "--follow=")
	},
	"file": func(args []string) bool { return !hasAny(args, "-C", "--compile") },
	"tree": func(args []string) bool { return !hasAny(args, "-o") },
	"bat":  func(args []string) bool { return !hasPrefixAny(args, "--pager") },
	"sort": func(args []string) bool {
		return !hasAny(args, "-o") && !hasPrefixAny(args, "--output", "--compress-program", "-o")
	},
	// uniq and xxd take an output file as their second operand.
	"uniq": func(args []string) bool { return len(positionals(args)) <= 1 },
	"xxd": func(args []string) bool {
		return len(positionals(args)) <= 1 && !hasAny(args, "-r", "-revert")
	},
	"rg": func(args []string) bool { return !hasPrefixAny(args, "--pre") },
	"fd": func(args []string) bool {
		return !hasAny(args, "-x", "-X", "--exec", "--exec-batch")
	},
	"find": func(args []string) bool {
		return !hasAny(args, "-delete", "-exec", "-execdir", "-ok", "-okdir", "-fprint", "-fprint0", "-fprintf", "-fls")
	},
	"sed": readOnlySed,
	"awk": readOnlyAwk,
	"jq": func(args []string) bool {
		// `env` and `$ENV` are jq's view of the environment.
		for _, arg := range args {
			if strings.Contains(arg, "env") || strings.Contains(arg, "$ENV") || strings.Contains(arg, "input_filename") {
				return false
			}
		}
		// The flags that take a name and a value would be mistaken for the
		// filter; nothing is lost by asking about them.
		return !hasAny(args, "-f", "--from-file", "--arg", "--argjson", "--slurpfile", "--rawfile", "--args", "--jsonargs")
	},

	// Shell built-ins and small utilities with no effect outside the shell.
	"echo": nil, "printf": nil, "true": nil, "false": nil, "test": nil, "[": nil, "cd": nil,
	"seq": nil, "expr": nil, "sleep": nil, "which": nil, "whereis": nil, "type": nil,

	// Facts about the machine and the user.
	"whoami": nil, "id": nil, "groups": nil, "uname": nil, "uptime": nil, "arch": nil, "nproc": nil,
	"sw_vers": nil, "locale": nil, "tty": nil, "getconf": nil, "free": nil, "vm_stat": nil,
	"lscpu": nil, "lsblk": nil, "pgrep": nil,
	"hostname": func(args []string) bool { return len(positionals(args)) == 0 },
	"date": func(args []string) bool {
		if hasAny(args, "-s") || hasPrefixAny(args, "--set") {
			return false
		}
		for _, operand := range positionals(args) {
			if !strings.HasPrefix(operand, "+") {
				return false
			}
		}
		return true
	},
	"crontab": func(args []string) bool { return len(args) == 1 && args[0] == "-l" },
	"systemctl": func(args []string) bool {
		verb, _ := subcommand(args)
		return oneOf(verb, "status", "is-active", "is-enabled", "is-failed", "list-units", "list-unit-files", "list-timers", "show", "cat")
	},
	"launchctl": func(args []string) bool {
		verb, _ := subcommand(args)
		return oneOf(verb, "list", "print", "blame", "print-disabled")
	},

	// Developer tools, by subcommand.
	"git": readOnlyGit,
	"go": func(args []string) bool {
		verb, rest := subcommand(args)
		switch verb {
		case "version", "doc", "list":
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
		return verb == "tree" || isVersionProbe(args)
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
	verb, _ := subcommand(args)
	return oneOf(verb, "list", "show", "freeze", "check") || isVersionProbe(args)
}

// readOnlyContainers allows listings and version facts. `inspect` and `logs`
// are left out: a container's configuration is where its secrets are.
func readOnlyContainers(args []string) bool {
	if hasAny(args, "-H", "--host", "--context", "--config") {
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
	if hasPrefixAny(rest, "--output", "--ext-diff", "--open-files-in-pager", "-O", "--exec", "--upload-pack", "--receive-pack") {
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
		if hasAny(rest, "-d", "-D", "-m", "-M", "-c", "-C", "-u", "--delete", "--move", "--copy", "--set-upstream-to", "--unset-upstream", "--edit-description", "-f", "--force") {
			return false
		}
		return len(operands) == 0 || hasAny(rest, "-l", "--list", "--contains", "--merged", "--no-merged", "--show-current")
	case "tag":
		return len(operands) == 0 || hasAny(rest, "-l", "--list")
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

// readOnlySed allows the forms that only print: a line-range or pattern
// address with p, d or q, and a single substitution with ordinary flags.
// sed's w command and the s///w and s///e flags write files and run commands.
func readOnlySed(args []string) bool {
	if hasAny(args, "-i", "-f", "--in-place", "--file") || hasPrefixAny(args, "-i", "--in-place", "--file") {
		return false
	}
	scripts := scriptArguments("sed", args)
	if len(scripts) == 0 {
		return false
	}
	for index := range scripts {
		for _, command := range strings.Split(args[index], ";") {
			if !readOnlySedCommand(strings.TrimSpace(command)) {
				return false
			}
		}
	}
	return true
}

func readOnlySedCommand(command string) bool {
	if command == "" {
		return true
	}
	if command[0] == 's' && len(command) > 3 {
		delimiter := command[1]
		parts := strings.Split(command[2:], string(delimiter))
		if len(parts) != 3 || strings.Contains(command, `\`+string(delimiter)) {
			return false
		}
		return strings.Trim(parts[2], "gpiI0123456789") == ""
	}
	// An address, then one of p, d, q or =. The address may be line numbers,
	// $ or /patterns/, so only the final command letter is examined, and the
	// address must not itself contain a command that takes a file name.
	last := command[len(command)-1]
	if !strings.ContainsRune("pdq=", rune(last)) {
		return false
	}
	address := command[:len(command)-1]
	inPattern := false
	for _, r := range address {
		if r == '/' {
			inPattern = !inPattern
			continue
		}
		if inPattern {
			continue
		}
		if !strings.ContainsRune("0123456789,$!+~ ", r) {
			return false
		}
	}
	return !inPattern
}

// readOnlyAwk refuses any program that could write a file or run a command.
// `>` is also awk's comparison operator, so `$3 > 5` is refused too; that
// only costs a prompt.
func readOnlyAwk(args []string) bool {
	// No long options at all: --source, --file, --include, --load and --exec
	// each bring in a program from somewhere else.
	if hasAny(args, "-f", "-i", "-l", "-E") || hasPrefixAny(args, "--") {
		return false
	}
	scripts := scriptArguments("awk", args)
	if len(scripts) == 0 {
		return false
	}
	for index := range scripts {
		program := args[index]
		for _, unsafe := range []string{">", "|", "system", "getline", "close", "fflush", "ENVIRON", "PROCINFO", "@"} {
			if strings.Contains(program, unsafe) {
				return false
			}
		}
	}
	// -v and -F values and file operands were checked by leavesWorkspace.
	return true
}

// readOnlyRedirections reports whether every redirection in the command is
// harmless: a duplicated descriptor (2>&1), output to /dev/null, or input
// from a file inside the workspace. Quoted text is skipped. A here-document
// is refused; nothing on the list needs one.
func readOnlyRedirections(command string) bool {
	runes := []rune(command)
	for i := 0; i < len(runes); i++ {
		switch runes[i] {
		case '\\':
			i++
		case '\'':
			for i++; i < len(runes) && runes[i] != '\''; i++ {
			}
		case '"':
			for i++; i < len(runes) && runes[i] != '"'; i++ {
				if runes[i] == '\\' {
					i++
				}
			}
		case '>', '<':
			input := runes[i] == '<'
			i++
			if input && i < len(runes) && (runes[i] == '<' || runes[i] == '(' || runes[i] == '>') {
				return false
			}
			for i < len(runes) && (runes[i] == '>' || runes[i] == '|') {
				i++
			}
			if i < len(runes) && runes[i] == '&' {
				// >&2, 2>&1, >&- duplicate or close a descriptor.
				i++
				start := i
				for i < len(runes) && (runes[i] >= '0' && runes[i] <= '9' || runes[i] == '-') {
					i++
				}
				if i == start || (i < len(runes) && !strings.ContainsRune(" \t\n;|&)", runes[i])) {
					return false
				}
				i--
				continue
			}
			for i < len(runes) && (runes[i] == ' ' || runes[i] == '\t') {
				i++
			}
			start := i
			for i < len(runes) && !strings.ContainsRune(" \t\n;|&()<>", runes[i]) {
				i++
			}
			target := strings.Trim(string(runes[start:i]), `"'`)
			i--
			if target == "/dev/null" {
				continue
			}
			if !input || target == "" || leavesWorkspace(target) {
				return false
			}
		}
	}
	return true
}

// readOnlyCommand is the whole-command answer. It is computed only for a
// command the analysis could read in full and found nothing to confirm in.
//
// The second result is the answer for a session that may read outside its
// workspace: true when the command is read-only but for naming such a path.
// The two are never both true.
// ClassifiesReadOnly reports whether this platform's commands are classified
// as read-only at all. The classification reads POSIX shell text and POSIX
// paths, so on Windows no command is ever marked read-only.
func ClassifiesReadOnly() bool { return filepath.Separator == '/' }

func readOnlyCommand(a *Analysis, segments []parsedSegment, workspace string) (inside, outside bool) {
	if !a.Inspectable || len(a.HardDenyReasons) > 0 || len(a.ConfirmReasons) > 0 ||
		len(a.PublicationTargets) > 0 || a.NetworkCommand || len(segments) == 0 {
		return false, false
	}
	if !ClassifiesReadOnly() {
		return false, false
	}
	if !readOnlyRedirections(a.Raw) {
		return false, false
	}
	// A group or subshell is still a list of simple commands, each checked
	// here. A keyword such as `for` or `if` is not on the list.
	inside = true
	for _, segment := range segments {
		if !readOnlySegment(segment.tokens, nil) {
			inside = false
			break
		}
	}
	if inside {
		return true, false
	}
	if len(a.CredentialTargets) > 0 {
		return false, false
	}
	wider := &reach{workspace: workspace}
	for _, segment := range segments {
		if !readOnlySegment(segment.tokens, wider) {
			return false, false
		}
	}
	return false, wider.used
}
