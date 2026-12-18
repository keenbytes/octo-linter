package workflow

import (
	"octo-linter/internal/step"
)

// Job represents a job in a GitHub Actions workflow parsed from YAML.
type Job struct {
	Name   string            `yaml:"name"`
	Uses   string            `yaml:"uses"`
	RunsOn any               `yaml:"runs-on"`
	Steps  []*step.Step      `yaml:"steps"`
	Env    map[string]string `yaml:"env"`
	Needs  any               `yaml:"needs,omitempty"`
	// Permissions is nil when the field is absent, a string for 'read-all' or 'write-all',
	// and a map (possibly empty, for '{}') when scopes are listed.
	Permissions any `yaml:"permissions"`
	// Secrets is nil when the field is absent, the string 'inherit', or a map of secrets
	// passed to a called (reusable) workflow.
	Secrets  any       `yaml:"secrets"`
	Defaults *Defaults `yaml:"defaults"`
	// TimeoutMinutes is nil when the field is absent, a number, or a string with an expression.
	TimeoutMinutes any       `yaml:"timeout-minutes"`
	Strategy       *Strategy `yaml:"strategy"`
}

// Strategy represents the 'strategy' of a job.
type Strategy struct {
	// Matrix is a map of the names of the variables to lists of values, with optional 'include' and 'exclude' lists
	// of maps, or a string with an expression.
	Matrix any `yaml:"matrix"`
}

// SetParentType sets parent type for all the steps.
func (wj *Job) SetParentType(t string) {
	for _, s := range wj.Steps {
		if s == nil {
			continue
		}

		s.ParentType = t
	}
}
