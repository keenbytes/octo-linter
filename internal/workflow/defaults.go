package workflow

// Defaults represents a 'defaults' field in a workflow or a job.
type Defaults struct {
	Run *DefaultsRun `yaml:"run"`
}

// DefaultsRun represents a 'defaults.run' field in a workflow or a job.
type DefaultsRun struct {
	Shell            string `yaml:"shell"`
	WorkingDirectory string `yaml:"working-directory"`
}

// RunShell returns the 'defaults.run.shell' value, or an empty string when it is not set.
func (d *Defaults) RunShell() string {
	if d == nil || d.Run == nil {
		return ""
	}

	return d.Run.Shell
}
