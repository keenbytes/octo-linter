// Package glitch contains code related to representing a lint error.
package glitch

import (
	"fmt"
	"strings"
)

const (
	// DotGithubFileTypeAction represents the action file type. Used in a bitmask and must be a power of 2.
	DotGithubFileTypeAction = 1
	// DotGithubFileTypeWorkflow represents the workflow file type. Used in a bitmask and must be a power of 2.
	DotGithubFileTypeWorkflow = 2
)

// Glitch represents a linting error.
type Glitch struct {
	Type     int
	Name     string
	Path     string
	RuleName string
	ErrText  string
	IsError  bool
	// Line is the line in the file (counted from 1) that the finding points to, or 0 when it points to the
	// whole file.
	Line int `exhaustruct:"optional"`
}

// GitHubAnnotation returns the finding as a GitHub Actions workflow command, which shows it as an
// annotation on the file, and on the line when Line is set. file is the path of the file in the
// repository.
func (g *Glitch) GitHubAnnotation(file string) string {
	command := "warning"
	if g.IsError {
		command = "error"
	}

	properties := "file=" + escapeAnnotationProperty(file)
	if g.Line > 0 {
		properties += fmt.Sprintf(",line=%d", g.Line)
	}

	properties += ",title=" + escapeAnnotationProperty("octo-linter: "+g.RuleName)

	return fmt.Sprintf("::%s %s::%s", command, properties, escapeAnnotationData(g.ErrText))
}

func escapeAnnotationData(value string) string {
	return strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A").Replace(value)
}

func escapeAnnotationProperty(value string) string {
	return strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A", ":", "%3A", ",", "%2C").
		Replace(value)
}

// ListToMarkdown takes a list of Glitch instances and generates a Markdown table from it.
func ListToMarkdown(glitches []*Glitch, limit int) string {
	var sb strings.Builder

	sb.WriteString(`|Item|Error|
|---|---|
`)

	for i, glitch := range glitches {
		if glitch == nil {
			continue
		}

		if limit > 0 && i == limit {
			break
		}

		namePrefix := "a/"
		if glitch.Type == DotGithubFileTypeWorkflow {
			namePrefix = "w/"
		}

		name := glitch.Name
		if name == "" {
			name = "unknown"
		}

		name = namePrefix + name
		if glitch.Line > 0 {
			name += fmt.Sprintf(":%d", glitch.Line)
		}

		level := `🟠`
		if glitch.IsError {
			level = `🔴`
		}

		fmt.Fprintf(&sb, "|%s|%s %s *(%s)*|\n", name, level, glitch.ErrText, glitch.RuleName)
	}

	if len(glitches) > limit && limit > 0 {
		fmt.Fprintf(&sb, "\n...and many more (%d in total).", len(glitches))
	}

	return sb.String()
}
