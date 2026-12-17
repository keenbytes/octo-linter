// Package security contains rules checking permissions and secrets in workflows.
package security

import "errors"

var (
	errValueNotBoolOrPermissionsMode = errors.New(
		"value should be bool or one of: 'workflow', 'job', 'workflow-or-job'",
	)
	errValueNotStringArray = errors.New("value should be []string")
	errFileInvalidType     = errors.New("file is of invalid type")
)
