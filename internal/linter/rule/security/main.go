// Package security contains rules checking permissions and secrets in workflows.
package security

import "errors"

var (
	errValueNotBoolOrPermissionsMode = errors.New(
		"value should be bool or one of: 'workflow', 'job', 'workflow-or-job'",
	)
	errValueNotStringArray      = errors.New("value should be []string")
	errValueNotStringArrayOrMap = errors.New(
		"value should be []string or a map of '*', workflows and 'workflow:job' to []string",
	)
	errValueNotStringArrayForKey = errors.New("value should be []string for key")
	errInvalidPermissionsKey     = errors.New(
		"key should be '*', a workflow file name or 'workflow:job'",
	)
	errUnknownPermissionScope = errors.New("unknown permission scope")
	errFileInvalidType        = errors.New("file is of invalid type")
	errValueNotBool           = errors.New("value should be bool")
	errUnknownRunCheck        = errors.New("unknown check")
)
