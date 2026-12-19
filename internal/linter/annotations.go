package linter

import (
	"fmt"
	"io"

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
	return repositoryFilePath(a.DotGithubPath, a.PathPrefix, path)
}

// Write writes the findings, sorted by file and line.
func (a *Annotations) Write(glitches []*glitch.Glitch) error {
	for _, finding := range sortedGlitches(glitches) {
		_, err := fmt.Fprintln(a.Writer, finding.GitHubAnnotation(a.FilePath(finding.Path)))
		if err != nil {
			return fmt.Errorf("error writing annotation: %w", err)
		}
	}

	return nil
}
