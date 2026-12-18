package security

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"octo-linter/internal/dotgithub"
	"octo-linter/internal/linter/glitch"
	"octo-linter/internal/linter/rule"
	"octo-linter/internal/workflow"
)

const selfHostedLabel = "self-hosted"

var (
	errValueNotSelfHostedRunners = errors.New(
		"value should be bool or a list of labels and groups of self-hosted runners",
	)

	regexpMatrixReference = regexp.MustCompile(`^\$\{\{\s*matrix\.([A-Za-z0-9_-]+)\s*\}\}$`)
)

// untrustedRunnerEvents are the events that run a workflow for pull requests and comments from anyone, also from
// forks of a public repository.
//
//nolint:gochecknoglobals
var untrustedRunnerEvents = []string{
	"pull_request",
	"pull_request_review",
	"pull_request_review_comment",
	"pull_request_target",
	"issue_comment",
}

// WorkflowSelfHostedRunner checks for jobs on self-hosted runners in workflows that run for pull requests and
// comments, which anyone can make in a public repository. A self-hosted runner usually stays after a job and has
// access to an internal network, so code from a pull request can stay on it and attack the next jobs or the network.
// The repository can be private, which the linter does not know, so the rule is meant for public repositories.
type WorkflowSelfHostedRunner struct{}

// ConfigName returns the name of the rule as defined in the configuration file.
func (r WorkflowSelfHostedRunner) ConfigName(int) string {
	return "security__workflow_untrusted_trigger_no_self_hosted_runner"
}

// FileType returns an integer that specifies the file types (action and/or workflow) the rule targets.
func (r WorkflowSelfHostedRunner) FileType() int {
	return rule.DotGithubFileTypeWorkflow
}

// Validate checks whether the given value is valid for this rule's configuration.
func (r WorkflowSelfHostedRunner) Validate(conf any) error {
	_, _, err := selfHostedRunners(conf)

	return err
}

// Lint runs a rule with the specified configuration on a dotgithub.File (action or workflow),
// reports any errors via the given channel, and returns whether the file is compliant.
func (r WorkflowSelfHostedRunner) Lint(
	conf any,
	file dotgithub.File,
	dotGithub *dotgithub.DotGithub,
	chErrors chan<- glitch.Glitch,
) (bool, error) {
	enabled, runners, err := selfHostedRunners(conf)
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

	if workflowInstance.On == nil || len(workflowInstance.Jobs) == 0 {
		return true, nil
	}

	triggers := untrustedRunnerTriggers(workflowInstance, dotGithub)
	if triggers == "" {
		return true, nil
	}

	jobNames := make([]string, 0, len(workflowInstance.Jobs))
	for jobName := range workflowInstance.Jobs {
		jobNames = append(jobNames, jobName)
	}

	sort.Strings(jobNames)

	compliant := true

	for _, jobName := range jobNames {
		job := workflowInstance.Jobs[jobName]
		if job == nil {
			continue
		}

		runner := selfHostedRunner(job, runners)
		if runner == "" {
			continue
		}

		compliant = false

		chErrors <- glitch.Glitch{
			Path: workflowInstance.Path,
			Name: workflowInstance.DisplayName,
			Type: rule.DotGithubFileTypeWorkflow,
			ErrText: fmt.Sprintf(
				"job '%s' runs on a self-hosted runner (%s), and the workflow runs on %s; in a public "+
					"repository anyone can open a pull request or comment, and the code can stay on the runner "+
					"and attack the next jobs and the network of the runner, so use GitHub-hosted runners, or "+
					"self-hosted runners that are created for each job",
				jobName,
				runner,
				triggers,
			),
			RuleName: r.ConfigName(0),
			IsError:  false,
			Line:     workflowInstance.Line("jobs", jobName, "runs-on"),
		}
	}

	return compliant, nil
}

