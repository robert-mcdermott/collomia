package shell

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/robert-mcdermott/collomia/internal/secrets"
)

// This file decides whether a parsed script only reads.
//
// It walks the script the way the shell would, keeping what each variable may
// hold and which folders the script may be in, and checks every simple command
// against the closed list in readonly.go with its real arguments. State only
// ever covers more than what can happen: a branch is joined with the case
// where it did not run, a loop body is walked until nothing new appears, and
// a cd that may have failed leaves both folders possible. Anything that
// cannot be pinned down is a refusal.

const (
	// unknownMark stands for text a read-only command produced. It is safe to
	// print, because whatever printed it was allowed to, and safe as nothing
	// else.
	unknownMark = "\x00"
	// environmentMark stands for an environment variable's value, which may be
	// a credential. Nothing may print it.
	environmentMark = "\x01"

	maxBindings   = 400
	maxLoopPasses = 4
	maxSteps      = 4000
	maxGlobFiles  = 2000
)

// scriptValue is one value a variable may hold. A glob value stands for the
// name of any file its pattern matches.
type scriptValue struct {
	text string
	glob bool
}

type scriptState struct {
	vars map[string][]scriptValue
	cwds []string
}

func (s scriptState) clone() scriptState {
	vars := make(map[string][]scriptValue, len(s.vars))
	for name, values := range s.vars {
		vars[name] = values
	}
	return scriptState{vars: vars, cwds: append([]string(nil), s.cwds...)}
}

func addValue(values []scriptValue, value scriptValue) []scriptValue {
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values[:len(values):len(values)], value)
}

// join covers both states. A variable only one of them sets may be unset.
func join(a, b scriptState) scriptState {
	out := a.clone()
	for name, values := range b.vars {
		merged, both := out.vars[name]
		if !both {
			merged = []scriptValue{{}}
		}
		for _, value := range values {
			merged = addValue(merged, value)
		}
		out.vars[name] = merged
	}
	for name, values := range a.vars {
		if _, both := b.vars[name]; !both {
			out.vars[name] = addValue(values, scriptValue{})
		}
	}
	for _, cwd := range b.cwds {
		if !contains(out.cwds, cwd) {
			out.cwds = append(out.cwds, cwd)
		}
	}
	return out
}

func (s scriptState) size() int {
	n := len(s.cwds)
	for _, values := range s.vars {
		n += 1 + len(values)
	}
	return n
}

