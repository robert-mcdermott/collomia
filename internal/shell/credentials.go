package shell

import (
	"strings"

	"github.com/robert-mcdermott/collomia/internal/secrets"
)

// classifyInlineCodeCredentials reads credential-store names out of code
// passed to a non-shell interpreter, as in
// `python3 -c "print(open('~/.aws/credentials').read())"`.
//
// A shell payload is re-analyzed as a command, which finds these on its own.
// Python, Node, Perl and Ruby source is not a command line, so the argument
// classifier sees one long token and matches nothing. The code is cut into
// the words a path could be written as and each is classified.
//
// Like the rest of this analysis it reads what the text names. Code that
// builds a path at run time is not caught here, any more than a script file
// that does the same.
func classifyInlineCodeCredentials(inv invocation, cwd string, a *Analysis) {
	for i, arg := range inv.args {
		switch arg {
		case "-c", "-e", "-E":
		default:
			continue
		}
		if i+1 >= len(inv.args) {
			return
		}
		words := strings.FieldsFunc(inv.args[i+1], func(r rune) bool {
			switch r {
			case ' ', '\t', '\n', '\r', '\'', '"', '`', '(', ')', '[', ']', '{', '}', ',', ';', '=', '<', '>', '|', '&', '+':
				return true
			}
			return false
		})
		for _, word := range words {
			// A bare identifier is not a path, and classifying every one
			// against the working directory would match a variable named
			// after a file.
			if !strings.ContainsAny(word, `/\.~`) {
				continue
			}
			if label := secrets.ClassifyArgument(word, cwd); label != "" {
				a.credential(label + ": " + word)
			}
		}
		return
	}
}

// classifyCredentialTargets records every argument that names a well-known
// credential store, so the permission layer can decide what an action reaching
// one is allowed to do.
//
// This runs for every command rather than for a table of "reading" commands.
// The set of programs that can read a file is effectively every program, and a
// table would turn each omission into a silent bypass — `awk`, `xxd`, `busybox
// cat`, or a build script all read a file just as well as `cat` does.
//
// The analysis stays textual, so it describes what the command names, never
// what it will open. A command that hides its target behind a variable or a
// substitution is reported as uninspectable. That is no longer a guarantee of
// a prompt (autopilot may let the sandbox stand in), which is why the nested
// and inline-code classifiers read as much out of such a command as they can.
func classifyCredentialTargets(inv invocation, cwd string, a *Analysis) {
	for _, arg := range inv.args {
		if label := secrets.ClassifyArgument(arg, cwd); label != "" {
			a.credential(label + ": " + arg)
		}
	}
}
