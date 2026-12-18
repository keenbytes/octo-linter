package security

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"octo-linter/internal/dotgithub"
	"octo-linter/internal/linter/glitch"
	"octo-linter/internal/linter/rule"
	"octo-linter/internal/workflow"
)

// regexpWorkflowRunRef matches references to the code that a 'workflow_run' event was triggered for, and to the code
// of a pull request.
var regexpWorkflowRunRef = regexp.MustCompile(
	`(?i)(workflow_run\.(head_sha|head_branch|head_commit\.id|` +
		`head_repository\.(full_name|clone_url|ssh_url|git_url))\b|` + pullRequestRefPattern + `)`,
)

// pullRequestEvents are the events that run a workflow for pull requests from forks.
//
//nolint:gochecknoglobals
var pullRequestEvents = []string{"pull_request", "pull_request_target"}

// WorkflowRunCodeRun checks for jobs in workflows triggered by 'workflow_run', which have the secrets and write
// permissions of the repository, that check out and run the code of the workflow run that triggered them, when
// that workflow runs for pull requests. Anyone can open a pull request from a fork, so the code can do anything
// with the secrets.
type WorkflowRunCodeRun struct{}

// ConfigName returns the name of the rule as defined in the configuration file.
func (r WorkflowRunCodeRun) ConfigName(int) string {
	return "security__workflow_on_workflow_run_no_pr_code_run"
}

// FileType returns an integer that specifies the file types (action and/or workflow) the rule targets.
func (r WorkflowRunCodeRun) FileType() int {
	return rule.DotGithubFileTypeWorkflow
}

// Validate checks whether the given value is valid for this rule's configuration.
func (r WorkflowRunCodeRun) Validate(conf any) error {
	if _, ok := conf.(bool); !ok {
		return errValueNotBool
	}

	return nil
}

// Lint runs a rule with the specified configuration on a dotgithub.File (action or workflow),
// reports any errors via the given channel, and returns whether the file is compliant.
func (r WorkflowRunCodeRun) Lint(
	conf any,
	file dotgithub.File,
	dotGithub *dotgithub.DotGithub,
	chErrors chan<- glitch.Glitch,
) (bool, error) {
	err := r.Validate(conf)
	if err != nil {
		return false, err
	}

	if file.GetType() != rule.DotGithubFileTypeWorkflow ||
		!conf.(bool) { //nolint:forcetypeassert // checked in Validate
		return true, nil
	}

	workflowInstance, ok := file.(*workflow.Workflow)
	if !ok {
		return false, errFileInvalidType
	}

	if workflowInstance.On == nil || workflowInstance.On.WorkflowRun == nil {
		return true, nil
	}

	sources := pullRequestSourceWorkflows(workflowInstance.On.WorkflowRun.Workflows, dotGithub)
	if len(sources) == 0 {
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

		message, checkoutIndex := pullRequestCodeRunMessage(
			job.Steps,
			[]map[string]string{workflowInstance.Env, job.Env},
			regexpWorkflowRunRef,
			"the workflow run",
		)
		if message == "" {
			continue
		}

		compliant = false

		chErrors <- glitch.Glitch{
			Path: workflowInstance.Path,
			Name: workflowInstance.DisplayName,
			Type: rule.DotGithubFileTypeWorkflow,
			ErrText: fmt.Sprintf(
				"job '%s' runs on 'workflow_run' after %s, which runs for pull requests, with the secrets and "+
					"write permissions of the repository, and %s; anyone can open a pull request with code that "+
					"steals them, so run the code in the workflow triggered by 'pull_request' instead",
				jobName,
				strings.Join(sources, " and "),
				message,
			),
			RuleName: r.ConfigName(rule.DotGithubFileTypeWorkflow),
			IsError:  false,
			Line:     workflowInstance.Line("jobs", jobName, "steps", checkoutIndex),
		}
	}

	return compliant, nil
}

// pullRequestSourceWorkflows returns the workflows, from the names in 'workflow_run.workflows', that run for pull
// requests, quoted for a message. Workflows that are not found are skipped.
func pullRequestSourceWorkflows(names []string, dotGithub *dotgithub.DotGithub) []string {
	if dotGithub == nil {
		return nil
	}

	sources := []string{}

	for _, name := range names {
		source := findWorkflowByName(name, dotGithub)
		if source == nil || source.On == nil {
			continue
		}

		if slices.ContainsFunc(pullRequestEvents, source.On.HasEvent) {
			sources = append(sources, fmt.Sprintf("'%s' (%s)", name, source.FileName))
		}
	}

	return sources
}

// findWorkflowByName returns the workflow with the given name. GitHub names a workflow without 'name' after the path
// of its file, so the path and the file name are checked too.
func findWorkflowByName(name string, dotGithub *dotgithub.DotGithub) *workflow.Workflow {
	fileNames := make([]string, 0, len(dotGithub.Workflows))
	for fileName := range dotGithub.Workflows {
		fileNames = append(fileNames, fileName)
	}

	sort.Strings(fileNames)

	for _, fileName := range fileNames {
		candidate := dotGithub.Workflows[fileName]
		if candidate == nil {
			continue
		}

		if candidate.Name != "" {
			if candidate.Name == name {
				return candidate
			}

			continue
		}

		if name == candidate.FileName || filepath.Base(name) == candidate.FileName {
			return candidate
		}
	}

	return nil
}