// selfHostedRunners returns whether the rule is enabled, and the labels and groups of self-hosted runners from the
// configuration, in lower case, in addition to 'self-hosted', which every self-hosted runner has.
func selfHostedRunners(conf any) (bool, map[string]struct{}, error) {
	runners := map[string]struct{}{selfHostedLabel: {}}

	switch value := conf.(type) {
	case bool:
		return value, runners, nil
	case []any:
		for _, entry := range value {
			name, isString := entry.(string)
			if !isString || strings.TrimSpace(name) == "" {
				return false, nil, errValueNotSelfHostedRunners
			}

			runners[strings.ToLower(name)] = struct{}{}
		}

		return true, runners, nil
	default:
		return false, nil, errValueNotSelfHostedRunners
	}
}

// untrustedRunnerTriggers returns the events of the workflow that run it for pull requests and comments from anyone,
// as a part of a message, or an empty string when there are none.
func untrustedRunnerTriggers(
	workflowInstance *workflow.Workflow,
	dotGithub *dotgithub.DotGithub,
) string {
	triggers := []string{}

	for _, event := range untrustedRunnerEvents {
		if workflowInstance.On.HasEvent(event) {
			triggers = append(triggers, "'"+event+"'")
		}
	}

	if workflowInstance.On.WorkflowRun != nil {
		sources := pullRequestSourceWorkflows(workflowInstance.On.WorkflowRun.Workflows, dotGithub)
		if len(sources) > 0 {
			triggers = append(triggers, fmt.Sprintf(
				"'workflow_run' after %s, which runs for pull requests",
				strings.Join(sources, " and "),
			))
		}
	}

	return strings.Join(triggers, " and ")
}

// selfHostedRunner returns the label or the group of a self-hosted runner in 'runs-on' of the job, quoted for
// a message, or an empty string when the job does not run on one. A reference to a matrix variable is checked with
// each of its values.
func selfHostedRunner(job *workflow.Job, runners map[string]struct{}) string {
	for _, label := range runsOnLabels(job.RunsOn, job.Strategy) {
		if _, found := runners[strings.ToLower(label)]; found {
			return "'" + label + "'"
		}
	}

	runsOnMap, isMap := job.RunsOn.(map[any]any)
	if !isMap {
		return ""
	}

	group, isString := runsOnMap["group"].(string)
	if !isString {
		return ""
	}

	if _, found := runners[strings.ToLower(group)]; found {
		return "group '" + group + "'"
	}

	return ""
}

// runsOnLabels returns the labels in 'runs-on': a string, a list, or 'labels' of a map, which is a string or a list.
func runsOnLabels(runsOn any, strategy *workflow.Strategy) []string {
	if runsOnMap, isMap := runsOn.(map[any]any); isMap {
		runsOn = runsOnMap["labels"]
	}

	values := []any{runsOn}
	if list, isList := runsOn.([]any); isList {
		values = list
	}

	labels := []string{}

	for _, value := range values {
		label, isString := value.(string)
		if !isString {
			continue
		}

		matches := regexpMatrixReference.FindStringSubmatch(strings.TrimSpace(label))
		if matches == nil {
			labels = append(labels, label)

			continue
		}

		labels = append(labels, matrixLabels(strategy, matches[1])...)
	}

	return labels
}

// matrixLabels returns the string values of a variable of the matrix, from its list and from 'include', including
// the values in lists of labels.
func matrixLabels(strategy *workflow.Strategy, name string) []string {
	if strategy == nil {
		return nil
	}

	matrix, isMap := strategy.Matrix.(map[any]any)
	if !isMap {
		return nil
	}

	values := []any{}
	if list, isList := matrix[name].([]any); isList {
		values = append(values, list...)
	}

	if include, isList := matrix["include"].([]any); isList {
		for _, entry := range include {
			if entryMap, isEntryMap := entry.(map[any]any); isEntryMap {
				if value, found := entryMap[name]; found {
					values = append(values, value)
				}
			}
		}
	}

	labels := []string{}

	for _, value := range values {
		switch typed := value.(type) {
		case string:
			labels = append(labels, typed)
		case []any:
			for _, item := range typed {
				if label, isString := item.(string); isString {
					labels = append(labels, label)
				}
			}
		}
	}

	return labels
}
