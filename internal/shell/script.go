package shell

import (
	"errors"
	"strings"
)

// This file parses the subset of the POSIX shell language that the read-only
// classification can follow: simple commands with quoting and redirections,
// pipelines, and/or lists, groups, for, while, until and if, variables,
// arithmetic, and command substitution.
//
// The parser accepts only what it understands completely. A here-document, a
// function definition, case, a backquote, an unusual parameter expansion: each
// is an error, and an error means the command is not read-only. That is the
// whole safety argument for having a second reader of shell text next to
// split(), which has to say something about every command and so guesses.

var errNotFollowed = errors.New("a construct the read-only analysis does not follow")

const (
	scriptMaxBytes = 16 << 10
	scriptMaxDepth = 12
)

type partKind int

const (
	// partText is literal text. Unquoted text can still hold glob characters.
	partText partKind = iota
	// partVar is $name or ${name}. text is the name.
	partVar
	// partDerived is ${name%x}, ${name#x}, ${#name}: made from name, with a
	// value nothing here works out. text is the name.
	partDerived
	// partCommand is $(…). body is what runs.
	partCommand
	// partArithmetic is $((…)). text is the expression.
	partArithmetic
)

type scriptPart struct {
	kind   partKind
	text   string
	quoted bool
	body   scriptList
	// fallback is the word in ${name:-word}, when hasFallback is set.
	fallback    string
	hasFallback bool
}

type scriptWord []scriptPart

// literal returns a word's text when no part of it is quoted or expanded,
// which is when the shell would see a reserved word.
func (w scriptWord) literal() (string, bool) {
	if len(w) != 1 || w[0].kind != partText || w[0].quoted {
		return "", false
	}
	return w[0].text, true
}

type scriptAssignment struct {
	name  string
	value scriptWord
}

type scriptRedirect struct {
	input  bool
	target scriptWord
}

type commandKind int

const (
	simpleCommand commandKind = iota
	groupCommand
	forCommand
	loopCommand
	ifCommand
)

type scriptCommand struct {
	kind        commandKind
	assignments []scriptAssignment
	words       []scriptWord
	redirects   []scriptRedirect
	// name and words are the variable and the items of a for loop.
	name string
	// conditions and bodies pair up for if and for while; a trailing body
	// with no condition is else. A for loop and a group have one body.
	conditions []scriptList
	bodies     []scriptList
}

type scriptPipeline []scriptCommand

type scriptItem struct {
	// operator is what joined this pipeline to the one before: "&&", "||", or
	// "" for the start of a new and/or list.
	operator string
	pipeline scriptPipeline
}

type scriptList []scriptItem

type scriptParser struct {
	text  []rune
	at    int
	depth int
}

func parseScript(command string) (scriptList, error) {
	if len(command) > scriptMaxBytes || strings.ContainsAny(command, "\x00\x01\r") {
		return nil, errNotFollowed
	}
	p := &scriptParser{text: []rune(command)}
	list, err := p.list()
	if err != nil {
		return nil, err
	}
	if p.at < len(p.text) {
		// A stray ) or a reserved word with nothing to close.
		return nil, errNotFollowed
	}
	return list, nil
}

func (p *scriptParser) peek() rune {
	if p.at < len(p.text) {
		return p.text[p.at]
	}
	return 0
}

func (p *scriptParser) next() rune {
	if p.at+1 < len(p.text) {
		return p.text[p.at+1]
	}
	return 0
}

// blanks skips spaces, line continuations and comments, but not newlines.
func (p *scriptParser) blanks() {
	for p.at < len(p.text) {
		switch c := p.text[p.at]; {
		case c == ' ' || c == '\t':
			p.at++
		case c == '\\' && p.next() == '\n':
			p.at += 2
		case c == '#' && (p.at == 0 || strings.ContainsRune(" \t\n;|&()", p.text[p.at-1])):
			for p.at < len(p.text) && p.text[p.at] != '\n' {
				p.at++
			}
		default:
			return
		}
	}
}

