package security

import (
	"strings"
	"testing"

	"octo-linter/internal/dotgithub"
	"octo-linter/internal/linter/ruletest"
)

func TestWorkflowRunCodeRunValidate(t *testing.T) {
	t.Parallel()

	rule := WorkflowRunCodeRun{}

	if rule.Validate(4) == nil {
		t.Error("WorkflowRunCodeRun.Validate should return error when conf is not bool")
	}

	if rule.Validate(true) != nil {
		t.Error("WorkflowRunCodeRun.Validate should not return error when conf is bool")
	}
}

func TestWorkflowRunCodeRun(t *testing.T) {
	t.Parallel()

	const after = "runs on 'workflow_run' after 'Security PR code run on pull_request' " +
		"(security-pr-code-run-safe.yml), which runs for pull requests, with the secrets and write permissions " +
		"of the repository, and "

	tests := map[string][]string{
		"security-workflow-run-code-run.yml": {
			"job 'checkout-fork-repository' " + after +
				"step 'checkout' checks out the code of the workflow run, and step 'build' runs it;",
			"job 'checkout-head-sha' " + after +
				"step 'checkout' checks out the code of the workflow run, and step 'install' runs it;",
			"job 'git-fetch-env' " + after +
				"step 'fetch-and-test' checks out the code of the workflow run and runs it;",
			"job 'workflow-env-ref' " + after +
				"step 'checkout-and-build' checks out the code of the workflow run and runs it;",
		},
		"security-workflow-run-code-run-push.yml": {},
		"security-pr-code-run-target.yml":         {},
		"valid-workflow.yml":                      {},
	}

	d := ruletest.GetDotGithub()
	rule := WorkflowRunCodeRun{}

	for file, expected := range tests {
		found := false

		ruletest.Workflow(d, file, func(f dotgithub.File, _ string) {
			found = true

			compliant, ruleErrors, err := ruletest.Lint(2, rule, true, f, d)
			if err != nil {
				t.Errorf(
					"WorkflowRunCodeRun.Lint on %s failed with an error: %s",
					file,
					err.Error(),
				)
			}

			if compliant != (len(expected) == 0) {
				t.Errorf("WorkflowRunCodeRun.Lint on %s returned compliant=%v", file, compliant)
			}

			if len(ruleErrors) != len(expected) {
				t.Errorf(
					"WorkflowRunCodeRun.Lint on %s sent %d errors, expected %d:\n%s",
					file,
					len(ruleErrors),
					len(expected),
					strings.Join(ruleErrors, "\n"),
				)

				return
			}

			for i, expectedError := range expected {
				if !strings.Contains(ruleErrors[i], expectedError) {
					t.Errorf(
						"error %d on %s is:\n%s\nexpected it to contain:\n%s",
						i,
						file,
						ruleErrors[i],
						expectedError,
					)
				}
			}
		})

		if !found {
			t.Errorf("test file %s not found", file)
		}
	}
}

func TestFindWorkflowByName(t *testing.T) {
	t.Parallel()

	d := ruletest.GetDotGithub()

	tests := map[string]string{
		"Security PR code run on pull_request": "security-pr-code-run-safe.yml",
		"Does not exist":                       "",
		"security-pr-code-run-safe.yml":        "",
	}

	for name, expected := range tests {
		found := findWorkflowByName(name, d)

		switch {
		case expected == "" && found != nil:
			t.Errorf("findWorkflowByName(%q) found %s, expected nothing", name, found.FileName)
		case expected != "" && (found == nil || found.FileName != expected):
			t.Errorf("findWorkflowByName(%q) = %v, expected %s", name, found, expected)
		}
	}
}
