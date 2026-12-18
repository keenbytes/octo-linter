package security

import (
	"regexp"
	"slices"
	"strings"

	"octo-linter/internal/yamlpos"
)

// regexpQuotedSnippet finds the first part of a message in single quotes, e.g. the command in
// "'set -x' prints every command".
var regexpQuotedSnippet = regexp.MustCompile(`'([^']+)'`)

// stepLocation finds lines of a step in its file.
type stepLocation struct {
	positions *yamlpos.Index
	// path is the path of the step in the file, e.g. jobs, build, steps, 2.
	path []any
}

func newStepLocation(positions *yamlpos.Index, path ...any) stepLocation {
	return stepLocation{positions: positions, path: path}
}

// line returns the line of a field of the step, or of the step when the field is missing.
func (l stepLocation) line(field ...any) int {
	return l.positions.Line(l.fieldPath(field)...)
}

// lineInValue returns the line of a byte offset in the value of a field of the step.
func (l stepLocation) lineInValue(offset int, field ...any) int {
	return l.positions.LineInValue(offset, l.fieldPath(field)...)
}

// snippetLine returns the line of the code of a field of the step that the message quotes first, e.g. of
// 'set -x'. Messages quote commands without quotes and with single spaces, so these are ignored when
// searching. When the code does not contain the snippet, it returns the line of the field.
func (l stepLocation) snippetLine(code, message string, field ...any) int {
	quoted := regexpQuotedSnippet.FindStringSubmatch(message)
	if quoted == nil {
		return l.line(field...)
	}

	offset := looseIndex(code, quoted[1])
	if offset < 0 {
		return l.line(field...)
	}

	return l.lineInValue(offset, field...)
}

// looseIndex returns the offset in code of the first occurrence of snippet, ignoring quotes and the
// number of spaces and tabs, or -1.
func looseIndex(code, snippet string) int {
	looseSnippet, _ := loosen(snippet)
	if looseSnippet == "" {
		return -1
	}

	looseCode, offsets := loosen(code)

	index := strings.Index(looseCode, looseSnippet)
	if index < 0 {
		return -1
	}

	return offsets[index]
}

// loosen removes quotes from text and replaces each run of spaces and tabs with one space. It also
// returns the offset in text of each byte of the result.
func loosen(text string) (string, []int) {
	var builder strings.Builder

	offsets := make([]int, 0, len(text))
	inBlank := false

	for index := range len(text) {
		char := text[index]

		switch char {
		case '"', '\'':
			continue
		case ' ', '\t':
			if inBlank {
				continue
			}

			inBlank = true
			char = ' '
		default:
			inBlank = false
		}

		builder.WriteByte(char)

		offsets = append(offsets, index)
	}

	return builder.String(), offsets
}

func (l stepLocation) fieldPath(field []any) []any {
	return append(slices.Clone(l.path), field...)
}
