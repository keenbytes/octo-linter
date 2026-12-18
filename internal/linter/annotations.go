package linter

import (
	"cmp"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"octo-linter/internal/linter/glitch"
)

// Annotations writes findings as GitHub Actions workflow commands, so that GitHub shows them as annotations
// on the files and lines in the workflow run and in the pull request.
type Annotations struct {
	// Writer gets the commands. GitHub reads them from the output of a step.
	Writer io.Writer
	// DotGithubPath is the path of the linted directory, as given to the linter. Paths of files are made
	// relative to it.
	DotGithubPath string
	// PathPrefix is the path of the linted directory in the repository, usually '.github'. GitHub needs
	// paths relative to the root of the repository, and the linted directory can be elsewhere, e.g. in a
	// container.
	PathPrefix string
}

// FilePath returns the path of a file in the repository.
func (a *Annotations) FilePath(path string) string {
	relative, err := filepath.Rel(a.DotGithubPath, path)
	if err != nil || relative == ".." ||
		strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return filepath.ToSlash(path)
	}

	return filepath.ToSlash(filepath.Join(a.PathPrefix, relative))
}

// Write writes the findings, sorted by file and line.
func (a *Annotations) Write(glitches []*glitch.Glitch) error {
	sorted := slices.Clone(glitches)
	sorted = slices.DeleteFunc(sorted, func(g *glitch.Glitch) bool { return g == nil })

	slices.SortStableFunc(sorted, func(first, second *glitch.Glitch) int {
		return cmp.Or(
			cmp.Compare(first.Path, second.Path),
			cmp.Compare(first.Line, second.Line),
			cmp.Compare(first.RuleName, second.RuleName),
			cmp.Compare(first.ErrText, second.ErrText),
		)
	})

	for _, finding := range sorted {
		_, err := fmt.Fprintln(a.Writer, finding.GitHubAnnotation(a.FilePath(finding.Path)))
		if err != nil {
			return fmt.Errorf("error writing annotation: %w", err)
		}
	}

	return nil
}
