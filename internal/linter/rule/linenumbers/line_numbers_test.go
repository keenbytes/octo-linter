// Package linenumbers_test checks that rules report the lines of their findings in the fixtures in tests/rules.
package linenumbers_test

import (
	"strings"
	"testing"

	"octo-linter/internal/dotgithub"
	"octo-linter/internal/linter/rule"
	"octo-linter/internal/linter/rule/dependencies"
	"octo-linter/internal/linter/rule/naming"
	"octo-linter/internal/linter/rule/refvars"
	"octo-linter/internal/linter/rule/runners"
	"octo-linter/internal/linter/rule/security"
	"octo-linter/internal/linter/rule/usedactions"
	"octo-linter/internal/linter/ruletest"
)

// TestLineNumbers runs rules on fixtures and checks the line of the finding whose message contains the given
// text. The lines point to the part of the file that the message is about, e.g. to the line of a multi-line
// script with the reported command.
func TestLineNumbers(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		rule     rule.Rule
		conf     any
		workflow string
		action   string
		message  string
		want     int
	}{
		{
			name:     "runs-on",
			rule:     runners.NotLatest{},
			conf:     true,
			workflow: "runners-not-latest.yml",
			action:   "",
			message:  "job 'job1'",
			want:     5,
		},
		{
			name:     "reference in double quotes in a multi-line script",
			rule:     refvars.NotInDoubleQuotes{FileTypeRequired: "workflow"},
			conf:     true,
			workflow: "refvars-not-in-double-quotes.yml",
			action:   "",
			message:  "VARIABLE_THAT_CAN_BE_EXECUTED",
			want:     12,
		},
		{
			name:     "reference to a step output found in the text of the file",
			rule:     dependencies.ActionReferencedStepOutputExists{},
			conf:     true,
			action:   "dependencies-action-referenced-step-output-exists",
			workflow: "",
			message:  "step 'step-2' output 'non-existing-output'",
			want:     22,
		},
		{
			name:     "untrusted input in a multi-line script",
			rule:     security.UntrustedInputInterpolation{FileTypeRequired: "workflow"},
			conf:     true,
			workflow: "security-untrusted-input.yml",
			action:   "",
			message:  "head.ref",
			want:     17,
		},
		{
			name:     "untrusted input in the script of github-script",
			rule:     security.UntrustedInputInterpolation{FileTypeRequired: "action"},
			conf:     true,
			action:   "security-untrusted-input",
			workflow: "",
			message:  "comment.body",
			want:     12,
		},
		{
			name: "command quoted in the message without the quotes of the script",
			rule: security.RunSecretLeaks{
				Check:            security.CheckTransform,
				FileTypeRequired: "workflow",
			},
			conf:     true,
			workflow: "security-run-secret-leaks.yml",
			action:   "",
			message:  "jq -r .password",
			want:     131,
		},
		{
			name: "shell of the step",
			rule: security.RunSecretLeaks{
				Check:            security.CheckXtrace,
				FileTypeRequired: "workflow",
			},
			conf:     true,
			workflow: "security-run-secret-leaks.yml",
			action:   "",
			message:  "shell 'bash -x {0}'",
			want:     68,
		},
		{
			name:     "job in a list in 'needs'",
			rule:     dependencies.WorkflowNeedsWithExistingJobs{},
			conf:     true,
			workflow: "dependencies-workflow-needs-with-existing-jobs.yml",
			action:   "",
			message:  "non-existing-job4",
			want:     8,
		},
		{
			name:     "'uses' of a step",
			rule:     usedactions.MustBePinned{FileTypeRequired: "workflow"},
			conf:     "sha",
			workflow: "usedactions-pinned.yml",
			action:   "",
			message:  "golangci/golangci-lint-action@v6",
			want:     14,
		},
		{
			name:     "input in 'with' of a step",
			rule:     usedactions.ValidInputs{FileTypeRequired: "workflow"},
			conf:     true,
			workflow: "usedactions-valid-inputs.yml",
			action:   "",
			message:  "step 3 called action non-existing input",
			want:     17,
		},
		{
			name:     "scope in 'permissions' of a job",
			rule:     security.WorkflowPermissionsWriteAllowed{},
			conf:     []any{"pull-requests"},
			workflow: "security-permissions-write.yml",
			action:   "",
			message:  "'id-token: write'",
			want:     18,
		},
		{
			name:     "step that checks out the code of a pull request",
			rule:     security.WorkflowPullRequestCodeRun{},
			conf:     true,
			workflow: "security-pr-code-run-target.yml",
			action:   "",
			message:  "job 'checkout-head-sha'",
			want:     11,
		},
		{
			name:     "input name of an action",
			rule:     naming.Action{Field: naming.ActionFieldInputName},
			conf:     "dash-case",
			workflow: "",
			action:   "naming-action",
			message:  "input 'INVALID_INPUT_4'",
			want:     8,
		},
	}

	dotGithub := ruletest.GetDotGithub()

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			check := func(file dotgithub.File, _ string) {
				_, glitches, err := ruletest.LintGlitches(2, test.rule, test.conf, file, dotGithub)
				if err != nil {
					t.Fatalf("lint returned an error: %s", err.Error())
				}

				for _, finding := range glitches {
					if strings.Contains(finding.ErrText, test.message) {
						if finding.Line != test.want {
							t.Errorf(
								"line of %q is %d, want %d",
								finding.ErrText,
								finding.Line,
								test.want,
							)
						}

						return
					}
				}

				t.Errorf("no finding contains %q", test.message)
			}

			checked := false
			checkOnce := func(file dotgithub.File, name string) {
				checked = true

				check(file, name)
			}

			if test.workflow != "" {
				ruletest.Workflow(dotGithub, test.workflow, checkOnce)
			} else {
				ruletest.Action(dotGithub, test.action, checkOnce)
			}

			if !checked {
				t.Fatalf("no fixture %s%s", test.workflow, test.action)
			}
		})
	}
}
