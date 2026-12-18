package runners

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"octo-linter/internal/dotgithub"
	"octo-linter/internal/linter/glitch"
	"octo-linter/internal/linter/rule"
	"octo-linter/internal/workflow"
)

var errValueNotTimeout = errors.New(
	"value should be bool or the maximum number of minutes, greater than 0",
)

// TimeoutMinutesRequired checks whether jobs have 'timeout-minutes' set. A job that hangs runs for 6 hours by
// default, which uses up minutes and blocks a self-hosted runner. The value can be the maximum number of minutes,
// and then a job with a greater timeout is reported too. Jobs calling reusable workflows are not checked, as
// 'timeout-minutes' cannot be set for them.
type TimeoutMinutesRequired struct{}

// ConfigName returns the name of the rule as defined in the configuration file.
func (r TimeoutMinutesRequired) ConfigName(int) string {
	return "workflow_runners__timeout_minutes_required"
}

// FileType returns an integer that specifies the file types (action and/or workflow) the rule targets.
func (r TimeoutMinutesRequired) FileType() int {
	return rule.DotGithubFileTypeWorkflow
}

// Validate checks whether the given value is valid for this rule's configuration.
func (r TimeoutMinutesRequired) Validate(conf any) error {
	_, _, err := timeoutConfig(conf)

	return err
}

// Lint runs a rule with the specified configuration on a dotgithub.File (action or workflow),
// reports any errors via the given channel, and returns whether the file is compliant.
func (r TimeoutMinutesRequired) Lint(
	conf any,
	file dotgithub.File,
	_ *dotgithub.DotGithub,
	chErrors chan<- glitch.Glitch,
) (bool, error) {
	enabled, maxMinutes, err := timeoutConfig(conf)
	if err != nil {
		return false, err
	}

	if !enabled || file.GetType() != rule.DotGithubFileTypeWorkflow {
		return true, nil
	}

	workflowInstance, ok := file.(*workflow.Workflow)
	if !ok {
		return false, errFileInvalidType
	}

	jobNames := make([]string, 0, len(workflowInstance.Jobs))
	for jobName := range workflowInstance.Jobs {
		jobNames = append(jobNames, jobName)
	}

	sort.Strings(jobNames)

	messages := []string{}
	// lines are the lines of the messages: of 'timeout-minutes', or of the job without it that comes first in the
	// file.
	lines := []int{}
	missing := []string{}
	firstMissingLine := 0

	for _, jobName := range jobNames {
		job := workflowInstance.Jobs[jobName]
		if job == nil || job.Uses != "" {
			continue
		}

		if job.TimeoutMinutes == nil {
			line := workflowInstance.Line("jobs", jobName)
			if line > 0 && (firstMissingLine == 0 || line < firstMissingLine) {
				firstMissingLine = line
			}

			missing = append(missing, "'"+jobName+"'")

			continue
		}

		// An expression, e.g. ${{ inputs.timeout }}, cannot be checked.
		minutes, isNumber := job.TimeoutMinutes.(int)
		if isNumber && maxMinutes > 0 && minutes > maxMinutes {
			messages = append(messages, fmt.Sprintf(
				"job '%s' has 'timeout-minutes' of %d, which is more than %d",
				jobName,
				minutes,
				maxMinutes,
			))

			lines = append(lines, workflowInstance.Line("jobs", jobName, "timeout-minutes"))
		}
	}

	if len(missing) > 0 {
		subject := "job " + missing[0] + " should have"
		if len(missing) > 1 {
			subject = "jobs " + strings.Join(
				missing[:len(missing)-1],
				", ",
			) + " and " + missing[len(missing)-1] +
				" should have"
		}

		messages = append([]string{
			subject + " 'timeout-minutes' set, as a job that hangs runs for 6 hours by default",
		}, messages...)

		lines = append([]int{firstMissingLine}, lines...)
	}

	for index, message := range messages {
		chErrors <- glitch.Glitch{
			Path:     workflowInstance.Path,
			Name:     workflowInstance.DisplayName,
			Type:     rule.DotGithubFileTypeWorkflow,
			ErrText:  message,
			RuleName: r.ConfigName(0),
			IsError:  false,
			Line:     lines[index],
		}
	}

	return len(messages) == 0, nil
}

// timeoutConfig returns whether the rule is enabled, and the maximum number of minutes, or 0 when any timeout is
// allowed.
func timeoutConfig(conf any) (bool, int, error) {
	switch value := conf.(type) {
	case bool:
		return value, 0, nil
	case int:
		if value <= 0 {
			return false, 0, errValueNotTimeout
		}

		return true, value, nil
	default:
		return false, 0, errValueNotTimeout
	}
}
