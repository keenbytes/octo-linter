package security

import (
	"strings"
	"testing"

	"octo-linter/internal/dotgithub"
	"octo-linter/internal/linter/ruletest"
)

func TestUntrustedInputInterpolationValidate(t *testing.T) {
	t.Parallel()

	rule := UntrustedInputInterpolation{FileTypeRequired: "workflow"}

	if rule.Validate(4) == nil {
		t.Error("UntrustedInputInterpolation.Validate should return error when conf is not bool")
	}

	if rule.Validate(true) != nil {
		t.Error("UntrustedInputInterpolation.Validate should not return error when conf is bool")
	}
}

func TestUntrustedInputInterpolationConfigName(t *testing.T) {
	t.Parallel()

	rule := UntrustedInputInterpolation{FileTypeRequired: "workflow"}

	if name := rule.ConfigName(
		2,
	); name != "security__workflow_run_no_untrusted_input_interpolation" {
		t.Errorf("unexpected workflow config name: %s", name)
	}

	if name := rule.ConfigName(1); name != "security__action_run_no_untrusted_input_interpolation" {
		t.Errorf("unexpected action config name: %s", name)
	}
}

func TestUntrustedInputInterpolation(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		file     string
		expected []string
	}{
		"workflow": {
			file: "security-untrusted-input.yml",
			expected: []string{
				"job 'comments', step 'comment': '${{ github.event.comment.body }}' puts data",
				"job 'comments', step 'issue': '${{ github.event.issue.title }}' puts data",
				"job 'comments', step 'issue': '${{ github.event.issue.body }}' puts data",
				"job 'comments', step 'commit-message': '${{ github.event.commits[0].message }}' puts data",
				"job 'comments', step 'commit-message': '${{ github.event.head_commit.author.email }}' puts data",
				"job 'pull-request', step 'title': '${{ github.event.pull_request.title }}' puts data",
				"job 'pull-request', step 'head-ref': '${{ github.head_ref }}' puts data",
				"job 'pull-request', step 'head-ref-event': '${{ github.event.pull_request.head.ref }}' puts data",
				"job 'pull-request', step 'bracket-key': '${{ github.event['pull_request']['body'] }}' puts data",
				"job 'pull-request', step 'in-function': " +
					"'${{ format('Title: {0}', github.event.pull_request.title) }}' puts data",
				"job 'pull-request', step 'default-value': '${{ github.event.pull_request.body || 'none' }}' puts data",
				"job 'pull-request', step 'whole-event': '${{ toJSON(github.event) }}' puts data",
				"job 'pull-request', step 'pwsh': '${{ github.event.pull_request.title }}' puts data",
				"job 'pull-request', step 'github-script': '${{ github.event.pull_request.title }}' puts data " +
					"that anyone can set straight into the JavaScript code",
			},
		},
		"action": {
			file: "security-untrusted-input",
			expected: []string{
				"step 'Unsafe': '${{ github.event.pull_request.title }}' puts data that anyone can set straight " +
					"into the script",
				"step 'Script': '${{ github.event.comment.body }}' puts data that anyone can set straight " +
					"into the JavaScript code",
			},
		},
	}

	d := ruletest.GetDotGithub()

	for fileType, test := range tests {
		rule := UntrustedInputInterpolation{FileTypeRequired: fileType}
		found := false

		fn := func(f dotgithub.File, _ string) {
			found = true

			compliant, ruleErrors, err := ruletest.Lint(2, rule, true, f, d)
			if err != nil {
				t.Errorf("UntrustedInputInterpolation.Lint failed with an error: %s", err.Error())
			}

			if compliant {
				t.Errorf("UntrustedInputInterpolation.Lint on %s should not be compliant", fileType)
			}

			assertRunSecretLeaksErrors(t, "untrusted input "+fileType, ruleErrors, test.expected)
		}

		if fileType == "workflow" {
			ruletest.Workflow(d, test.file, fn)
		} else {
			ruletest.Action(d, test.file, fn)
		}

		if !found {
			t.Errorf("test file %s not found", test.file)
		}
	}
}

func TestUntrustedInputInterpolationCompliant(t *testing.T) {
	t.Parallel()

	d := ruletest.GetDotGithub()

	for _, fileType := range []string{"workflow", "action"} {
		rule := UntrustedInputInterpolation{FileTypeRequired: fileType}

		fn := func(f dotgithub.File, _ string) {
			compliant, ruleErrors, err := ruletest.Lint(2, rule, true, f, d)
			if err != nil {
				t.Errorf("UntrustedInputInterpolation.Lint failed with an error: %s", err.Error())
			}

			if !compliant || len(ruleErrors) > 0 {
				t.Errorf(
					"UntrustedInputInterpolation.Lint on valid %s should be compliant, got: %s",
					fileType,
					strings.Join(ruleErrors, "|"),
				)
			}
		}

		ruletest.Workflow(d, "valid-workflow.yml", fn)
		ruletest.Action(d, "valid-action", fn)
	}
}

func TestIsUntrustedExpression(t *testing.T) {
	t.Parallel()

	tests := map[string]bool{
		"github.event.pull_request.title":                        true,
		"github.event.pull_request.head.repo.default_branch":     true,
		"github.event.pages[1].page_name":                        true,
		"github.event.commits.*.author.email":                    true,
		"github.event.workflow_run.head_commit.message":          true,
		"github.event.workflow_run.pull_requests[0].head.ref":    true,
		"github.event.merge_group.head_commit.message":           true,
		"GITHUB.EVENT.PULL_REQUEST.TITLE":                        true,
		"toJSON(github.event.pull_request)":                      true,
		"toJSON(github)":                                         true,
		"github.event.pull_request.number":                       false,
		"github.event['pull_request']['number']":                 false,
		"github.event['pull_request']['title']":                  true,
		"github.event.number":                                    false,
		"github.event.ref":                                       false,
		"github.event.pull_request.head.sha":                     false,
		"github.event.workflow_run.id":                           false,
		"github.repository":                                      false,
		"github.ref_name":                                        false,
		"github.event_name":                                      false,
		"'github.event.issue.title'":                             false,
		"steps.github.outputs.title":                             false,
		"inputs.title":                                           false,
		"github.event.pull_request.number == 1 && 'a' || 'b'":    false,
		"contains(github.event.pull_request.labels.*.name, 'x')": false,
	}

	for expression, expected := range tests {
		if got := isUntrustedExpression(expression); got != expected {
			t.Errorf("isUntrustedExpression(%q) = %v, want %v", expression, got, expected)
		}
	}
}
