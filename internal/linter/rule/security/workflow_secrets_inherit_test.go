package security

import (
	"strings"
	"testing"

	"octo-linter/internal/dotgithub"
	"octo-linter/internal/linter/ruletest"
)

func TestWorkflowSecretsInheritAllowedForValidate(t *testing.T) {
	t.Parallel()

	rule := WorkflowSecretsInheritAllowedFor{}

	for _, confBad := range []any{true, "./.github/workflows/reusable.yml", []any{1}} {
		err := rule.Validate(confBad)
		if err == nil {
			t.Errorf(
				"WorkflowSecretsInheritAllowedFor.Validate should return error when conf is %v",
				confBad,
			)
		}
	}

	for _, confGood := range []any{[]any{}, []any{"./.github/workflows/reusable.yml"}} {
		err := rule.Validate(confGood)
		if err != nil {
			t.Errorf(
				"WorkflowSecretsInheritAllowedFor.Validate should not return error when conf is %v",
				confGood,
			)
		}
	}
}

func TestWorkflowSecretsInheritAllowedFor(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		workflow       string
		conf           []any
		compliant      bool
		expectedErrors int
	}{
		{"nothing allowed", "security-secrets-inherit.yml", []any{}, false, 2},
		{
			"local allowed", "security-secrets-inherit.yml",
			[]any{"./.github/workflows/reusable.yml"},
			false, 1,
		},
		{
			"all allowed, external without ref",
			"security-secrets-inherit.yml",
			[]any{
				"./.github/workflows/reusable.yml",
				"external-org/repo/.github/workflows/deploy.yml",
			},
			true,
			0,
		},
		{
			"all allowed, external with matching ref",
			"security-secrets-inherit.yml",
			[]any{
				"./.github/workflows/reusable.yml",
				"external-org/repo/.github/workflows/deploy.yml@v1",
			},
			true,
			0,
		},
		{
			"external with other ref",
			"security-secrets-inherit.yml",
			[]any{
				"./.github/workflows/reusable.yml",
				"external-org/repo/.github/workflows/deploy.yml@v2",
			},
			false,
			1,
		},
		{"valid workflow", "valid-workflow.yml", []any{}, true, 0},
	}

	rule := WorkflowSecretsInheritAllowedFor{}
	d := ruletest.GetDotGithub()

	for _, test := range tests {
		found := false

		fn := func(f dotgithub.File, _ string) {
			found = true

			compliant, ruleErrors, err := ruletest.Lint(2, rule, test.conf, f, d)
			if err != nil {
				t.Errorf(
					"WorkflowSecretsInheritAllowedFor.Lint failed with an error: %s",
					err.Error(),
				)
			}

			if compliant != test.compliant {
				t.Errorf(
					"WorkflowSecretsInheritAllowedFor.Lint (%s) returned compliant=%t, expected %t",
					test.name, compliant, test.compliant,
				)
			}

			if len(ruleErrors) != test.expectedErrors {
				t.Errorf(
					"WorkflowSecretsInheritAllowedFor.Lint (%s) sent %d errors, expected %d: %s",
					test.name, len(ruleErrors), test.expectedErrors, strings.Join(ruleErrors, "|"),
				)
			}
		}

		ruletest.Workflow(d, test.workflow, fn)

		if !found {
			t.Errorf("test workflow %s not found", test.workflow)
		}
	}
}