func contains(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

// scriptArg is one argument after expansion.
type scriptArg struct {
	text string
	// glob: the shell expands unquoted pattern characters in it.
	glob bool
	// lead: the first character comes from a file name nobody has seen, so
	// the argument may turn out to be a flag.
	lead bool
	// split: an unquoted expansion whose value may contain spaces, so it may
	// become several arguments.
	split bool
	// brace: bash rewrites {a,b} into several arguments; other shells do not.
	brace bool
	// omit: an unquoted expansion of nothing disappears.
	omit bool
}

type scriptReader struct {
	workspace string
	reach     *reach
	steps     int
	// found collects the programs run and the credential stores named, for
	// the analysis to report.
	programs    []string
	operations  []string
	credentials *Analysis
}

// readsOnly walks the whole script and reports whether everything in it only
// reads.
func (r *scriptReader) readsOnly(script scriptList) bool {
	cwd := r.workspace
	state := scriptState{vars: map[string][]scriptValue{}, cwds: []string{cwd}}
	_, ok := r.list(script, state)
	return ok && len(r.programs) > 0
}

func (r *scriptReader) list(list scriptList, state scriptState) (scriptState, bool) {
	// success is the state if the and/or list so far succeeded; any covers
	// every way it could have gone.
	success, any := state, state
	for _, item := range list {
		from := any
		if item.operator == "&&" {
			from = success
		}
		succeeded, either, ok := r.pipeline(item.pipeline, from)
		if !ok {
			return state, false
		}
		switch item.operator {
		case "":
			success, any = succeeded, either
		case "&&":
			success, any = succeeded, join(any, either)
		default:
			success, any = join(success, succeeded), join(any, either)
		}
	}
	return any, true
}

func (r *scriptReader) pipeline(pipeline scriptPipeline, state scriptState) (success, any scriptState, ok bool) {
	if len(pipeline) == 1 {
		success, any, _, ok = r.command(pipeline[0], state, nameList{})
		return success, any, ok
	}
	// Each part runs in its own shell in most shells and in this one in some,
	// so its effects may or may not be seen afterwards.
	out := state
	names := nameList{}
	for _, command := range pipeline {
		_, after, produced, ok := r.command(command, state, names)
		if !ok {
			return state, state, false
		}
		names = produced
		out = join(out, after)
	}
	return out, out, true
}

func (r *scriptReader) command(command scriptCommand, state scriptState, input nameList) (success, any scriptState, output nameList, ok bool) {
	if r.steps++; r.steps > maxSteps {
		return state, state, output, false
	}
	for _, redirect := range command.redirects {
		if !r.redirect(redirect, state) {
			return state, state, output, false
		}
	}
	switch command.kind {
	case groupCommand:
		after, ok := r.list(command.bodies[0], state)
		// A subshell's changes end with it. Keeping them possible costs
		// nothing.
		after = join(state, after)
		return after, after, output, ok
	case forCommand:
		var items []scriptValue
		for _, word := range command.words {
			if !r.substitutions([]scriptWord{word}, state) {
				return state, state, output, false
			}
			ok := r.bindings([]scriptWord{word}, state, func(args []scriptArg) bool {
				for _, arg := range args {
					if strings.Contains(arg.text, environmentMark) {
						return false
					}
					if arg.split || arg.brace {
						// Words nobody has read.
						items = addValue(items, scriptValue{text: unknownMark})
						continue
					}
					items = addValue(items, scriptValue{text: arg.text, glob: arg.glob})
				}
				return true
			})
			if !ok {
				return state, state, output, false
			}
		}
		if !assignable(command.name) {
			return state, state, output, false
		}
		if len(items) == 0 {
			return state, state, output, true
		}
		start := state.clone()
		start.vars[command.name] = items
		after, ok := r.loop(start, func(at scriptState) (scriptState, bool) {
			at.vars[command.name] = items
			return r.list(command.bodies[0], at)
		})
		after = join(state, after)
		return after, after, output, ok
	case loopCommand:
		after, ok := r.loop(state, func(at scriptState) (scriptState, bool) {
			tested, ok := r.list(command.conditions[0], at)
			if !ok {
				return at, false
			}
			body, ok := r.list(command.bodies[0], tested)
			return join(tested, body), ok
		})
		return after, after, output, ok
	case ifCommand:
		at := state
		var ends []scriptState
		for i, condition := range command.conditions {
			tested, ok := r.list(condition, at)
			if !ok {
				return state, state, output, false
			}
			body, ok := r.list(command.bodies[i], tested)
			if !ok {
				return state, state, output, false
			}
			ends = append(ends, body)
			at = tested
		}
		if len(command.bodies) > len(command.conditions) {
			body, ok := r.list(command.bodies[len(command.bodies)-1], at)
			if !ok {
				return state, state, output, false
			}
			at = body
		}
		for _, end := range ends {
			at = join(at, end)
		}
		return at, at, output, true
	}
	return r.simple(command, state, input)
}

// loop walks a body until another pass adds nothing that was not already
// possible.
func (r *scriptReader) loop(state scriptState, body func(scriptState) (scriptState, bool)) (scriptState, bool) {
	for pass := 0; pass < maxLoopPasses; pass++ {
		after, ok := body(state.clone())
		if !ok {
			return state, false
		}
		merged := join(state, after)
		if merged.size() == state.size() {
			return merged, true
		}
		state = merged
	}
	return state, false
}

// assignable reports a variable a script may set without changing what later
// commands do. A name already in the environment is exported to every program
// that follows, and the shell gives some names a meaning of their own: PATH
// decides which program runs.
func assignable(name string) bool {
	switch name {
	case "PATH", "IFS", "ENV", "CDPATH", "HOME", "PWD", "OLDPWD", "SHELL", "PS4", "SHELLOPTS", "BASHOPTS", "GLOBIGNORE", "TMPDIR", "FCEDIT", "HOSTFILE",
		"path", "cdpath", "fpath", "manpath", "module_path", "mailpath", "psvar", "watch", "status", "argv", "commands", "functions", "aliases", "options", "parameters", "signals":
		return false
	}
	if strings.HasPrefix(name, "BASH") || strings.HasPrefix(name, "LD_") || strings.HasPrefix(name, "DYLD_") ||
		strings.HasPrefix(name, "GIT_") || strings.HasSuffix(strings.ToUpper(name), "_PROXY") {
		return false
	}
	_, exported := os.LookupEnv(name)
	return !exported
}

// prefixAssignable lists what may be set for one command. Each changes how
// output looks and nothing else.
func prefixAssignable(name, value string) bool {
	switch name {
	case "PAGER", "GIT_PAGER":
		return value == "cat"
	case "TZ", "LANG", "LANGUAGE", "NO_COLOR", "CLICOLOR", "COLUMNS", "GIT_OPTIONAL_LOCKS", "GREP_COLOR", "GREP_COLORS":
	default:
		if !strings.HasPrefix(name, "LC_") {
			return false
		}
	}
	for _, c := range value {
		if !isNameRune(c, false) && !strings.ContainsRune("/+-.:, ", c) {
			return false
		}
	}
	return !strings.HasPrefix(value, "/") && !strings.Contains(value, "..") && !strings.HasPrefix(value, ":")
}

// substitutions walks the commands inside $(…) once. Their output is unknown
// text wherever the word is then used.
func (r *scriptReader) substitutions(words []scriptWord, state scriptState) bool {
	for _, word := range words {
		for _, part := range word {
			if part.kind == partCommand {
				if _, ok := r.list(part.body, state); !ok {
					return false
				}
			}
		}
	}
	return true
}

// bindings calls check once for every combination of values the variables in
// words may hold.
func (r *scriptReader) bindings(words []scriptWord, state scriptState, check func([]scriptArg) bool) bool {
	var names []string
	total := 1
	for _, word := range words {
		for _, part := range word {
			if part.kind != partVar {
				continue
			}
			if values, known := state.vars[part.text]; known && !contains(names, part.text) {
				names = append(names, part.text)
				if total *= len(values); total > maxBindings {
					return false
				}
			}
		}
	}
	binding := map[string]scriptValue{}
	for n := 0; n < total; n++ {
		rest := n
		for _, name := range names {
			values := state.vars[name]
			binding[name] = values[rest%len(values)]
			rest /= len(values)
		}
		args := make([]scriptArg, 0, len(words))
		for _, word := range words {
			arg, ok := expandWord(word, state, binding)
			if !ok {
				return false
			}
			if !arg.omit {
				args = append(args, arg)
			}
		}
		if r.steps++; r.steps > maxSteps || !check(args) {
			return false
		}
	}
	return true
}

func expandWord(word scriptWord, state scriptState, binding map[string]scriptValue) (scriptArg, bool) {
	arg := scriptArg{}
	solid, opened, separated := false, false, false
	for _, part := range word {
		start := arg.text == ""
		switch part.kind {
		case partText:
			if part.quoted || part.text != "" {
				solid = true
			}
			if !part.quoted && strings.ContainsAny(part.text, "*?[") {
				arg.glob = true
				if start && strings.ContainsRune("*?[", rune(part.text[0])) {
					arg.lead = true
				}
			}
			if !part.quoted {
				opened = opened || strings.Contains(part.text, "{")
				separated = separated || strings.Contains(part.text, ",") || strings.Contains(part.text, "..")
			}
			arg.text += part.text
			continue
		case partCommand:
			arg.text += unknownMark
			arg.split = arg.split || !part.quoted
		case partArithmetic:
			if !numericExpression(part.text, state) {
				return arg, false
			}
			arg.text += "0"
			solid = true
			continue
		case partDerived:
			values, known := state.vars[part.text]
			if !known {
				return arg, false
			}
			for _, value := range values {
				if strings.Contains(value.text, environmentMark) {
					return arg, false
				}
			}
			arg.text += unknownMark
			arg.split = arg.split || !part.quoted
		case partVar:
			value, set := variable(part, binding)
			if !part.quoted {
				if strings.ContainsAny(value.text, unknownMark+environmentMark) || value.glob || set && strings.ContainsAny(value.text, " \t\n*?[") {
					arg.split = true
				}
			}
			if value.glob {
				arg.glob = true
				arg.lead = arg.lead || start && value.text != "" && strings.ContainsRune("*?[", rune(value.text[0]))
			}
			arg.text += value.text
		}
		if part.quoted || arg.text != "" {
			solid = true
		}
	}
	arg.omit = !solid && arg.text == ""
	arg.brace = opened && separated
	if arg.text == "[" || arg.text == "[[" {
		// On its own it is the name of a program, not a pattern.
		arg.glob, arg.lead = false, false
	}
	return arg, true
}

// variable is the value of $name. set reports one the script itself assigned.
func variable(part scriptPart, binding map[string]scriptValue) (scriptValue, bool) {
	if value, set := binding[part.text]; set {
		if value.text == "" && part.hasFallback {
			return scriptValue{text: part.fallback}, true
		}
		return value, true
	}
	switch part.text {
	case "?", "#":
		return scriptValue{text: "0"}, false
	case "HOME":
		return scriptValue{text: "~"}, false
	case "PWD":
		return scriptValue{text: "."}, false
	case "USER", "LOGNAME", "SHELL", "LANG", "TERM", "PATH", "TMPDIR":
		// Facts, not credentials.
		return scriptValue{text: unknownMark}, false
	}
	return scriptValue{text: environmentMark}, false
}

// numericExpression accepts arithmetic over numbers and variables known to
// hold numbers. A shell evaluates a variable's text as an expression, and an
// expression can contain a command.
func numericExpression(expression string, state scriptState) bool {
	for i := 0; i < len(expression); {
		c := rune(expression[i])
		if !isNameRune(c, true) {
			if !strings.ContainsRune("0123456789 +-*/%()<>$", c) {
				return false
			}
			i++
			continue
		}
		end := i
		for end < len(expression) && isNameRune(rune(expression[end]), false) {
			end++
		}
		values, known := state.vars[expression[i:end]]
		if !known {
			return false
		}
		for _, value := range values {
			if value.glob || strings.Trim(value.text, "0123456789") != "" {
				return false
			}
		}
		i = end
	}
	return true
}

// redirect accepts output to /dev/null and input from a file that may be read.
func (r *scriptReader) redirect(redirect scriptRedirect, state scriptState) bool {
	if !r.substitutions([]scriptWord{redirect.target}, state) {
		return false
	}
	return r.bindings([]scriptWord{redirect.target}, state, func(args []scriptArg) bool {
		if len(args) != 1 || args[0].split || args[0].brace {
			return false
		}
		if args[0].text == "/dev/null" {
			return true
		}
		return redirect.input && args[0].text != "" && r.pathAllowed("cat", args[0], state)
	})
}

func (r *scriptReader) simple(command scriptCommand, state scriptState, input nameList) (success, any scriptState, output nameList, ok bool) {
	refused := func() (scriptState, scriptState, nameList, bool) { return state, state, nameList{}, false }
	if !r.substitutions(command.words, state) {
		return refused()
	}
	next := state
	for _, assignment := range command.assignments {
		if !r.substitutions([]scriptWord{assignment.value}, state) {
			return refused()
		}
		var values []scriptValue
		ok := r.bindings([]scriptWord{assignment.value}, next, func(args []scriptArg) bool {
			value := scriptValue{}
			if len(args) == 1 {
				// Nothing is split or expanded in an assignment, so pattern
				// characters stay as they are and expand when used unquoted.
				value = scriptValue{text: args[0].text}
			}
			if strings.Contains(value.text, environmentMark) {
				return false
			}
			if len(command.words) > 0 {
				first, _ := command.words[0].literal()
				return prefixAssignable(assignment.name, value.text) || assignment.name == "IFS" && first == "read"
			}
			values = addValue(values, value)
			return assignable(assignment.name)
		})
		if !ok {
			return refused()
		}
		if len(command.words) == 0 {
			next = next.clone()
			next.vars[assignment.name] = values
		}
	}
	if len(command.words) == 0 {
		return next, next, output, true
	}

	success, any = state, state
	first := true
	ok = r.bindings(command.words, state, func(args []scriptArg) bool {
		if len(args) == 0 {
			return false
		}
		after, moved, produced, ok := r.invoke(args, state, input)
		if !ok {
			return false
		}
		if first {
			success, output = after, produced
		} else {
			success, output = join(success, after), output.both(produced)
		}
		if moved {
			any = join(any, after)
		} else {
			any = success
		}
		first = false
		return true
	})
	if !ok {
		return refused()
	}
	return success, any, output, true
}

// nameList describes a command whose output is a list of file names, which is
// what makes `… | xargs grep` as readable as the grep alone.
type nameList struct {
	ok bool
	// anchored names cannot begin with a dash: each starts with the folder
	// the search was given.
	anchored bool
}

func (n nameList) both(other nameList) nameList {
	return nameList{ok: n.ok && other.ok, anchored: n.anchored && other.anchored}
}

func texts(args []scriptArg) []string {
	out := make([]string, len(args))
	for i, arg := range args {
		out[i] = arg.text
	}
	return out
}

// invoke checks one simple command with its arguments expanded. moved reports
// a command that may fail and leave the state as it was, which is cd.
func (r *scriptReader) invoke(args []scriptArg, state scriptState, input nameList) (after scriptState, moved bool, output nameList, ok bool) {
	for depth := 0; depth < 4 && len(args) > 0; depth++ {
		word := args[0]
		if word.glob || word.split || word.brace || word.text == "" {
			return state, false, output, false
		}
		name := word.text
		if directory, base := filepath.Split(name); directory != "" {
			// The system's own copy, spelled in full.
			if directory != "/bin/" && directory != "/usr/bin/" && directory != "/sbin/" && directory != "/usr/sbin/" {
				return state, false, output, false
			}
			name = base
		}
		if name != "[" && name != "[[" && strings.ContainsAny(name, `\$*?[`+unknownMark+environmentMark) {
			return state, false, output, false
		}
		name = strings.ToLower(name)
		rest := args[1:]
		switch name {
		case "time", "command", "nice", "nohup", "timeout", "stdbuf":
			if name == "command" && len(rest) > 0 && (rest[0].text == "-v" || rest[0].text == "-V") {
				// `command -v go` asks where a program is; it runs nothing.
				r.ran(name)
				return state, false, output, true
			}
			r.ran(name)
			next, _, uncertain := wrapperTarget(name, texts(rest))
			if uncertain != "" || next < 0 || next >= len(rest) {
				return state, false, output, false
			}
			for _, arg := range rest[:next] {
				if arg.split || strings.ContainsAny(arg.text, unknownMark+environmentMark) {
					return state, false, output, false
				}
			}
			args = rest[next:]
			continue
		case "cd":
			after, ok := r.changeDirectory(rest, state)
			return after, true, output, ok
		case "read":
			after, ok := readVariables(rest, state)
			return after, false, output, ok
		case "set":
			return state, false, output, harmlessSet(texts(rest))
		case ":", "exit", "break", "continue", "return", "wait":
			for _, arg := range rest {
				if strings.Contains(arg.text, environmentMark) {
					return state, false, output, false
				}
			}
			return state, false, output, true
		}
		r.ran(name)
		output, ok = r.program(name, rest, state, input)
		return state, false, output, ok
	}
	return state, false, output, false
}

func (r *scriptReader) ran(name string) {
	if !contains(r.programs, name) {
		r.programs = append(r.programs, name)
	}
}

// harmlessSet accepts the options that change how errors are handled. `set`
// on its own prints every variable, and `set -a` exports what follows.
func harmlessSet(args []string) bool {
	if len(args) == 0 {
		return false
	}
	for i := 0; i < len(args); i++ {
		if (args[i] == "-o" || args[i] == "+o" || args[i] == "-eo" || args[i] == "-euo") && i+1 < len(args) && args[i+1] == "pipefail" {
			i++
			continue
		}
		if len(args[i]) < 2 || args[i][0] != '-' && args[i][0] != '+' || strings.Trim(args[i][1:], "eu") != "" {
			return false
		}
	}
	return true
}

func readVariables(args []scriptArg, state scriptState) (scriptState, bool) {
	next := state.clone()
	named := false
	for _, arg := range args {
		if arg.text == "-r" && !named {
			continue
		}
		if arg.split || arg.glob || !isVariableName(arg.text) || !assignable(arg.text) {
			return state, false
		}
		next.vars[arg.text] = []scriptValue{{text: unknownMark}, {}}
		named = true
	}
	return next, named
}

func (r *scriptReader) changeDirectory(args []scriptArg, state scriptState) (scriptState, bool) {
	for len(args) > 0 && (args[0].text == "-P" || args[0].text == "-L" || args[0].text == "--") {
		args = args[1:]
	}
	target := scriptArg{text: "~"}
	if len(args) > 1 {
		return state, false
	}
	if len(args) == 1 {
		target = args[0]
	}
	if target.text == "" || target.glob || target.split || target.brace || strings.HasPrefix(target.text, "-") ||
		strings.ContainsAny(target.text, unknownMark+environmentMark+`\`) {
		return state, false
	}
	next := state.clone()
	next.cwds = nil
	for _, cwd := range state.cwds {
		if cwd == "" && !filepath.IsAbs(target.text) && !strings.HasPrefix(target.text, "~") {
			// No workspace was given to the analysis. A plain relative folder
			// stays below wherever this is.
			if outsidePath(target.text) {
				return state, false
			}
			next.cwds = append(next.cwds, "")
			continue
		}
		path, known := physicalPath(target.text, cwd)
		if !known {
			return state, false
		}
		if !insidePath(r.workspace, path) {
			if r.reach == nil || secrets.Classify(filepath.Join(path, "x")) != "" {
				return state, false
			}
			r.reach.used = true
		}
		if !contains(next.cwds, path) {
			next.cwds = append(next.cwds, path)
		}
	}
	return next, true
}

// physicalPath resolves a path the way the system will: `..` leaves the folder
// a symlink points to, not the one that holds the link.
func physicalPath(path, cwd string) (string, bool) {
	if strings.HasPrefix(path, "~") {
		home, err := os.UserHomeDir()
		if err != nil || path != "~" && !strings.HasPrefix(path, "~/") {
			return "", false
		}
		path = home + path[1:]
	}
	at := cwd
	if filepath.IsAbs(path) {
		at = string(filepath.Separator)
	} else if cwd == "" {
		return "", false
	}
	for _, component := range strings.Split(filepath.ToSlash(path), "/") {
		switch component {
		case "", ".":
		case "..":
			if real, err := filepath.EvalSymlinks(at); err == nil {
				at = real
			}
			at = filepath.Dir(at)
		default:
			at = filepath.Join(at, component)
		}
	}
	return at, true
}

// insidePath reports a path that is the workspace or below it, by its text or
// after resolving symlinks in the folder that holds it: /tmp and /private/tmp
// are the same folder on macOS.
func insidePath(workspace, path string) bool {
	if workspace == "" {
		return false
	}
	if insideOrSame(workspace, path) {
		return true
	}
	for parent, rest := path, ""; ; {
		if real, err := filepath.EvalSymlinks(parent); err == nil {
			return insideOrSame(workspace, filepath.Join(real, rest))
		}
		up := filepath.Dir(parent)
		if up == parent {
			return false
		}
		rest = filepath.Join(filepath.Base(parent), rest)
		parent = up
	}
}

// program checks a program on the closed list.
func (r *scriptReader) program(name string, args []scriptArg, state scriptState, input nameList) (nameList, bool) {
	refused := nameList{}
	// The general analysis sees only the commands it can split out of the
	// text. One inside $(…) or a loop gets the same questions here, and a
	// rule written about `git log` still sees it.
	var seen Analysis
	inv := invocation{name: name, args: texts(args)}
	classifyNetwork(inv, &seen)
	classifyOperations(inv, &seen)
	if seen.NetworkCommand || len(seen.PublicationTargets) > 0 || len(seen.ConfirmReasons) > 0 {
		return refused, false
	}
	for _, operation := range seen.Operations {
		if !contains(r.operations, operation) {
			r.operations = append(r.operations, operation)
		}
	}
	if name == "xargs" {
		return refused, r.xargs(args, state, input)
	}
	check, known := readOnlyPrograms[name]
	if !known {
		return refused, versionProbes[name] && isVersionProbe(texts(args))
	}
	if opensNoFiles[name] {
		// Their arguments are text, but `echo $AWS_SECRET_ACCESS_KEY` prints
		// the environment as surely as printenv does.
		for _, arg := range args {
			if strings.Contains(arg.text, environmentMark) {
				return refused, false
			}
		}
		return refused, check == nil || check(texts(args))
	}
	if name == "test" || name == "[" || name == "[[" {
		return refused, r.test(name, args, state)
	}
	outside := false
	for _, cwd := range state.cwds {
		outside = outside || cwd != "" && !insidePath(r.workspace, cwd)
	}
	if outside && !namesOnly[name] && !printsContents[name] && !machineFacts[name] {
		// git, go and npm read configuration where they are started, and
		// that can name a program to run.
		return refused, false
	}
	if name == "find" {
		var ok bool
		if args, ok = r.findExec(args, state); !ok {
			return refused, false
		}
	}
	values := texts(args)
	scripts := scriptArguments(name, values)
	flagged := takesActingFlags(name)
	for i, arg := range args {
		if name == "awk" && i > 0 && scripts[i-1] {
			// awk takes everything after its program as names of files.
			flagged = false
		}
		if strings.Contains(arg.text, environmentMark) {
			return refused, false
		}
		if strings.Contains(arg.text, unknownMark) {
			// Only a pattern may be unknown, and only for a program whose
			// flags cannot do anything worse than fail.
			pattern := scripts[i] && !arg.split && (name == "grep" || name == "egrep" || name == "fgrep")
			value := name == "awk" && i > 0 && values[i-1] == "-v" && !arg.split && awkAssignment(arg.text)
			if !pattern && !value {
				return refused, false
			}
			continue
		}
		if arg.split && !arg.glob || flagged && (arg.lead || arg.split || arg.brace) || arg.brace && scripts[i] {
			return refused, false
		}
		if scripts[i] || !arg.glob && plainValue(name, values, i) {
			continue
		}
		if !r.pathAllowed(name, arg, state) {
			return refused, false
		}
	}
	if walksCurrentFolder(name, values, scripts) && !r.pathAllowed(name, scriptArg{text: "."}, state) {
		return refused, false
	}
	if check != nil && !check(values) {
		return refused, false
	}
	return r.producedNames(name, args, scripts, state, input), true
}

// takesActingFlags reports a program that some argument can make write, run or
// reveal something. A file name that turns out to look like a flag matters to
// these, and so does how many names a pattern matches: the second operand of
// uniq is a file it writes.
func takesActingFlags(name string) bool {
	return name != "tail" && readOnlyPrograms[name] != nil || machineFacts[name]
}

// plainValue marks arguments that are never a path for the program given: a
// delimiter, a format, a character set.
func plainValue(name string, args []string, i int) bool {
	previous := ""
	if i > 0 {
		previous = args[i-1]
	}
	if machineFacts[name] {
		return true
	}
	switch name {
	case "tr":
		return true
	case "cut":
		return oneOf(previous, "-d", "-f", "-c", "-b") || len(args[i]) > 1 && args[i][0] == '-' && strings.ContainsRune("dfcb", rune(args[i][1]))
	case "sort":
		return oneOf(previous, "-t", "-k") || strings.HasPrefix(args[i], "-t") || strings.HasPrefix(args[i], "-k")
	case "awk":
		return previous == "-F" || strings.HasPrefix(args[i], "-F") || previous == "-v" && awkAssignment(args[i])
	case "paste", "column":
		return oneOf(previous, "-d", "-s") && !strings.Contains(args[i], "/") || strings.HasPrefix(args[i], "-d") || strings.HasPrefix(args[i], "-s")
	case "stat":
		return oneOf(previous, "-f", "-c", "-t") && strings.Contains(args[i], "%")
	}
	return false
}

// awkAssignment reports name=value where the name is an ordinary variable.
// ARGV and the like decide which files awk opens.
func awkAssignment(text string) bool {
	name, _, found := strings.Cut(text, "=")
	return found && isVariableName(name) && !strings.HasPrefix(name, "ARG") && name != "ENVIRON" && name != "PROCINFO"
}

// walksCurrentFolder reports a search that reads the files below the current
// folder without naming it.
func walksCurrentFolder(name string, args []string, scripts map[int]bool) bool {
	switch name {
	case "rg", "ag":
		return true
	case "grep", "egrep", "fgrep":
		for i, arg := range args {
			if !scripts[i] && (strings.HasPrefix(arg, "--rec") || strings.HasPrefix(arg, "--deref") || strings.HasPrefix(arg, "--dir") ||
				strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "--") && strings.ContainsAny(arg, "rRd")) {
				return true
			}
		}
	}
	return false
}

// pathAllowed reports whether a program may be given this argument. Arguments
// that are not paths pass: resolved against the current folder they name
// nothing that matters.
func (r *scriptReader) pathAllowed(name string, arg scriptArg, state scriptState) bool {
	// Text nobody knows is not a path nobody minds, and a shell puts the name
	// of a file it cannot open in its error message.
	if strings.ContainsAny(arg.text, `\`+unknownMark+environmentMark) {
		return false
	}
	for _, piece := range strings.FieldsFunc(arg.text, func(c rune) bool { return c == '=' || c == '{' || c == '}' || c == ',' || c == ':' }) {
		if strings.HasPrefix(piece, "-") {
			// A value attached to a short flag: -f/etc/passwd, -I../x.
			at := strings.IndexAny(piece, "/~.")
			if at < 0 {
				continue
			}
			piece = piece[at:]
		}
		if piece == "/dev/null" || piece == "/dev/stdin" {
			continue
		}
		for _, cwd := range state.cwds {
			if cwd == "" && !outsidePath(piece) {
				continue
			}
			path, known := physicalPath(piece, cwd)
			if !known {
				return false
			}
			if label := secrets.Classify(path); label != "" && r.credentials != nil {
				r.credentials.credential(label + ": " + piece)
			}
			if insidePath(r.workspace, path) {
				continue
			}
			if !r.reach.permits(name, path, arg.glob || strings.ContainsAny(piece, "*?[")) {
				return false
			}
		}
	}
	return true
}

// permits reports whether a session with reach may read this path outside its
// workspace with the program given. Credential stores are refused by name,
// and so is a folder that holds one when the program prints what it finds.
func (r *reach) permits(name, path string, glob bool) bool {
	if r == nil || !(namesOnly[name] || printsContents[name]) || secrets.Classify(path) != "" {
		return false
	}
	if !namesOnly[name] {
		if !glob {
			if secrets.Encloses(path) != "" {
				return false
			}
		} else if !globNamesNoSecret(path) {
			return false
		}
	}
	r.used = true
	return true
}

// globNamesNoSecret reads the folder to see what a pattern would match. Only
// the last component may be a pattern, and the folder must not hold a
// credential store anywhere below it.
func globNamesNoSecret(path string) bool {
	folder, pattern := filepath.Split(path)
	if strings.ContainsAny(folder, "*?[") || secrets.Encloses(folder) != "" || secrets.Classify(filepath.Join(folder, "x")) != "" {
		return false
	}
	directory, err := os.Open(folder)
	if err != nil {
		// Nothing there to match: the program is given the pattern itself.
		return os.IsNotExist(err)
	}
	defer directory.Close()
	names, _ := directory.Readdirnames(maxGlobFiles + 1)
	if len(names) > maxGlobFiles {
		return false
	}
	for _, name := range names {
		if matched, err := filepath.Match(pattern, name); err != nil {
			return false
		} else if matched && secrets.Classify(filepath.Join(folder, name)) != "" {
			return false
		}
	}
	return true
}

// test checks a condition. It reveals whether a path exists and whether two
// strings are equal, so an environment variable may appear in it.
func (r *scriptReader) test(name string, args []scriptArg, state scriptState) bool {
	if name == "[[" {
		// Unlike [, it evaluates its operands as arithmetic, and arithmetic
		// can contain a command.
		if len(args) == 0 || args[len(args)-1].text != "]]" {
			return false
		}
		for _, arg := range args {
			if oneOf(arg.text, "-eq", "-ne", "-lt", "-le", "-gt", "-ge", "-v") || strings.ContainsAny(arg.text, "`[") {
				return false
			}
		}
	}
	for _, arg := range args {
		if strings.Contains(arg.text, environmentMark) {
			// A malformed condition is an error that quotes its operands, so
			// the condition has to be one that cannot be malformed.
			if arg.split && name != "[[" || !comparesText(name, texts(args)) {
				return false
			}
			continue
		}
		if strings.Contains(arg.text, unknownMark) || arg.text == "" {
			continue
		}
		if !strings.Contains(arg.text, `\`) && !r.pathAllowed("test", arg, state) {
			return false
		}
	}
	return true
}

// comparesText reports a condition that asks only whether text is empty or the
// same as other text.
func comparesText(name string, args []string) bool {
	if name == "[" || name == "[[" {
		closing := map[string]string{"[": "]", "[[": "]]"}[name]
		if len(args) == 0 || args[len(args)-1] != closing {
			return false
		}
		args = args[:len(args)-1]
	}
	if len(args) == 4 && args[0] == "!" {
		args = args[1:]
	}
	switch len(args) {
	case 2:
		return args[0] == "-n" || args[0] == "-z"
	case 3:
		return args[1] == "=" || args[1] == "!=" || args[1] == "==" && name == "[["
	}
	return false
}

// placeholders stand for file names a search will produce: more than one, so
// that a program taking an output file as its second operand is refused.
var placeholders = []scriptArg{{text: "./x"}, {text: "./y"}}

// nested checks the command that find -exec or xargs runs on each name.
func (r *scriptReader) nested(args []scriptArg, state scriptState, anchored bool) bool {
	if len(args) == 0 || args[0].glob || args[0].split || args[0].brace {
		return false
	}
	name := args[0].text
	if !namesOnly[name] && !printsContents[name] && !opensNoFiles[name] || name == "find" || name == "fd" || !anchored && takesActingFlags(name) {
		return false
	}
	r.ran(name)
	_, ok := r.program(name, args[1:], state, nameList{})
	return ok
}

func replaceIn(args []scriptArg, token, value string) []scriptArg {
	out := append([]scriptArg(nil), args...)
	for i := range out {
		out[i].text = strings.ReplaceAll(out[i].text, token, value)
	}
	return out
}

// findExec checks each -exec clause and returns the arguments without them.
func (r *scriptReader) findExec(args []scriptArg, state scriptState) ([]scriptArg, bool) {
	var kept []scriptArg
	for i := 0; i < len(args); i++ {
		if args[i].text != "-exec" {
			kept = append(kept, args[i])
			continue
		}
		end := i + 1
		for end < len(args) && args[end].text != ";" && !(args[end].text == "+" && args[end-1].text == "{}") {
			end++
		}
		if end >= len(args) || !r.searchRoots(args, state) {
			return nil, false
		}
		clause := args[i+1 : end]
		if args[end].text == "+" {
			clause = append(append([]scriptArg(nil), clause[:len(clause)-1]...), placeholders...)
		}
		if !r.nested(replaceIn(clause, "{}", "./x"), state, true) {
			return nil, false
		}
		i = end
	}
	return kept, true
}

// searchRoots reports whether everything below the folders find was given may
// be printed, not only named.
func (r *scriptReader) searchRoots(args []scriptArg, state scriptState) bool {
	named := false
	for _, arg := range args {
		if strings.HasPrefix(arg.text, "-") || arg.text == "(" || arg.text == "!" {
			break
		}
		named = true
		if arg.lead || arg.split || arg.brace || !r.pathAllowed("cat", arg, state) {
			return false
		}
	}
	return named || r.pathAllowed("cat", scriptArg{text: "."}, state)
}

func (r *scriptReader) xargs(args []scriptArg, state scriptState, input nameList) bool {
	if !input.ok {
		return false
	}
	replace := ""
	i := 0
	for ; i < len(args) && strings.HasPrefix(args[i].text, "-"); i++ {
		switch flag := args[i].text; {
		case oneOf(flag, "-0", "-r", "-t", "--null", "--no-run-if-empty"):
		case oneOf(flag, "-n", "-P", "-L"):
			i++
		case len(flag) > 2 && strings.ContainsRune("nPL", rune(flag[1])) && strings.Trim(flag[2:], "0123456789") == "":
		case flag == "-I" && i+1 < len(args):
			i++
			replace = args[i].text
		case strings.HasPrefix(flag, "-I"):
			replace = flag[2:]
		default:
			return false
		}
	}
	if i >= len(args) {
		return false
	}
	command := append([]scriptArg(nil), args[i:]...)
	if replace != "" {
		command = replaceIn(command, replace, "./x")
	} else {
		command = append(command, placeholders...)
	}
	return r.nested(command, state, input.anchored)
}

// producedNames reports whether a command's output is a list of files this
// session may also print the contents of.
func (r *scriptReader) producedNames(name string, args []scriptArg, scripts map[int]bool, state scriptState, input nameList) nameList {
	here := func() bool { return r.pathAllowed("cat", scriptArg{text: "."}, state) }
	values := texts(args)
	operands := 0
	for i, arg := range args {
		if !scripts[i] && !strings.HasPrefix(arg.text, "-") {
			operands++
		}
	}
	switch name {
	case "find":
		if hasPrefixAny(values, "-printf", "-ls") {
			return nameList{}
		}
		return nameList{ok: r.searchRoots(args, state), anchored: true}
	case "ls":
		if hasPrefixAny(values, "-l", "--") {
			return nameList{}
		}
		for _, arg := range args {
			if !strings.HasPrefix(arg.text, "-") && !r.pathAllowed("cat", arg, state) {
				return nameList{}
			}
		}
		return nameList{ok: here()}
	case "fd":
		return nameList{ok: here() && operands <= 1}
	case "git":
		verb, _ := subcommand(values)
		return nameList{ok: verb == "ls-files" || hasAny(values, "--name-only")}
	case "rg", "ag", "grep", "egrep", "fgrep":
		if hasAny(values, "-l", "-L", "--files", "--files-with-matches", "--files-without-match", "-rl", "-rL", "-lr", "-ril", "-rli", "-rln", "-rnl") {
			return nameList{ok: here()}
		}
		if operands == 0 && !hasPrefixAny(values, "-o", "-n", "-c", "-r", "-R", "--only", "--count", "--line") {
			return input
		}
	case "head", "tail", "sort":
		if len(args) <= 1 || name != "sort" && len(args) == 2 && args[0].text == "-n" {
			for _, arg := range args {
				if !strings.HasPrefix(arg.text, "-") && strings.Trim(arg.text, "0123456789") != "" {
					return nameList{}
				}
			}
			return input
		}
	case "uniq":
		if len(args) == 0 {
			return input
		}
	case "tr":
		if len(args) == 2 && args[0].text == `\n` && (args[1].text == `\0` || args[1].text == `\000`) {
			return input
		}
	}
	return nameList{}
}
