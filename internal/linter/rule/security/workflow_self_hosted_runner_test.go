package security

import (
	"strings"
	"testing"

	"octo-linter/internal/dotgithub"
	"octo-linter/internal/linter/ruletest"
)

func TestWorkflowSelfHostedRunnerValidate(t *testing.T) {
	t.Parallel()

	rule := WorkflowSelfHostedRunner{}

	for _, conf := range []any{true, false, []any{}, []any{"gpu", "build-runners"}} {
		if err := rule.Validate(conf); err != nil {
			t.Errorf(
				"WorkflowSelfHostedRunner.Validate(%v) returned an error: %s",
				conf,
				err.Error(),
			)
		}
	}

	for _, conf := range []any{"self-hosted", 1, []any{1}, []any{""}, map[any]any{"gpu": true}} {
		if rule.Validate(conf) == nil {
			t.Errorf("WorkflowSelfHostedRunner.Validate(%v) should return an error", conf)
		}
	}
}

func TestWorkflowSelfHostedRunner(t *testing.T) {
	t.Parallel()

	triggers := "and the workflow runs on 'pull_request' and 'issue_comment'; in a public repository"

	tests := map[string]struct {
		file     string
		conf     any
		expected []string
	}{
		"self-hosted label": {
			file: "security-self-hosted.yml",
			conf: true,
			expected: []string{
				"job 'label' runs on a self-hosted runner ('self-hosted'), " + triggers,
				"job 'labels' runs on a self-hosted runner ('self-hosted'), ",
				"job 'matrix' runs on a self-hosted runner ('self-hosted'), ",
			},
		},
		"labels and groups from the config": {
			file: "security-self-hosted.yml",
			conf: []any{"GPU", "build-runners"},
			expected: []string{
				"job 'custom-label' runs on a self-hosted runner ('gpu'), ",
				"job 'group' runs on a self-hosted runner (group 'build-runners'), ",
				"job 'label' runs on a self-hosted runner ('self-hosted'), ",
				"job 'labels' runs on a self-hosted runner ('self-hosted'), ",
				"job 'matrix' runs on a self-hosted runner ('self-hosted'), ",
			},
		},
		"workflow_run after a workflow on pull requests": {
			file: "security-self-hosted-workflow-run.yml",
			conf: true,
			expected: []string{
				"job 'main' runs on a self-hosted runner ('self-hosted'), and the workflow runs on 'workflow_run' " +
					"after 'Self-hosted runners' (security-self-hosted.yml), which runs for pull requests;",
			},
		},
		"push and workflow_dispatch": {
			file:     "security-self-hosted-push.yml",
			conf:     true,
			expected: nil,
		},
		"disabled": {
			file:     "security-self-hosted.yml",
			conf:     false,
			expected: nil,
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			d := ruletest.GetDotGithub()

			ruletest.Workflow(d, test.file, func(f dotgithub.File, _ string) {
				compliant, ruleErrors, err := ruletest.Lint(
					2,
					WorkflowSelfHostedRunner{},
					test.conf,
					f,
					d,
				)
				if err != nil {
					t.Fatalf("WorkflowSelfHostedRunner.Lint failed with an error: %s", err.Error())
				}

				if compliant != (len(test.expected) == 0) || len(ruleErrors) != len(test.expected) {
					t.Errorf(
						"WorkflowSelfHostedRunner.Lint should send %d errors, sent:\n%s",
						len(test.expected),
						strings.Join(ruleErrors, "\n"),
					)

					return
				}

				for index, expected := range test.expected {
					if !strings.Contains(ruleErrors[index], expected) {
						t.Errorf("error should contain %q, got %q", expected, ruleErrors[index])
					}
				}
			})
		})
	}
}
