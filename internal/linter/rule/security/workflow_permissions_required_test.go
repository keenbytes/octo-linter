package security

import (
	"strings"
	"testing"

	"octo-linter/internal/dotgithub"
	"octo-linter/internal/linter/ruletest"
)

func TestWorkflowPermissionsRequiredValidate(t *testing.T) {
	t.Parallel()

	rule := WorkflowPermissionsRequired{}

	for _, confBad := range []any{4, "jobs", "", []any{"workflow"}} {
		err := rule.Validate(confBad)
		if err == nil {
			t.Errorf(
				"WorkflowPermissionsRequired.Validate should return error when conf is %v",
				confBad,
			)
		}
	}

	for _, confGood := range []any{true, false, "workflow", "job", "workflow-or-job"} {
		err := rule.Validate(confGood)
		if err != nil {
			t.Errorf(
				"WorkflowPermissionsRequired.Validate should not return error when conf is %v",
				confGood,
			)
		}
	}
}

func TestWorkflowPermissionsRequired(t *testing.T) {
	t.Parallel()

	tests := []struct {
		workflow       string
		conf           any
		compliant      bool
		expectedErrors int
	}{
		{"security-permissions-missing.yml", true, false, 1},
		{"security-permissions-missing.yml", "workflow-or-job", false, 1},
		{"security-permissions-missing.yml", "job", false, 1},
		{"security-permissions-missing.yml", "workflow", false, 1},
		{"security-permissions-missing.yml", false, true, 0},

		{"security-permissions-workflow-level.yml", "workflow-or-job", true, 0},
		{"security-permissions-workflow-level.yml", "workflow", true, 0},
		{"security-permissions-workflow-level.yml", "job", false, 2},

		{"security-permissions-job-level.yml", "workflow-or-job", true, 0},
		{"security-permissions-job-level.yml", "job", true, 0},
		{"security-permissions-job-level.yml", "workflow", false, 1},

		{"valid-workflow.yml", true, true, 0},
	}

	rule := WorkflowPermissionsRequired{}
	d := ruletest.GetDotGithub()

	for _, test := range tests {
		found := false

		fn := func(f dotgithub.File, _ string) {
			found = true

			compliant, ruleErrors, err := ruletest.Lint(2, rule, test.conf, f, d)
			if err != nil {
				t.Errorf("WorkflowPermissionsRequired.Lint failed with an error: %s", err.Error())
			}

			if compliant != test.compliant {
				t.Errorf(
					"WorkflowPermissionsRequired.Lint on %s with conf %v returned compliant=%t, expected %t",
					test.workflow,
					test.conf,
					compliant,
					test.compliant,
				)
			}

			if len(ruleErrors) != test.expectedErrors {
				t.Errorf(
					"WorkflowPermissionsRequired.Lint on %s with conf %v sent %d errors, expected %d: %s",
					test.workflow,
					test.conf,
					len(ruleErrors),
					test.expectedErrors,
					strings.Join(ruleErrors, "|"),
				)
			}
		}

		ruletest.Workflow(d, test.workflow, fn)

		if !found {
			t.Errorf("test workflow %s not found", test.workflow)
		}
	}
}