func (p *scriptParser) newlines() {
	for p.blanks(); p.peek() == '\n'; p.blanks() {
		p.at++
	}
}

// reserved reports the reserved word at the current position without
// consuming it.
func (p *scriptParser) reserved() string {
	end := p.at
	for end < len(p.text) && !strings.ContainsRune(" \t\n;|&()<>", p.text[end]) {
		end++
	}
	switch word := string(p.text[p.at:end]); word {
	case "if", "then", "elif", "else", "fi", "for", "while", "until", "do", "done", "case", "esac", "function", "select", "{", "}", "!":
		return word
	}
	return ""
}

func (p *scriptParser) expect(word string) error {
	p.newlines()
	if p.reserved() != word {
		return errNotFollowed
	}
	p.at += len(word)
	return nil
}

// list parses and/or lists up to a closing token, which it leaves in place.
func (p *scriptParser) list() (scriptList, error) {
	if p.depth++; p.depth > scriptMaxDepth {
		return nil, errNotFollowed
	}
	defer func() { p.depth-- }()
	var list scriptList
	operator := ""
	for {
		p.newlines()
		if p.at >= len(p.text) || p.peek() == ')' {
			break
		}
		switch p.reserved() {
		case "then", "elif", "else", "fi", "do", "done", "}":
			if operator != "" {
				return nil, errNotFollowed
			}
			return list, nil
		}
		pipeline, err := p.pipeline()
		if err != nil {
			return nil, err
		}
		list = append(list, scriptItem{operator: operator, pipeline: pipeline})
		operator = ""
		p.blanks()
		switch p.peek() {
		case '&':
			p.at++
			if p.peek() == '&' {
				p.at++
				operator = "&&"
			}
		case '|':
			if p.next() != '|' {
				return nil, errNotFollowed
			}
			p.at += 2
			operator = "||"
		case ';':
			p.at++
			if p.peek() == ';' {
				return nil, errNotFollowed
			}
		case '\n', ')', 0:
		default:
			// Two commands with nothing between them, such as `} ls`.
			return nil, errNotFollowed
		}
	}
	if operator != "" {
		return nil, errNotFollowed
	}
	return list, nil
}

func (p *scriptParser) pipeline() (scriptPipeline, error) {
	p.blanks()
	if p.reserved() == "!" {
		p.at++
		p.blanks()
	}
	var pipeline scriptPipeline
	for {
		command, err := p.command()
		if err != nil {
			return nil, err
		}
		pipeline = append(pipeline, command)
		p.blanks()
		if p.peek() != '|' || p.next() == '|' {
			return pipeline, nil
		}
		if p.next() == '&' {
			return nil, errNotFollowed
		}
		p.at++
		p.newlines()
	}
}

