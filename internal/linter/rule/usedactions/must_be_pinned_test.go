package usedactions

import (
	"strings"
	"testing"

	"octo-linter/internal/dotgithub"
	"octo-linter/internal/linter/ruletest"
)

//nolint:gochecknoglobals
var defaultPinPolicy = map[any]any{"*": "sha", "actions/*": "tag", "github/*": "tag"}

func TestMustBePinnedValidate(t *testing.T) {
	t.Parallel()

	rule := MustBePinned{FileTypeRequired: "workflow"}

	for _, conf := range []any{
		"sha", "tag", "any", false, defaultPinPolicy,
		map[any]any{"docker://alpine": "tag", "org/repo/path": "any"},
	} {
		if err := rule.Validate(conf); err != nil {
			t.Errorf("MustBePinned.Validate(%v) returned an error: %s", conf, err.Error())
		}
	}

	for _, conf := range []any{
		true, "pinned", 1,
		[]any{"sha"},
		map[any]any{"*": "pinned"},
		map[any]any{"actions": "tag"},
		map[any]any{"*/checkout": "tag"},
		map[any]any{1: "tag"},
	} {
		if rule.Validate(conf) == nil {
			t.Errorf("MustBePinned.Validate(%v) should return an error", conf)
		}
	}
}

func TestMustBePinned(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		file     string
		conf     any
		expected []string
	}{
		"workflow with default policy": {
			file: "usedactions-pinned.yml",
			conf: defaultPinPolicy,
			expected: []string{
				"job 'reusable' uses 'some-org/workflows/.github/workflows/deploy.yml@v1', which is not pinned " +
					"to a full commit SHA",
				"job 'steps', step 'actions-branch' uses 'actions/checkout@main', and 'main' looks like a branch",
				"job 'steps', step 'third-party-tag' uses 'golangci/golangci-lint-action@v6', which is not " +
					"pinned to a full commit SHA, and a tag can be moved to other code; pin it to the commit SHA " +
					"of the tag, e.g. 'golangci/golangci-lint-action@<sha> # v6'",
				"job 'steps', step 'third-party-branch' uses 'dtolnay/rust-toolchain@stable', and 'stable' " +
					"looks like a branch",
				"job 'steps', step 'docker-latest' uses 'docker://alpine', which uses the 'latest' tag",
				"job 'steps', step 'docker-tag' uses 'docker://alpine:3.20', which is not pinned to a digest",
			},
		},
		"workflow with tags allowed": {
			file: "usedactions-pinned.yml",
			conf: "tag",
			expected: []string{
				"job 'steps', step 'actions-branch' uses 'actions/checkout@main', and 'main' looks like a branch",
				"job 'steps', step 'third-party-branch' uses 'dtolnay/rust-toolchain@stable'",
				"job 'steps', step 'docker-latest' uses 'docker://alpine', which uses the 'latest' tag",
			},
		},
		"workflow with exceptions": {
			file: "usedactions-pinned.yml",
			conf: map[any]any{
				"*":                      "sha",
				"actions/*":              "tag",
				"github/*":               "tag",
				"golangci/*":             "tag",
				"dtolnay/rust-toolchain": "any",
				"docker://alpine":        "any",
				"some-org/workflows":     "tag",
			},
			expected: []string{
				"job 'steps', step 'actions-branch' uses 'actions/checkout@main'",
			},
		},
		"workflow with any reference allowed": {
			file:     "usedactions-pinned.yml",
			conf:     "any",
			expected: []string{},
		},
		"workflow with the rule disabled": {
			file:     "usedactions-pinned.yml",
			conf:     false,
			expected: []string{},
		},
		"action with default policy": {
			file: "usedactions-pinned",
			conf: defaultPinPolicy,
			expected: []string{
				"step 'Setup' uses 'some-org/setup@v1', which is not pinned to a full commit SHA",
			},
		},
		"valid workflow": {
			file:     "valid-workflow.yml",
			conf:     defaultPinPolicy,
			expected: []string{},
		},
	}

	d := ruletest.GetDotGithub()

	for name, test := range tests {
		fileType := "workflow"
		if !strings.HasSuffix(test.file, ".yml") {
			fileType = "action"
		}

		rule := MustBePinned{FileTypeRequired: fileType}
		found := false

		fn := func(f dotgithub.File, _ string) {
			found = true

			compliant, ruleErrors, err := ruletest.Lint(2, rule, test.conf, f, d)
			if err != nil {
				t.Errorf("%s: MustBePinned.Lint failed with an error: %s", name, err.Error())
			}

			if compliant != (len(test.expected) == 0) {
				t.Errorf("%s: MustBePinned.Lint returned compliant=%v", name, compliant)
			}

			if len(ruleErrors) != len(test.expected) {
				t.Errorf(
					"%s: MustBePinned.Lint sent %d errors, expected %d:\n%s",
					name,
					len(ruleErrors),
					len(test.expected),
					strings.Join(ruleErrors, "\n"),
				)

				return
			}

			for i, expected := range test.expected {
				if !strings.Contains(ruleErrors[i], expected) {
					t.Errorf(
						"%s: error %d is:\n%s\nexpected it to contain:\n%s",
						name,
						i,
						ruleErrors[i],
						expected,
					)
				}
			}
		}

		if fileType == "workflow" {
			ruletest.Workflow(d, test.file, fn)
		} else {
			ruletest.Action(d, test.file, fn)
		}

		if !found {
			t.Errorf("%s: test file %s not found", name, test.file)
		}
	}
}

func TestPinRulesLevel(t *testing.T) {
	t.Parallel()

	rules := pinRules{
		"*":                    PinSHA,
		"github/*":             PinTag,
		"github/codeql-action": PinAny,
		"docker://alpine":      PinTag,
	}

	tests := map[string]string{
		"actions/checkout":            PinSHA,
		"github/super-linter":         PinTag,
		"github/codeql-action":        PinAny,
		"github/codeql-action/init":   PinAny,
		"GitHub/super-linter":         PinTag,
		"docker://alpine":             PinTag,
		"docker://ubuntu":             PinSHA,
		"some-org/repo/path/to/thing": PinSHA,
	}

	for name, expected := range tests {
		if got := rules.level(name); got != expected {
			t.Errorf("level(%q) = %q, want %q", name, got, expected)
		}
	}

	if got := (pinRules{"actions/*": PinTag}).level("other/repo"); got != PinAny {
		t.Errorf("level without a matching pattern = %q, want %q", got, PinAny)
	}
}
