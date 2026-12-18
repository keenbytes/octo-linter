package security

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"octo-linter/internal/dotgithub"
	"octo-linter/internal/linter/glitch"
	"octo-linter/internal/linter/rule"
	"octo-linter/internal/workflow"
)

// allowedEverywhere is the configuration key for the scopes allowed in all workflows.
const allowedEverywhere = "*"

// WorkflowPermissionsWriteAllowed checks whether 'permissions' set to 'write' only the scopes allowed in the
// configuration. 'permissions: write-all' is never allowed.
//
// The configuration is either a list of scopes allowed everywhere, or a map with exceptions, where a key is:
//   - '*' for all workflows,
//   - a workflow file name, with or without the extension, e.g. 'release.yml',
//   - a workflow file name and a job, separated by ':', e.g. 'release.yml:publish'.
//
// The scopes allowed for a job are the sum of the ones for '*', its workflow and the job itself. The workflow-level
// 'permissions' apply to all jobs, so they are checked only against '*' and the workflow's entry.
type WorkflowPermissionsWriteAllowed struct{}

// ConfigName returns the name of the rule as defined in the configuration file.
func (r WorkflowPermissionsWriteAllowed) ConfigName(int) string {
	return "security__workflow_permissions_write_allowed"
}

// FileType returns an integer that specifies the file types (action and/or workflow) the rule targets.
func (r WorkflowPermissionsWriteAllowed) FileType() int {
	return rule.DotGithubFileTypeWorkflow
}

// Validate checks whether the given value is valid for this rule's configuration.
func (r WorkflowPermissionsWriteAllowed) Validate(conf any) error {
	_, err := r.allowedScopes(conf)

	return err
}

// Lint runs a rule with the specified configuration on a dotgithub.File (action or workflow),
// reports any errors via the given channel, and returns whether the file is compliant.
func (r WorkflowPermissionsWriteAllowed) Lint(
	conf any,
	file dotgithub.File,
	_ *dotgithub.DotGithub,
	chErrors chan<- glitch.Glitch,
) (bool, error) {
	allowed, err := r.allowedScopes(conf)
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

	workflowKeys := []string{
		allowedEverywhere,
		workflowInstance.FileName,
		workflowInstance.DisplayName,
	}

	compliant := r.lintPermissions(
		workflowInstance,
		workflowInstance.Permissions,
		allowed.union(workflowKeys...),
		"workflow",
		[]any{"permissions"},
		chErrors,
	)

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

		jobAllowed := allowed.union(
			append(
				workflowKeys,
				workflowInstance.FileName+":"+jobName,
				workflowInstance.DisplayName+":"+jobName,
			)...,
		)

		jobCompliant := r.lintPermissions(
			workflowInstance,
			job.Permissions,
			jobAllowed,
			fmt.Sprintf("job '%s'", jobName),
			[]any{"jobs", jobName, "permissions"},
			chErrors,
		)
		if !jobCompliant {
			compliant = false
		}
	}

	return compliant, nil
}

func (r WorkflowPermissionsWriteAllowed) lintPermissions(
	workflowInstance *workflow.Workflow,
	permissions any,
	allowed map[string]struct{},
	subject string,
	permissionsPath []any,
	chErrors chan<- glitch.Glitch,
) bool {
	scopes, isWriteAll := writeScopes(permissions)

	if isWriteAll {
		r.report(
			workflowInstance,
			subject+" should not use 'permissions: write-all'; list only the scopes it needs",
			workflowInstance.Line(permissionsPath...),
			chErrors,
		)

		return false
	}

	compliant := true

	for _, scope := range scopes {
		if _, isAllowed := allowed[scope]; isAllowed {
			continue
		}

		r.report(
			workflowInstance,
			fmt.Sprintf("%s has '%s: write', which is not allowed", subject, scope),
			workflowInstance.Line(append(slices.Clone(permissionsPath), scope)...),
			chErrors,
		)

		compliant = false
	}

	return compliant
}

func (r WorkflowPermissionsWriteAllowed) report(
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

// scopesByKey maps a configuration key ('*', a workflow or a workflow and a job) to the scopes allowed for it.
type scopesByKey map[string][]string

// union returns the scopes allowed for any of the given keys.
func (s scopesByKey) union(keys ...string) map[string]struct{} {
	scopes := map[string]struct{}{}

	for _, key := range keys {
		for _, scope := range s[key] {
			scopes[scope] = struct{}{}
		}
	}

	return scopes
}

// allowedScopes parses the configuration value: a list of scopes, or a map of keys to lists of scopes.
func (r WorkflowPermissionsWriteAllowed) allowedScopes(conf any) (scopesByKey, error) {
	switch confValue := conf.(type) {
	case []any:
		scopes, err := r.scopeList(confValue)
		if err != nil {
			return nil, err
		}

		return scopesByKey{allowedEverywhere: scopes}, nil
	case map[any]any:
		allowed := scopesByKey{}

		for keyInterface, scopesInterface := range confValue {
			key, keyIsString := keyInterface.(string)
			if !keyIsString || !r.isValidKey(key) {
				return nil, fmt.Errorf("%w: %v", errInvalidPermissionsKey, keyInterface)
			}

			scopeList, scopesIsList := scopesInterface.([]any)
			if !scopesIsList {
				return nil, fmt.Errorf("%w: '%s'", errValueNotStringArrayForKey, key)
			}

			scopes, err := r.scopeList(scopeList)
			if err != nil {
				return nil, err
			}

			allowed[key] = scopes
		}

		return allowed, nil
	default:
		return nil, errValueNotStringArrayOrMap
	}
}

func (r WorkflowPermissionsWriteAllowed) scopeList(vals []any) ([]string, error) {
	scopes := make([]string, 0, len(vals))

	for _, v := range vals {
		scope, ok := v.(string)
		if !ok {
			return nil, errValueNotStringArray
		}

		if _, isKnown := knownPermissionScopes[scope]; !isKnown {
			return nil, fmt.Errorf("%w: '%s'", errUnknownPermissionScope, scope)
		}

		scopes = append(scopes, scope)
	}

	return scopes, nil
}

// isValidKey checks whether the key is '*', a workflow, or a workflow and a job.
func (r WorkflowPermissionsWriteAllowed) isValidKey(key string) bool {
	if key == allowedEverywhere {
		return true
	}

	workflowName, jobName, hasJob := strings.Cut(key, ":")
	if workflowName == "" {
		return false
	}

	return !hasJob || (jobName != "" && !strings.Contains(jobName, ":"))
}