func (p *scriptParser) command() (scriptCommand, error) {
	p.blanks()
	var command scriptCommand
	if p.peek() == '(' {
		p.at++
		body, err := p.list()
		if err != nil || p.peek() != ')' || len(body) == 0 {
			return command, errNotFollowed
		}
		p.at++
		command = scriptCommand{kind: groupCommand, bodies: []scriptList{body}}
		return p.trailingRedirects(command)
	}
	switch word := p.reserved(); word {
	case "":
		return p.simple()
	case "{":
		p.at++
		body, err := p.list()
		if err != nil || len(body) == 0 {
			return command, errNotFollowed
		}
		command = scriptCommand{kind: groupCommand, bodies: []scriptList{body}}
		if err := p.expect("}"); err != nil {
			return command, err
		}
	case "for":
		p.at += len(word)
		p.blanks()
		name, err := p.word()
		if err != nil {
			return command, err
		}
		variable, plain := name.literal()
		if !plain || !isVariableName(variable) {
			return command, errNotFollowed
		}
		command = scriptCommand{kind: forCommand, name: variable}
		p.newlines()
		if string(p.text[p.at:min(p.at+2, len(p.text))]) != "in" {
			return command, errNotFollowed
		}
		p.at += 2
		for {
			p.blanks()
			if c := p.peek(); c == ';' || c == '\n' {
				p.at++
				break
			}
			item, err := p.word()
			if err != nil {
				return command, err
			}
			if len(item) == 0 {
				return command, errNotFollowed
			}
			command.words = append(command.words, item)
		}
		body, err := p.doBody()
		if err != nil {
			return command, err
		}
		command.bodies = []scriptList{body}
	case "while", "until":
		p.at += len(word)
		condition, err := p.list()
		if err != nil || len(condition) == 0 {
			return command, errNotFollowed
		}
		body, err := p.doBody()
		if err != nil {
			return command, err
		}
		command = scriptCommand{kind: loopCommand, conditions: []scriptList{condition}, bodies: []scriptList{body}}
	case "if":
		command.kind = ifCommand
		for {
			p.at += len(word)
			condition, err := p.list()
			if err != nil || len(condition) == 0 {
				return command, errNotFollowed
			}
			if err := p.expect("then"); err != nil {
				return command, err
			}
			body, err := p.list()
			if err != nil || len(body) == 0 {
				return command, errNotFollowed
			}
			command.conditions = append(command.conditions, condition)
			command.bodies = append(command.bodies, body)
			p.newlines()
			if word = p.reserved(); word == "elif" {
				continue
			}
			if word == "else" {
				p.at += len(word)
				body, err := p.list()
				if err != nil || len(body) == 0 {
					return command, errNotFollowed
				}
				command.bodies = append(command.bodies, body)
			}
			if err := p.expect("fi"); err != nil {
				return command, err
			}
			break
		}
	default:
		return command, errNotFollowed
	}
	return p.trailingRedirects(command)
}

func (p *scriptParser) doBody() (scriptList, error) {
	if err := p.expect("do"); err != nil {
		return nil, err
	}
	body, err := p.list()
	if err != nil || len(body) == 0 {
		return nil, errNotFollowed
	}
	return body, p.expect("done")
}

func (p *scriptParser) trailingRedirects(command scriptCommand) (scriptCommand, error) {
	for {
		p.blanks()
		redirect, found, err := p.redirect()
		if err != nil {
			return command, err
		}
		if !found {
			return command, nil
		}
		if redirect != nil {
			command.redirects = append(command.redirects, *redirect)
		}
	}
}

func (p *scriptParser) simple() (scriptCommand, error) {
	command := scriptCommand{kind: simpleCommand}
	for {
		p.blanks()
		redirect, found, err := p.redirect()
		if err != nil {
			return command, err
		}
		if found {
			if redirect != nil {
				command.redirects = append(command.redirects, *redirect)
			}
			continue
		}
		if c := p.peek(); c == 0 || strings.ContainsRune("\n;|&)", c) {
			break
		} else if c == '(' {
			// A function definition, or an extended glob.
			return command, errNotFollowed
		}
		word, err := p.word()
		if err != nil {
			return command, err
		}
		if len(word) == 0 {
			// Only a line continuation; nothing was written.
			continue
		}
		if len(command.words) == 0 {
			if name, value, ok := splitAssignment(word); ok {
				command.assignments = append(command.assignments, scriptAssignment{name: name, value: value})
				continue
			}
		}
		command.words = append(command.words, word)
	}
	if len(command.words) == 0 && len(command.assignments) == 0 {
		return command, errNotFollowed
	}
	return command, nil
}

// splitAssignment recognizes name=value, where the name and the equals sign
// are unquoted text.
func splitAssignment(word scriptWord) (string, scriptWord, bool) {
	if word[0].kind != partText || word[0].quoted {
		return "", nil, false
	}
	name, rest, found := strings.Cut(word[0].text, "=")
	if !found || !isVariableName(name) {
		return "", nil, false
	}
	value := append(scriptWord(nil), word[1:]...)
	if rest != "" {
		value = append(scriptWord{{kind: partText, text: rest}}, value...)
	}
	return name, value, true
}

