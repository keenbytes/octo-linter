package workflow

// Run represents a 'workflow_run' field in the 'on' field of a GitHub Actions workflow parsed from YAML.
type Run struct {
	// Workflows are the names of the workflows that trigger this one.
	Workflows []string `yaml:"workflows"`
}
