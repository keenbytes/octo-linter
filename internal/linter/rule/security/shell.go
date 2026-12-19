package security

import (
	"path"
	"regexp"
	"strings"
)

// This file contains a simplified shell script parser. It is not a full shell grammar: it splits a script into
// pipelines and simple commands, which is enough for the heuristics in this package. It handles quotes, comments,
// line continuations, heredocs, command substitutions ($(...) and backticks), redirections and assignments.

//nolint:gochecknoglobals
var (
	regexpAssignment = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)\+?=(.*)$`)
	regexpRedirect   = regexp.MustCompile(`^([0-9]*)(&>>|&>|>>|>\||>&|>|<<<|<<-|<<|<&|<)(.*)$`)
	regexpHeredoc    = regexp.MustCompile(
		`(?:^|[^<])<<(-?)\s*(\\?['"]?)([A-Za-z_][A-Za-z0-9_]*)['"]?`,
	)

	// shellKeywords are words skipped at the beginning of a command to find the command name.
	shellKeywords = map[string]struct{}{
		"!":       {},
		"{":       {},
		"}":       {},
		"if":      {},
		"then":    {},
		"else":    {},
		"elif":    {},
		"fi":      {},
		"do":      {},
		"done":    {},
		"while":   {},
		"until":   {},
		"time":    {},
		"exec":    {},
		"command": {},
		"builtin": {},
		"nohup":   {},
		"sudo":    {},
	}

	// declarationBuiltins are commands whose arguments can be assignments.
	declarationBuiltins = map[string]struct{}{
		"export": {}, "local": {}, "declare": {}, "typeset": {}, "readonly": {},
	}
)

// shellCommand is a simple command from a shell script.
type shellCommand struct {
	// words are all the words of the command, unquoted, including assignments and redirections.
	words []string
	// name is the command name: the first word that is not a keyword, a prefix like 'sudo' or an assignment.
	name string
	// args are the words after the name, without redirections.
	args []string
	// assignments are variables assigned in the command, e.g. 'TOKEN=x' or 'export TOKEN=x'.
	assignments map[string]string
	// stdoutTargets are the targets of the redirections of the standard output, e.g. 'file.txt' or '&2'.
	stdoutTargets []string
	// heredoc is the body of a heredoc passed to the command, when its variables are expanded.
	heredoc string
	// captured is true when the command is inside a command substitution, so its output is not printed.
	captured bool
}

// text returns the command as text, to show in messages.
func (c *shellCommand) text() string {
	return strings.Join(c.words, " ")
}

// refText returns the text in which the command can reference variables.
func (c *shellCommand) refText() string {
	return c.text() + "\n" + c.heredoc
}

// stdoutRedirectedToFile checks whether the standard output goes to a file instead of the log.
func (c *shellCommand) stdoutRedirectedToFile() bool {
	for _, target := range c.stdoutTargets {
		if strings.HasPrefix(target, "&") || target == "/dev/stdout" || target == "/dev/stderr" {
			continue
		}

		return true
	}

	return false
}

// shellPipeline is a list of commands connected with '|'.
type shellPipeline struct {
	commands []*shellCommand
	captured bool
}

// parseShellScript splits a shell script into pipelines. Pipelines from command substitutions are included,
// marked as captured.
func parseShellScript(script string) []*shellPipeline {
	script = strings.ReplaceAll(script, "\r\n", "\n")
	script = strings.ReplaceAll(script, "\\\n", " ")
	lines := strings.Split(script, "\n")

	pipelines := []*shellPipeline{}

	for lineIndex := 0; lineIndex < len(lines); lineIndex++ {
		line := stripShellComment(lines[lineIndex])
		linePipelines := parseShellLine(line)

		for _, heredoc := range regexpHeredoc.FindAllStringSubmatch(line, -1) {
			stripTabs := heredoc[1] == "-"
			quoted := heredoc[2] != ""
			delimiter := heredoc[3]

			body := []string{}

			for lineIndex+1 < len(lines) {
				lineIndex++

				bodyLine := lines[lineIndex]
				if stripTabs {
					bodyLine = strings.TrimLeft(bodyLine, "\t")
				}

				if strings.TrimSpace(bodyLine) == delimiter {
					break
				}

				body = append(body, bodyLine)
			}

			if !quoted {
				command := heredocCommand(linePipelines)
				if command != nil {
					command.heredoc += strings.Join(body, "\n") + "\n"
				}
			}
		}

		pipelines = append(pipelines, linePipelines...)
	}

	return pipelines
}

