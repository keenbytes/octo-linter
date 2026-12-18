package usedactions

import (
	"strings"
	"testing"

	"octo-linter/internal/dotgithub"
	"octo-linter/internal/linter/ruletest"
)

func TestAllowedOwnersValidate(t *testing.T) {
	t.Parallel()

	rule := AllowedOwners{FileTypeRequired: "workflow"}

	for _, conf := range []any{
		false,
		[]any{},
		[]any{"actions", "github", "my-org/repo", "my-org/repo/path", "docker://alpine", "docker://ghcr.io/org/x"},
	} {
		if err := rule.Validate(conf); err != nil {
			t.Errorf("AllowedOwners.Validate(%v) returned an error: %s", conf, err.Error())
		}
	}

	for _, conf := range []any{
		true, "actions", 1,
		[]any{1},
		[]any{"actions/*"},
		[]any{"docker://alpine:3.20"},
		[]any{"my org"},
		map[any]any{"actions": true},
	} {
		if rule.Validate(conf) == nil {
			t.Errorf("AllowedOwners.Validate(%v) should return an error", conf)
		}
	}
}

func TestAllowedOwners(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		file     string
		conf     any
		expected []string
	}{
		"workflow with owners and an image": {
			file: "usedactions-pinned.yml",
			conf: []any{"actions", "GitHub", "golangci", "docker://alpine"},
			expected: []string{
				"job 'reusable' uses 'some-org/workflows/.github/workflows/deploy.yml@v1', and its owner " +
					"'some-org' is not allowed; review the action, and add 'some-org' or 'some-org/workflows' " +
					"to 'allowed_owners' if it can be trusted",
				"job 'reusable-pinned' uses 'some-org/workflows/.github/workflows/deploy.yml@" +
					"8ade135a41bc03ea155e62e844d188df1ea18608', and its owner 'some-org' is not allowed",
				"job 'steps', step 'third-party-branch' uses 'dtolnay/rust-toolchain@stable', and its owner " +
					"'dtolnay' is not allowed",
			},
		},
		"workflow with repositories and an action in a subdirectory": {
			file: "usedactions-pinned.yml",
			conf: []any{
				"actions/checkout", "github/codeql-action/init", "golangci/golangci-lint-action",
				"dtolnay/rust-toolchain", "some-org/workflows",
			},
			expected: []string{
				"job 'steps', step 'docker-latest' uses 'docker://alpine', and the image 'alpine' is not " +
					"allowed; review it, and add 'docker://alpine' to 'allowed_owners' if it can be trusted",
				"job 'steps', step 'docker-tag' uses 'docker://alpine:3.20', and the image 'alpine' is not allowed",
				"job 'steps', step 'docker-digest' uses 'docker://alpine@sha256:",
			},
		},
		"empty list allows local actions only": {
			file: "usedactions-pinned.yml",
			conf: []any{},
			expected: []string{
				"step 'actions-tag'",
				"step 'actions-branch'",
				"step 'third-party-tag'",
				"step 'third-party-sha'",
				"step 'third-party-branch'",
				"step 'github-subpath'",
				"step 'docker-latest'",
				"step 'docker-tag'",
				"step 'docker-digest'",
				"job 'reusable' ",
				"job 'reusable-pinned' ",
			},
		},
		"disabled": {
			file:     "usedactions-pinned.yml",
			conf:     false,
			expected: nil,
		},
		"action": {
			file: "usedactions-pinned",
			conf: []any{"actions"},
			expected: []string{
				"step 'Setup' uses 'some-org/setup@v1', and its owner 'some-org' is not allowed",
				"step 'Setup pinned' uses 'some-org/setup@8ade135a41bc03ea155e62e844d188df1ea18608', and its " +
					"owner 'some-org' is not allowed",
			},
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fileTypeRequired := "workflow"
			if !strings.HasSuffix(test.file, ".yml") {
				fileTypeRequired = "action"
			}

			rule := AllowedOwners{FileTypeRequired: fileTypeRequired}
			d := ruletest.GetDotGithub()

			fn := func(f dotgithub.File, _ string) {
				compliant, ruleErrors, err := ruletest.Lint(2, rule, test.conf, f, d)
				if err != nil {
					t.Fatalf("AllowedOwners.Lint failed with an error: %s", err.Error())
				}

				if compliant != (len(test.expected) == 0) {
					t.Errorf(
						"AllowedOwners.Lint returned compliant=%v, errors: %v",
						compliant,
						ruleErrors,
					)
				}

				if len(ruleErrors) != len(test.expected) {
					t.Errorf(
						"AllowedOwners.Lint should send %d errors, sent %d:\n%s",
						len(test.expected),
						len(ruleErrors),
						strings.Join(ruleErrors, "\n"),
					)
				}

				for _, expected := range test.expected {
					found := false

					for _, ruleError := range ruleErrors {
						if strings.Contains(ruleError, expected) {
							found = true

							break
						}
					}

					if !found {
						t.Errorf("AllowedOwners.Lint should send an error containing %q, sent:\n%s",
							expected, strings.Join(ruleErrors, "\n"))
					}
				}
			}

			if fileTypeRequired == "action" {
				ruletest.Action(d, test.file, fn)
			} else {
				ruletest.Workflow(d, test.file, fn)
			}
		})
	}
}
