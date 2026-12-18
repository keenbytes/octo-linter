// Package usedactions contains rules checking paths of actions used in steps.
package usedactions

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"

	"octo-linter/internal/action"
	"octo-linter/internal/linter/rule"
	"octo-linter/internal/step"
	"octo-linter/internal/workflow"
	"octo-linter/internal/yamlpos"
)

const (
	// ValueLocalOnly defines a configuration value for the referenced action (in 'uses' field) to be local only.
	ValueLocalOnly = "local-only"
	// ValueExternalOnly defines a configuration value for the referenced action (in 'uses' field) to be external only.
	ValueExternalOnly = "external-only"
	// ValueLocalOrExternal defines a configuration value for the referenced action (in 'uses' field) to be local or
	// external.
	ValueLocalOrExternal = "local-or-external"
)

var (
	errValueNotBool               = errors.New("value should be bool")
	errValueNotString             = errors.New("value should be string")
	errValueNotStringArray        = errors.New("value should be []string")
	errValueNotLocalAndOrExternal = errors.New(
		"value can contain only 'local' and/or 'external'",
	)
	errValueNotEmptyOrLocalOrExternalOrBoth = fmt.Errorf(
		"value can be '%s', '%s', '%s' or empty string",
		ValueLocalOnly,
		ValueLocalOrExternal,
		ValueExternalOnly,
	)
	errFileInvalidType = errors.New("file is of invalid type")
)

var (
	regexpLocalAction = regexp.MustCompile(
		`^\.\/\.github\/actions\/([a-zA-Z0-9\-_]+|[a-zA-Z0-9\-\_]+\/[a-zA-Z0-9\-_]+)$`,
	)
	// regexpLocalPath matches an action in any directory of the repository, e.g. './' for the action in its root.
	// Only the actions in '.github/actions' can be checked further, as the linter reads only '.github'.
	regexpLocalPath      = regexp.MustCompile(`^\./[^@\s]*$`)
	regexpExternalAction = regexp.MustCompile(
		`^[a-zA-Z0-9\-\_]+\/[a-zA-Z0-9\-\_]+(\/[a-zA-Z0-9\-\_]+){0,1}@[a-zA-Z0-9\.\-\_]+$`,
	)
)

// stepRef tells where a step from a list of steps of a workflow or an action is.
type stepRef struct {
	// prefix starts a message about the step, e.g. "job 'build', ", or "" in an action.
	prefix string
	// number is the number of the step in its job or action, counted from 1.
	number    int
	positions *yamlpos.Index
	// path is the path of the step in the file.
	path []any
}

// line returns the line of a field of the step, or of the step when the field is missing.
func (s stepRef) line(field ...any) int {
	return s.positions.Line(append(slices.Clone(s.path), field...)...)
}

func getStepsFromAction(
	actionInstance *action.Action,
) ([]*step.Step, []stepRef, int,
	string, string,
) {
	steps := actionInstance.Runs.Steps

	refs := make([]stepRef, 0, len(steps))
	for index := range steps {
		refs = append(refs, stepRef{
			prefix:    "",
			number:    index + 1,
			positions: actionInstance.Positions,
			path:      []any{"runs", "steps", index},
		})
	}

	fileType := rule.DotGithubFileTypeAction
	filePath := actionInstance.Path
	fileName := actionInstance.DirName

	return steps, refs, fileType, filePath, fileName
}

func getStepsFromWorkflow(
	workflowInstance *workflow.Workflow,
) ([]*step.Step, []stepRef,
	int, string, string,
) {
	steps := []*step.Step{}
	refs := []stepRef{}

	jobNames := make([]string, 0, len(workflowInstance.Jobs))
	for jobName := range workflowInstance.Jobs {
		jobNames = append(jobNames, jobName)
	}

	sort.Strings(jobNames)

	for _, jobName := range jobNames {
		job := workflowInstance.Jobs[jobName]
		if job == nil {
			continue
		}

		for index := range job.Steps {
			refs = append(refs, stepRef{
				prefix:    fmt.Sprintf("job '%s', ", jobName),
				number:    index + 1,
				positions: workflowInstance.Positions,
				path:      []any{"jobs", jobName, "steps", index},
			})
		}

		steps = append(steps, job.Steps...)
	}

	fileType := rule.DotGithubFileTypeWorkflow
	filePath := workflowInstance.Path
	fileName := workflowInstance.DisplayName

	return steps, refs, fileType, filePath, fileName
}