// heredocCommand returns the command that has a heredoc redirection.
func heredocCommand(pipelines []*shellPipeline) *shellCommand {
	var last *shellCommand

	for _, pipeline := range pipelines {
		for _, command := range pipeline.commands {
			last = command

			for _, word := range command.words {
				if strings.Contains(word, "<<") && !strings.Contains(word, "<<<") {
					return command
				}
			}
		}
	}

	return last
}

// stripShellComment removes a comment from a line.
func stripShellComment(line string) string {
	inSingle, inDouble := false, false

	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '\\':
			if !inSingle {
				i++
			}
		case '\'':
			if !inDouble {
				inSingle = !inSingle
			}
		case '"':
			if !inSingle {
				inDouble = !inDouble
			}
		case '#':
			if !inSingle && !inDouble && (i == 0 || strings.ContainsRune(" \t;", rune(line[i-1]))) {
				return line[:i]
			}
		}
	}

	return line
}

// shellFrame is the parsing state of a script or of a command substitution in it.
type shellFrame struct {
	pipeline *shellPipeline
	words    []string
	word     strings.Builder
	inWord   bool
	inSingle bool
	inDouble bool
	backtick bool
	captured bool
	raw      strings.Builder
}

func (f *shellFrame) endWord() {
	if f.inWord {
		f.words = append(f.words, f.word.String())
		f.word.Reset()
		f.inWord = false
	}
}

func (f *shellFrame) endCommand() {
	f.endWord()

	if len(f.words) > 0 {
		command := newShellCommand(f.words, f.captured)
		// Skip what is left of keywords only, e.g. 'fi'.
		if command.name != "" || len(command.assignments) > 0 {
			f.pipeline.commands = append(f.pipeline.commands, command)
		}

		f.words = nil
	}
}

func (f *shellFrame) endPipeline(pipelines *[]*shellPipeline) {
	f.endCommand()

	if len(f.pipeline.commands) > 0 {
		*pipelines = append(*pipelines, f.pipeline)
	}

	f.pipeline = &shellPipeline{commands: nil, captured: f.captured}
}

func (f *shellFrame) appendByte(c byte) {
	f.word.WriteByte(c)
	f.inWord = true
}

func newShellFrame(captured, backtick bool) *shellFrame {
	//nolint:exhaustruct_v5
	return &shellFrame{
		pipeline: &shellPipeline{commands: nil, captured: captured},
		captured: captured,
		backtick: backtick,
	}
}

