package security

import (
	"strings"
	"testing"

	"octo-linter/internal/dotgithub"
	"octo-linter/internal/linter/ruletest"
)

func TestWorkflowPermissionsWriteAllowedValidate(t *testing.T) {
	t.Parallel()

	rule := WorkflowPermissionsWriteAllowed{}

	confsBad := map[string]any{
		"not a list or map":       4,
		"string":                  "contents",
		"unknown scope":           []any{"content"},
		"not a string scope":      []any{1},
		"map value not a list":    map[any]any{"*": "contents"},
		"map unknown scope":       map[any]any{"*": []any{"pull-request"}},
		"empty key":               map[any]any{"": []any{"contents"}},
		"key without job":         map[any]any{"release.yml:": []any{"contents"}},
		"key without workflow":    map[any]any{":publish": []any{"contents"}},
		"key with two separators": map[any]any{"release.yml:publish:x": []any{"contents"}},
		"key not a string":        map[any]any{1: []any{"contents"}},
	}

	for name, confBad := range confsBad {
		err := rule.Validate(confBad)
		if err == nil {
			t.Errorf("WorkflowPermissionsWriteAllowed.Validate should return error for: %s", name)
		}
	}

	confsGood := map[string]any{
		"empty list": []any{},
		"list":       []any{"pull-requests", "checks", "id-token"},
		"empty map":  map[any]any{},
		"map": map[any]any{
			"*":                   []any{"pull-requests"},
			"release.yml":         []any{"contents"},
			"release:publish":     []any{"packages"},
			"release.yml:publish": []any{},
		},
	}

	for name, confGood := range confsGood {
		err := rule.Validate(confGood)
		if err != nil {
			t.Errorf(
				"WorkflowPermissionsWriteAllowed.Validate should not return error for %s, got: %s",
				name,
				err.Error(),
			)
		}
	}
}

//nolint:funlen
func TestWorkflowPermissionsWriteAllowed(t *testing.T) {
	t.Parallel()

	const (
		workflowFile = "security-permissions-write.yml"
		workflowName = "security-permissions-write"
	)

	allScopes := make([]any, 0, len(knownPermissionScopes))
	for scope := range knownPermissionScopes {
		allScopes = append(allScopes, scope)
	}

	// In security-permissions-write.yml, the following scopes have 'write': 'pull-requests' at the top level,
	// 'checks' in job 'build', 'contents' and 'id-token' in job 'release'. Job 'publish' has 'write-all'.
	// Jobs are reported in alphabetical order.
	tests := []struct {
		name           string
		workflow       string
		conf           any
		compliant      bool
		expectedErrors []string
	}{
		{
			"nothing allowed", workflowFile,
			[]any{},
			false,
			[]string{
				"workflow has 'pull-requests: write'",
				"job 'build' has 'checks: write'",
				"job 'publish' should not use 'permissions: write-all'",
				"job 'release' has 'contents: write'",
				"job 'release' has 'id-token: write'",
			},
		},
		{
			"list", workflowFile,
			[]any{"pull-requests", "checks"},
			false,
			[]string{
				"job 'publish' should not use 'permissions: write-all'",
				"job 'release' has 'contents: write'",
				"job 'release' has 'id-token: write'",
			},
		},
		{
			"workflow exception", workflowFile,
			map[any]any{"*": []any{"pull-requests", "checks"}, workflowFile: []any{"contents"}},
			false,
			[]string{
				"job 'publish' should not use 'permissions: write-all'",
				"job 'release' has 'id-token: write'",
			},
		},
		{
			"job exception, workflow without extension", workflowFile,
			map[any]any{
				"*":                       []any{"pull-requests", "checks"},
				workflowName + ":release": []any{"contents", "id-token"},
			},
			false,
			[]string{"job 'publish' should not use 'permissions: write-all'"},
		},
		{
			"write-all never allowed", workflowFile,
			map[any]any{
				"*":                       []any{"pull-requests", "checks"},
				workflowFile + ":release": []any{"contents", "id-token"},
				workflowFile + ":publish": allScopes,
			},
			false,
			[]string{"job 'publish' should not use 'permissions: write-all'"},
		},
		{
			"exception for another workflow does not apply",
			workflowFile,
			map[any]any{
				"*":         []any{"checks"},
				"other.yml": []any{"pull-requests", "contents", "id-token"},
			},
			false,
			[]string{
				"workflow has 'pull-requests: write'",
				"job 'publish' should not use 'permissions: write-all'",
				"job 'release' has 'contents: write'",
				"job 'release' has 'id-token: write'",
			},
		},
		{
			"job exception does not apply to workflow-level permissions", workflowFile,
			map[any]any{workflowFile + ":build": []any{"pull-requests", "checks"}},
			false,
			[]string{
				"workflow has 'pull-requests: write'",
				"job 'publish' should not use 'permissions: write-all'",
				"job 'release' has 'contents: write'",
				"job 'release' has 'id-token: write'",
			},
		},
		{
			"write-all at the top level", "security-permissions-write-all.yml", allScopes, false,
			[]string{"workflow should not use 'permissions: write-all'"},
		},
		{"valid workflow", "valid-workflow.yml", []any{}, true, []string{}},
	}

	rule := WorkflowPermissionsWriteAllowed{}
	d := ruletest.GetDotGithub()

	for _, test := range tests {
		found := false

		fn := func(f dotgithub.File, _ string) {
			found = true

			compliant, ruleErrors, err := ruletest.Lint(2, rule, test.conf, f, d)
			if err != nil {
				t.Errorf(
					"WorkflowPermissionsWriteAllowed.Lint failed with an error: %s",
					err.Error(),
				)
			}

			if compliant != test.compliant {
				t.Errorf(
					"WorkflowPermissionsWriteAllowed.Lint (%s) returned compliant=%t, expected %t",
					test.name,
					compliant,
					test.compliant,
				)
			}

			if len(ruleErrors) != len(test.expectedErrors) {
				t.Errorf(
					"WorkflowPermissionsWriteAllowed.Lint (%s) sent %d errors, expected %d: %s",
					test.name,
					len(ruleErrors),
					len(test.expectedErrors),
					strings.Join(ruleErrors, "|"),
				)

				return
			}

			for i, expectedError := range test.expectedErrors {
				if !strings.Contains(ruleErrors[i], expectedError) {
					t.Errorf(
						"WorkflowPermissionsWriteAllowed.Lint (%s) error %d is '%s', expected it to contain '%s'",
						test.name,
						i,
						ruleErrors[i],
						expectedError,
					)
				}
			}
		}

		ruletest.Workflow(d, test.workflow, fn)

		if !found {
			t.Errorf("test workflow %s not found", test.workflow)
		}
	}
}