// redirect parses one redirection. A redirection that only duplicates or
// closes a descriptor is found but returned as nil: it has no target.
func (p *scriptParser) redirect() (*scriptRedirect, bool, error) {
	start := p.at
	if p.peek() == '&' && p.next() == '>' {
		// bash's both-streams form. A POSIX shell reads it as `&` and `>`,
		// and the file is truncated either way.
		p.at++
	}
	for p.peek() >= '0' && p.peek() <= '9' {
		p.at++
	}
	operator := p.peek()
	if operator != '<' && operator != '>' {
		p.at = start
		return nil, false, nil
	}
	p.at++
	if operator == '<' && strings.ContainsRune("<(>&", p.peek()) && p.peek() != 0 {
		return nil, true, errNotFollowed
	}
	if operator == '>' {
		switch p.peek() {
		case '>', '|':
			p.at++
		case '(':
			return nil, true, errNotFollowed
		case '&':
			p.at++
			digits := p.at
			for p.peek() >= '0' && p.peek() <= '9' || p.peek() == '-' {
				p.at++
			}
			if c := p.peek(); p.at == digits || c != 0 && !strings.ContainsRune(" \t\n;|&)", c) {
				return nil, true, errNotFollowed
			}
			return nil, true, nil
		}
	}
	p.blanks()
	target, err := p.word()
	if err != nil || len(target) == 0 {
		return nil, true, errNotFollowed
	}
	return &scriptRedirect{input: operator == '<', target: target}, true, nil
}

// word parses one shell word. An empty result means there was no word here.
func (p *scriptParser) word() (scriptWord, error) {
	var word scriptWord
	add := func(text string, quoted bool) {
		if last := len(word) - 1; last >= 0 && word[last].kind == partText && word[last].quoted == quoted {
			word[last].text += text
			return
		}
		word = append(word, scriptPart{kind: partText, text: text, quoted: quoted})
	}
	for p.at < len(p.text) {
		c := p.text[p.at]
		switch {
		case strings.ContainsRune(" \t\n;|&()<>", c):
			return word, nil
		case c == '`':
			return nil, errNotFollowed
		case c == '\'':
			end := p.at + 1
			for end < len(p.text) && p.text[end] != '\'' {
				end++
			}
			if end >= len(p.text) {
				return nil, errNotFollowed
			}
			add(string(p.text[p.at+1:end]), true)
			p.at = end + 1
		case c == '\\':
			switch p.next() {
			case 0:
				return nil, errNotFollowed
			case '\n':
			default:
				add(string(p.next()), true)
			}
			p.at += 2
		case c == '"':
			p.at++
			add("", true)
			for {
				if p.at >= len(p.text) {
					return nil, errNotFollowed
				}
				c := p.text[p.at]
				if c == '"' {
					p.at++
					break
				}
				switch {
				case c == '`':
					return nil, errNotFollowed
				case c == '\\' && p.next() != 0 && strings.ContainsRune("$`\"\\\n", p.next()):
					if p.next() != '\n' {
						add(string(p.next()), true)
					}
					p.at += 2
				case c == '$':
					part, err := p.dollar(true)
					if err != nil {
						return nil, err
					}
					if part.kind == partText {
						add(part.text, true)
					} else {
						word = append(word, part)
					}
				default:
					add(string(c), true)
					p.at++
				}
			}
		case c == '$':
			part, err := p.dollar(false)
			if err != nil {
				return nil, err
			}
			if part.kind == partText {
				add(part.text, true)
			} else {
				word = append(word, part)
			}
		default:
			add(string(c), false)
			p.at++
		}
	}
	return word, nil
}