// parseShellLine splits a line into pipelines.
//
//nolint:gocyclo,cyclop
func parseShellLine(line string) []*shellPipeline {
	pipelines := []*shellPipeline{}
	stack := []*shellFrame{newShellFrame(false, false)}

	pop := func() {
		inner := stack[len(stack)-1]
		inner.endPipeline(&pipelines)

		stack = stack[:len(stack)-1]
		outer := stack[len(stack)-1]
		substitution := "$(" + inner.raw.String() + ")"

		outer.word.WriteString(substitution)
		outer.raw.WriteString(substitution)
		outer.inWord = true
	}

	for i := 0; i < len(line); i++ {
		frame := stack[len(stack)-1]
		char := line[i]
		next := byte(0)

		if i+1 < len(line) {
			next = line[i+1]
		}

		if frame.inSingle {
			frame.raw.WriteByte(char)

			if char == '\'' {
				frame.inSingle = false
			} else {
				frame.appendByte(char)
			}

			continue
		}

		switch {
		case char == '\\' && next != 0:
			frame.raw.WriteByte(char)
			frame.raw.WriteByte(next)
			frame.appendByte(next)

			i++
		case char == '$' && next == '(':
			stack = append(stack, newShellFrame(true, false))
			i++
		case char == '`':
			if frame.backtick {
				pop()
			} else {
				stack = append(stack, newShellFrame(true, true))
			}
		case char == ')' && len(stack) > 1 && !frame.backtick && !frame.inDouble:
			pop()
		case char == '"':
			frame.raw.WriteByte(char)
			frame.inDouble = !frame.inDouble
			frame.inWord = true
		case frame.inDouble:
			frame.raw.WriteByte(char)
			frame.appendByte(char)
		case char == '\'':
			frame.raw.WriteByte(char)
			frame.inSingle = true
			frame.inWord = true
		case char == ' ' || char == '\t':
			frame.raw.WriteByte(char)
			frame.endWord()
		case char == ';':
			frame.raw.WriteByte(char)
			frame.endPipeline(&pipelines)
		case char == '&' && next == '&', char == '|' && next == '|':
			frame.raw.WriteByte(char)
			frame.raw.WriteByte(next)
			frame.endPipeline(&pipelines)

			i++
		case char == '&' && next != '>' && !strings.HasSuffix(frame.word.String(), ">"):
			frame.raw.WriteByte(char)
			frame.endPipeline(&pipelines)
		case char == '|' && !strings.HasSuffix(frame.word.String(), ">"):
			frame.raw.WriteByte(char)
			frame.endCommand()
		case char == '(' || char == ')':
			frame.raw.WriteByte(char)
			frame.endWord()
		default:
			frame.raw.WriteByte(char)
			frame.appendByte(char)
		}
	}

	for len(stack) > 1 {
		pop()
	}

	stack[0].endPipeline(&pipelines)

	return pipelines
}

// newShellCommand creates a command from its words.
func newShellCommand(words []string, captured bool) *shellCommand {
	command := &shellCommand{
		words:         words,
		name:          "",
		args:          nil,
		assignments:   map[string]string{},
		stdoutTargets: nil,
		heredoc:       "",
		captured:      captured,
	}

	rest := words
	afterSudo := false

	for len(rest) > 0 {
		word := rest[0]

		if afterSudo && strings.HasPrefix(word, "-") {
			rest = rest[1:]

			continue
		}

		if _, isKeyword := shellKeywords[word]; isKeyword {
			afterSudo = word == "sudo"
			rest = rest[1:]

			continue
		}

		assignment := regexpAssignment.FindStringSubmatch(word)
		if assignment != nil {
			command.assignments[assignment[1]] = assignment[2]
			rest = rest[1:]

			continue
		}

		break
	}

	if len(rest) == 0 {
		return command
	}

	command.name = path.Base(rest[0])

	for i := 1; i < len(rest); i++ {
		redirect := regexpRedirect.FindStringSubmatch(rest[i])
		if redirect == nil {
			command.args = append(command.args, rest[i])

			continue
		}

		fileDescriptor, operator, target := redirect[1], redirect[2], redirect[3]
		if target == "" && i+1 < len(rest) {
			i++
			target = rest[i]
		}

		isStdout := fileDescriptor == "" || fileDescriptor == "1" ||
			strings.HasPrefix(operator, "&")

		switch operator {
		case ">&":
			if isStdout {
				command.stdoutTargets = append(command.stdoutTargets, "&"+target)
			}
		case ">", ">>", ">|", "&>", "&>>":
			if isStdout {
				command.stdoutTargets = append(command.stdoutTargets, target)
			}
		}
	}

	if _, isDeclaration := declarationBuiltins[command.name]; isDeclaration {
		for _, arg := range command.args {
			assignment := regexpAssignment.FindStringSubmatch(arg)
			if assignment != nil {
				command.assignments[assignment[1]] = assignment[2]
			}
		}
	}

	return command
}
