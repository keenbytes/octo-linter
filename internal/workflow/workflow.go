// Package workflow contains code related to GitHub Actions workflow.
package workflow

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v2"

	"octo-linter/internal/yamlpos"
)

const (
	// DotGithubFileTypeWorkflow represents the workflow file type. Used in a bitmask and must be a power of 2.
	DotGithubFileTypeWorkflow = 2
)

// Workflow represents a GitHub Actions' workflow parsed from a YAML file.
type Workflow struct {
	Path        string
	Raw         []byte
	FileName    string
	DisplayName string
	Name        string            `yaml:"name"`
	Description string            `yaml:"description"`
	Env         map[string]string `yaml:"env"`
	Jobs        map[string]*Job   `yaml:"jobs"`
	On          *On               `yaml:"on"`
	// Permissions is nil when the field is absent, a string for 'read-all' or 'write-all',
	// and a map (possibly empty, for '{}') when scopes are listed.
	Permissions any       `yaml:"permissions"`
	Defaults    *Defaults `yaml:"defaults"`
	// Positions finds lines of nodes in the file. It is nil when the file cannot be parsed for that.
	//exhaustruct:optional
	Positions *yamlpos.Index `yaml:"-"`
}

// Unmarshal parses YAML from a file in struct's Path or from struct's Raw field.
func (w *Workflow) Unmarshal(fromRaw bool) error {
	if !fromRaw {
		b, err := os.ReadFile(w.Path)
		if err != nil {
			return fmt.Errorf("cannot read file %s: %w", w.Path, err)
		}

		w.Raw = b
	}

	w.FileName = filepath.Base(w.Path)

	ext := filepath.Ext(w.FileName)

	if ext == ".yaml" || ext == ".yml" {
		w.DisplayName = strings.TrimSuffix(w.FileName, ext)
	} else {
		w.DisplayName = w.FileName
	}

	slog.Debug(
		"reading workflow file",
		slog.String("path", w.Path),
	)

	err := yaml.Unmarshal(w.Raw, &w)
	if err != nil {
		return fmt.Errorf("cannot unmarshal file %s: %w", w.Path, err)
	}

	w.Positions = yamlpos.Parse(w.Raw)

	if w.Jobs != nil {
		for _, j := range w.Jobs {
			j.SetParentType("workflow")
		}
	}

	return nil
}

// Line returns the line of the node at the path in the file, or 0 when it is unknown. See yamlpos.Index.Line.
func (w *Workflow) Line(path ...any) int {
	return w.Positions.Line(path...)
}

// GetType returns the int value representing the workflow file type. See dotgithub.File interface.
func (w *Workflow) GetType() int {
	return DotGithubFileTypeWorkflow
}