// dollar parses an expansion. A $ that starts none is literal text.
func (p *scriptParser) dollar(quoted bool) (scriptPart, error) {
	fail := scriptPart{}
	p.at++
	switch c := p.peek(); {
	case c == '?' || c == '#':
		p.at++
		return scriptPart{kind: partVar, text: string(c), quoted: quoted}, nil
	case isNameRune(c, true):
		start := p.at
		for isNameRune(p.peek(), p.at == start) {
			p.at++
		}
		return scriptPart{kind: partVar, text: string(p.text[start:p.at]), quoted: quoted}, nil
	case c == '(' && p.next() == '(':
		p.at += 2
		start, depth := p.at, 0
		for ; p.at < len(p.text); p.at++ {
			switch p.text[p.at] {
			case '(':
				depth++
				continue
			case ')':
				if depth > 0 {
					depth--
					continue
				}
				if p.next() != ')' {
					return fail, errNotFollowed
				}
				part := scriptPart{kind: partArithmetic, text: string(p.text[start:p.at]), quoted: quoted}
				p.at += 2
				return part, nil
			}
		}
		return fail, errNotFollowed
	case c == '(':
		p.at++
		body, err := p.list()
		if err != nil || len(body) == 0 || p.peek() != ')' {
			return fail, errNotFollowed
		}
		p.at++
		return scriptPart{kind: partCommand, body: body, quoted: quoted}, nil
	case c == '{':
		return p.braces(quoted)
	case c == '\'' && !quoted:
		return fail, errNotFollowed
	case c == '"' && !quoted:
		return fail, errNotFollowed
	case c == '@' || c == '*' || c == '!' || c == '$' || c == '-' || c >= '0' && c <= '9':
		return fail, errNotFollowed
	}
	return scriptPart{kind: partText, text: "$", quoted: true}, nil
}

// braces parses ${…}. The forms followed are the plain one, a fixed default,
// and the ones that trim or measure a value.
func (p *scriptParser) braces(quoted bool) (scriptPart, error) {
	end := p.at + 1
	for end < len(p.text) && p.text[end] != '}' {
		if strings.ContainsRune("$`'\"\\{\n", p.text[end]) {
			return scriptPart{}, errNotFollowed
		}
		end++
	}
	if end >= len(p.text) {
		return scriptPart{}, errNotFollowed
	}
	body := string(p.text[p.at+1 : end])
	p.at = end + 1
	if length, found := strings.CutPrefix(body, "#"); found && isVariableName(length) {
		return scriptPart{kind: partDerived, text: length, quoted: quoted}, nil
	}
	if body == "PIPESTATUS[0]" {
		return scriptPart{kind: partVar, text: "?", quoted: quoted}, nil
	}
	stop := 0
	for stop < len(body) && isNameRune(rune(body[stop]), stop == 0) {
		stop++
	}
	name, rest := body[:stop], body[stop:]
	if !isVariableName(name) {
		return scriptPart{}, errNotFollowed
	}
	if rest == "" {
		return scriptPart{kind: partVar, text: name, quoted: quoted}, nil
	}
	if fallback, found := strings.CutPrefix(rest, ":-"); found {
		return scriptPart{kind: partVar, text: name, quoted: quoted, fallback: fallback, hasFallback: true}, nil
	}
	if fallback, found := strings.CutPrefix(rest, "-"); found {
		return scriptPart{kind: partVar, text: name, quoted: quoted, fallback: fallback, hasFallback: true}, nil
	}
	if rest[0] == '%' || rest[0] == '#' {
		return scriptPart{kind: partDerived, text: name, quoted: quoted}, nil
	}
	return scriptPart{}, errNotFollowed
}

func isNameRune(c rune, first bool) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || !first && c >= '0' && c <= '9'
}

func isVariableName(name string) bool {
	for i, c := range name {
		if !isNameRune(c, i == 0) {
			return false
		}
	}
	return name != ""
}
