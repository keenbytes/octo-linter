package security

import (
	"strings"
	"testing"

	"octo-linter/internal/dotgithub"
	"octo-linter/internal/linter/ruletest"
)

func TestWorkflowPullRequestCodeRunValidate(t *testing.T) {
	t.Parallel()

	rule := WorkflowPullRequestCodeRun{}

	if rule.Validate(4) == nil {
		t.Error("WorkflowPullRequestCodeRun.Validate should return error when conf is not bool")
	}

	if rule.Validate(true) != nil {
		t.Error("WorkflowPullRequestCodeRun.Validate should not return error when conf is bool")
	}
}

func TestWorkflowPullRequestCodeRun(t *testing.T) {
	t.Parallel()

	tests := map[string][]string{
		"security-pr-code-run-target.yml": {
			"job 'checkout-head-ref-local-action' runs on 'pull_request_target' with the secrets and write " +
				"permissions of the repository, and step 'Checkout fork' checks out the code of the pull request, " +
				"and step 'Build' runs it;",
			"job 'checkout-head-sha' runs on 'pull_request_target' with the secrets and write permissions of the " +
				"repository, and step 'checkout' checks out the code of the pull request, and step 'install' runs it;",
			"job 'checkout-merge-ref' runs on 'pull_request_target' with the secrets and write permissions of the " +
				"repository, and step #1 checks out the code of the pull request, and step #2 runs it;",
			"job 'gh-pr-checkout' runs on 'pull_request_target' with the secrets and write permissions of the " +
				"repository, and step 'checkout-and-test' checks out the code of the pull request and runs it;",
			"job 'git-env-ref' runs on 'pull_request_target' with the secrets and write permissions of the " +
				"repository, and step 'fetch' checks out the code of the pull request, and step 'test' runs it;",
			"job 'git-fetch-then-run' runs on 'pull_request_target' with the secrets and write permissions of the " +
				"repository, and step 'fetch' checks out the code of the pull request, and step 'test' runs it;",
		},
		"security-pr-code-run-comment.yml": {
			"job 'test-on-comment' runs on 'issue_comment' with the secrets and write permissions of the " +
				"repository, and step #1 checks out the code of the pull request, and step #2 runs it;",
		},
		"security-pr-code-run-safe.yml": {},
		"valid-workflow.yml":            {},
	}

	d := ruletest.GetDotGithub()
	rule := WorkflowPullRequestCodeRun{}

	for file, expected := range tests {
		found := false

		ruletest.Workflow(d, file, func(f dotgithub.File, _ string) {
			found = true

			compliant, ruleErrors, err := ruletest.Lint(2, rule, true, f, d)
			if err != nil {
				t.Errorf(
					"WorkflowPullRequestCodeRun.Lint on %s failed with an error: %s",
					file,
					err.Error(),
				)
			}

			if compliant != (len(expected) == 0) {
				t.Errorf(
					"WorkflowPullRequestCodeRun.Lint on %s returned compliant=%v",
					file,
					compliant,
				)
			}

			if len(ruleErrors) != len(expected) {
				t.Errorf(
					"WorkflowPullRequestCodeRun.Lint on %s sent %d errors, expected %d:\n%s",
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

func TestWorkflowPullRequestCodeRunDisabled(t *testing.T) {
	t.Parallel()

	d := ruletest.GetDotGithub()

	ruletest.Workflow(d, "security-pr-code-run-target.yml", func(f dotgithub.File, _ string) {
		compliant, ruleErrors, err := ruletest.Lint(2, WorkflowPullRequestCodeRun{}, false, f, d)
		if err != nil || !compliant || len(ruleErrors) > 0 {
			t.Errorf(
				"WorkflowPullRequestCodeRun.Lint with false should do nothing, got: %v %v",
				err,
				ruleErrors,
			)
		}
	})
}
