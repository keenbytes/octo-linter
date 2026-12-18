package security

import (
	"fmt"
	"sort"
	"strings"

	"octo-linter/internal/dotgithub"
	"octo-linter/internal/linter/glitch"
	"octo-linter/internal/linter/rule"
	"octo-linter/internal/workflow"
)

const (
	// PermissionsModeWorkflow requires 'permissions' at the top level of the workflow.
	PermissionsModeWorkflow = "workflow"
	// PermissionsModeJob requires 'permissions' in every job.
	PermissionsModeJob = "job"
	// PermissionsModeWorkflowOrJob requires 'permissions' at the top level of the workflow,
	// or in every job when it is not set at the top level.
	PermissionsModeWorkflowOrJob = "workflow-or-job"
)

// WorkflowPermissionsRequired checks whether 'permissions' is set explicitly, so the workflow does not rely on
// the default GITHUB_TOKEN permissions, which can grant write access. Job-level 'permissions' override the
// workflow-level ones. 'permissions: {}' counts as set: it removes all permissions.
type WorkflowPermissionsRequired struct{}

// ConfigName returns the name of the rule as defined in the configuration file.
func (r WorkflowPermissionsRequired) ConfigName(int) string {
	return "security__workflow_permissions_required"
}

// FileType returns an integer that specifies the file types (action and/or workflow) the rule targets.
func (r WorkflowPermissionsRequired) FileType() int {
	return rule.DotGithubFileTypeWorkflow
}

// Validate checks whether the given value is valid for this rule's configuration.
func (r WorkflowPermissionsRequired) Validate(conf any) error {
	_, err := r.mode(conf)

	return err
}

// Lint runs a rule with the specified configuration on a dotgithub.File (action or workflow),
// reports any errors via the given channel, and returns whether the file is compliant.
func (r WorkflowPermissionsRequired) Lint(
	conf any,
	file dotgithub.File,
	_ *dotgithub.DotGithub,
	chErrors chan<- glitch.Glitch,
) (bool, error) {
	mode, err := r.mode(conf)
	if err != nil {
		return false, err
	}

	if file.GetType() != rule.DotGithubFileTypeWorkflow {
		return true, nil
	}

	workflowInstance, ok := file.(*workflow.Workflow)
	if !ok {
		return false, errFileInvalidType
	}

	if mode == "" {
		return true, nil
	}

	workflowHasPermissions := workflowInstance.Permissions != nil

	switch mode {
	case PermissionsModeWorkflow:
		if workflowHasPermissions {
			return true, nil
		}

		r.report(
			workflowInstance,
			"workflow should have 'permissions' defined at the top level",
			0,
			chErrors,
		)

		return false, nil
	case PermissionsModeWorkflowOrJob:
		if workflowHasPermissions {
			return true, nil
		}

		return r.lintJobs(
			workflowInstance,
			" defined, or the workflow should have them at the top level",
			chErrors,
		), nil
	default:
		return r.lintJobs(workflowInstance, " defined", chErrors), nil
	}
}

// lintJobs reports the jobs without 'permissions' in one message, so that a workflow with many jobs does not get
// the same message for each of them. errSuffix ends the message.
func (r WorkflowPermissionsRequired) lintJobs(
	workflowInstance *workflow.Workflow,
	errSuffix string,
	chErrors chan<- glitch.Glitch,
) bool {
	jobNames := make([]string, 0, len(workflowInstance.Jobs))

	for jobName, job := range workflowInstance.Jobs {
		if job != nil && job.Permissions == nil {
			jobNames = append(jobNames, jobName)
		}
	}

	if len(jobNames) == 0 {
		return true
	}

	sort.Strings(jobNames)

	if len(jobNames) == 1 {
		r.report(
			workflowInstance,
			fmt.Sprintf("job '%s' should have 'permissions'", jobNames[0])+errSuffix,
			workflowInstance.Line("jobs", jobNames[0]),
			chErrors,
		)

		return false
	}

	r.report(
		workflowInstance,
		fmt.Sprintf("jobs %s should have 'permissions'", quotedList(jobNames))+errSuffix,
		firstLine(workflowInstance, jobNames),
		chErrors,
	)

	return false
}

// quotedList returns the names quoted and joined, e.g. "'a', 'b' and 'c'".
func quotedList(names []string) string {
	quoted := make([]string, 0, len(names))
	for _, name := range names {
		quoted = append(quoted, "'"+name+"'")
	}

	if len(quoted) == 1 {
		return quoted[0]
	}

	return strings.Join(quoted[:len(quoted)-1], ", ") + " and " + quoted[len(quoted)-1]
}

func (r WorkflowPermissionsRequired) report(
	workflowInstance *workflow.Workflow,
	errText string,
	line int,
	chErrors chan<- glitch.Glitch,
) {
	chErrors <- glitch.Glitch{
		Path:     workflowInstance.Path,
		Name:     workflowInstance.DisplayName,
		Type:     rule.DotGithubFileTypeWorkflow,
		ErrText:  errText,
		RuleName: r.ConfigName(0),
		IsError:  false,
		Line:     line,
	}
}

// firstLine returns the line of the job that comes first in the file, as a message about several jobs points
// to it.
func firstLine(workflowInstance *workflow.Workflow, jobNames []string) int {
	first := 0

	for _, jobName := range jobNames {
		line := workflowInstance.Line("jobs", jobName)
		if line > 0 && (first == 0 || line < first) {
			first = line
		}
	}

	return first
}

// mode returns the mode from the configuration value. An empty mode means the rule is disabled.
// 'true' is the same as 'workflow-or-job'.
func (r WorkflowPermissionsRequired) mode(conf any) (string, error) {
	switch confValue := conf.(type) {
	case bool:
		if confValue {
			return PermissionsModeWorkflowOrJob, nil
		}

		return "", nil
	case string:
		switch confValue {
		case PermissionsModeWorkflow, PermissionsModeJob, PermissionsModeWorkflowOrJob:
			return confValue, nil
		}
	}

	return "", errValueNotBoolOrPermissionsMode
}
