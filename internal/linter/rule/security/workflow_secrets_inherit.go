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

const secretsInherit = "inherit"

// WorkflowSecretsInheritAllowedFor checks whether jobs calling a reusable workflow use 'secrets: inherit', which
// passes all the caller's secrets to the called workflow. It is allowed only for the called workflows listed in
// the configuration. An entry with '@' must match the job's 'uses' exactly; an entry without '@' matches any ref.
// An empty list does not allow 'secrets: inherit' at all.
type WorkflowSecretsInheritAllowedFor struct{}

// ConfigName returns the name of the rule as defined in the configuration file.
func (r WorkflowSecretsInheritAllowedFor) ConfigName(int) string {
	return "security__workflow_secrets_inherit_allowed_for"
}

// FileType returns an integer that specifies the file types (action and/or workflow) the rule targets.
func (r WorkflowSecretsInheritAllowedFor) FileType() int {
	return rule.DotGithubFileTypeWorkflow
}

// Validate checks whether the given value is valid for this rule's configuration.
func (r WorkflowSecretsInheritAllowedFor) Validate(conf any) error {
	_, err := r.allowedList(conf)

	return err
}

// Lint runs a rule with the specified configuration on a dotgithub.File (action or workflow),
// reports any errors via the given channel, and returns whether the file is compliant.
func (r WorkflowSecretsInheritAllowedFor) Lint(
	conf any,
	file dotgithub.File,
	_ *dotgithub.DotGithub,
	chErrors chan<- glitch.Glitch,
) (bool, error) {
	allowed, err := r.allowedList(conf)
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

	jobNames := make([]string, 0, len(workflowInstance.Jobs))

	for jobName, job := range workflowInstance.Jobs {
		if job == nil {
			continue
		}

		secrets, isString := job.Secrets.(string)
		if !isString || secrets != secretsInherit || r.isAllowed(job.Uses, allowed) {
			continue
		}

		jobNames = append(jobNames, jobName)
	}

	sort.Strings(jobNames)

	for _, jobName := range jobNames {
		chErrors <- glitch.Glitch{
			Path: workflowInstance.Path,
			Name: workflowInstance.DisplayName,
			Type: rule.DotGithubFileTypeWorkflow,
			ErrText: fmt.Sprintf(
				"job '%s' should not use 'secrets: inherit' when calling '%s'; pass only the secrets it needs",
				jobName,
				workflowInstance.Jobs[jobName].Uses,
			),
			RuleName: r.ConfigName(0),
			IsError:  false,
			Line:     workflowInstance.Line("jobs", jobName, "secrets"),
		}
	}

	return len(jobNames) == 0, nil
}

func (r WorkflowSecretsInheritAllowedFor) isAllowed(uses string, allowed []string) bool {
	usesWithoutRef, _, _ := strings.Cut(uses, "@")

	for _, entry := range allowed {
		if entry == uses {
			return true
		}

		if !strings.Contains(entry, "@") && entry == usesWithoutRef {
			return true
		}
	}

	return false
}

func (r WorkflowSecretsInheritAllowedFor) allowedList(conf any) ([]string, error) {
	vals, ok := conf.([]any)
	if !ok {
		return nil, errValueNotStringArray
	}

	allowed := make([]string, 0, len(vals))

	for _, v := range vals {
		entry, ok := v.(string)
		if !ok {
			return nil, errValueNotStringArray
		}

		allowed = append(allowed, entry)
	}

	return allowed, nil
}
