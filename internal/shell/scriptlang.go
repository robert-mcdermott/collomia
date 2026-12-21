package shell

import "strings"

// awkOnlyPrints reports whether an awk program only computes and prints. It
// reads the program's tokens, so `$3 > 5` is a comparison, `print > "f"` is a
// file, and a word inside a string or a pattern is only a word.
func awkOnlyPrints(program string) bool {
	// printing is set from a print or printf to the end of its statement,
	// where > and | write to a file or a command.
	printing := false
	// operand is set after something a / would divide.
	operand := false
	for i := 0; i < len(program); {
		c := program[i]
		switch {
		case c == ' ' || c == '\t' || c == '\r':
			i++
			continue
		case c == '\\' && i+1 < len(program) && program[i+1] == '\n':
			i += 2
			continue
		case c == '#':
			for i < len(program) && program[i] != '\n' {
				i++
			}
			continue
		case c == '\n' || c == ';' || c == '{' || c == '}':
			printing, operand = false, false
			i++
		case c == '"' || c == '/' && !operand:
			end, inClass := i+1, false
			for end < len(program) && (program[end] != c || inClass) {
				switch {
				case program[end] == '\\':
					end++
				case program[end] == '\n':
					return false
				case c == '/' && program[end] == '[':
					// A slash inside brackets does not end the pattern in some
					// versions of awk and does in others.
					return false
				}
				end++
			}
			if end >= len(program) {
				return false
			}
			i, operand = end+1, true
		case isNameRune(rune(c), true):
			end := i
			for end < len(program) && isNameRune(rune(program[end]), false) {
				end++
			}
			switch word := program[i:end]; word {
			case "print", "printf":
				printing, operand = true, false
			case "system", "getline", "close", "fflush", "ENVIRON", "PROCINFO", "SYMTAB", "FUNCTAB", "ARGV", "ARGC", "ARGIND":
				return false
			case "in", "if", "else", "while", "for", "do", "return", "delete", "exit", "BEGIN", "END", "function", "func":
				operand = false
			default:
				operand = true
			}
			i = end
		case c >= '0' && c <= '9':
			i, operand = i+1, true
		case c == ')' || c == ']' || c == '$':
			i, operand = i+1, c != '$'
		case c == '@':
			return false
		case c == '|':
			if i+1 >= len(program) || program[i+1] != '|' {
				return false
			}
			i, operand = i+2, false
		case c == '>':
			if printing {
				return false
			}
			i, operand = i+1, false
		case (c == '+' || c == '-') && i+1 < len(program) && program[i+1] == c:
			// After x++ a slash divides and after a bare ++ it cannot follow
			// at all, so what stood before decides.
			i += 2
		default:
			i, operand = i+1, false
		}
	}
	return true
}

// sedOnlyPrints reports whether a sed program only selects, changes and
// prints lines. The commands that read or write a file or run a program (r,
// R, w, W, e and the w and e flags of s) are refused, and so is anything
// whose spelling differs between versions of sed.
func sedOnlyPrints(program string) bool {
	i, depth := 0, 0
	at := func() byte {
		if i < len(program) {
			return program[i]
		}
		return 0
	}
	// delimited skips to the end of text closed by delimiter.
	delimited := func(delimiter byte) bool {
		for ; i < len(program); i++ {
			switch program[i] {
			case '\\':
				i++
			case '[':
				// The delimiter may appear inside brackets, read differently
				// by different versions. Only the plain case is followed.
				end := strings.IndexByte(program[i+1:], ']')
				if end >= 0 && strings.IndexByte(program[i+1:i+1+end], delimiter) >= 0 {
					return false
				}
			case '\n':
				return false
			case delimiter:
				i++
				return true
			}
		}
		return false
	}
	address := func() bool {
		switch c := at(); {
		case c >= '0' && c <= '9':
			for at() >= '0' && at() <= '9' || at() == '~' {
				i++
			}
		case c == '$':
			i++
		case c == '/':
			i++
			if !delimited('/') {
				return false
			}
			if at() == 'I' {
				i++
			}
		case c == '+':
			i++
			for at() >= '0' && at() <= '9' {
				i++
			}
		}
		return true
	}
	for {
		for c := at(); c == ' ' || c == '\t' || c == '\n' || c == ';'; c = at() {
			i++
		}
		if i >= len(program) {
			return depth == 0
		}
		if !address() {
			return false
		}
		if at() == ',' {
			i++
			if !address() {
				return false
			}
		}
		for at() == ' ' || at() == '!' {
			i++
		}
		command := at()
		i++
		switch command {
		case '{':
			depth++
			continue
		case '}':
			depth--
			if depth < 0 {
				return false
			}
		case 'p', 'd', '=', 'n', 'N', 'g', 'G', 'h', 'H', 'x', 'D', 'P', 'l':
		case 'q', 'Q':
			for at() >= '0' && at() <= '9' {
				i++
			}
		case 's', 'y':
			delimiter := at()
			if delimiter == 0 || delimiter == '\n' || delimiter == '\\' || delimiter == ' ' || isNameRune(rune(delimiter), false) {
				return false
			}
			i++
			if !delimited(delimiter) || !delimited(delimiter) {
				return false
			}
			for command == 's' && strings.IndexByte("gpiI0123456789", at()) >= 0 && at() != 0 {
				i++
			}
		default:
			return false
		}
		for at() == ' ' || at() == '\t' {
			i++
		}
		if c := at(); c != 0 && c != ';' && c != '\n' && c != '}' {
			return false
		}
	}
}
