package security

import (
	"strings"
	"testing"

	"octo-linter/internal/dotgithub"
	"octo-linter/internal/linter/ruletest"
)

func TestCheckoutPersistedCredentialsValidate(t *testing.T) {
	t.Parallel()

	rule := CheckoutPersistedCredentials{FileTypeRequired: "workflow"}

	if rule.Validate("yes") == nil {
		t.Error("CheckoutPersistedCredentials.Validate should return error when conf is not bool")
	}

	if rule.Validate(true) != nil {
		t.Error("CheckoutPersistedCredentials.Validate should not return error when conf is bool")
	}
}

func TestCheckoutPersistedCredentialsConfigName(t *testing.T) {
	t.Parallel()

	rule := CheckoutPersistedCredentials{FileTypeRequired: "workflow"}

	if name := rule.ConfigName(2); name != "security__workflow_checkout_no_persisted_credentials" {
		t.Errorf("unexpected workflow config name: %s", name)
	}

	if name := rule.ConfigName(1); name != "security__action_checkout_no_persisted_credentials" {
		t.Errorf("unexpected action config name: %s", name)
	}
}

func TestCheckoutPersistedCredentials(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		file     string
		expected []string
		lines    []int
	}{
		"workflow": {
			file: "security-checkout-credentials.yml",
			expected: []string{
				"job 'default', step #1 uses 'actions/checkout' without 'persist-credentials: false'",
				"job 'explicit-true', step 'Checkout' uses 'actions/checkout' without",
				"job 'push-before', step 'checkout-after-push' uses 'actions/checkout' without",
			},
			lines: []int{13, 21, 63},
		},
		"action": {
			file: "security-checkout-credentials",
			expected: []string{
				"step 'Checkout' uses 'actions/checkout' without 'persist-credentials: false', so the token " +
					"is stored in '.git/config'",
			},
			lines: []int{7},
		},
	}

	d := ruletest.GetDotGithub()

	for fileType, test := range tests {
		rule := CheckoutPersistedCredentials{FileTypeRequired: fileType}
		found := false

		fn := func(f dotgithub.File, _ string) {
			found = true

			compliant, ruleErrors, err := ruletest.Lint(2, rule, true, f, d)
			if err != nil {
				t.Errorf("CheckoutPersistedCredentials.Lint failed with an error: %s", err.Error())
			}

			if compliant {
				t.Errorf(
					"CheckoutPersistedCredentials.Lint on %s should not be compliant",
					fileType,
				)
			}

			assertRunSecretLeaksErrors(
				t,
				"checkout credentials "+fileType,
				ruleErrors,
				test.expected,
			)

			_, glitches, err := ruletest.LintGlitches(2, rule, true, f, d)
			if err != nil {
				t.Errorf("CheckoutPersistedCredentials.Lint failed with an error: %s", err.Error())
			}

			if len(glitches) != len(test.lines) {
				t.Fatalf(
					"CheckoutPersistedCredentials sent %d glitches, expected %d",
					len(glitches),
					len(test.lines),
				)
			}

			for i, glitch := range glitches {
				if glitch.Line != test.lines[i] {
					t.Errorf(
						"glitch %d (%s) is on line %d, expected %d",
						i,
						glitch.ErrText,
						glitch.Line,
						test.lines[i],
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
			t.Errorf("test file %s not found", test.file)
		}
	}
}

func TestCheckoutPersistedCredentialsDisabled(t *testing.T) {
	t.Parallel()

	d := ruletest.GetDotGithub()
	rule := CheckoutPersistedCredentials{FileTypeRequired: "workflow"}

	ruletest.Workflow(d, "security-checkout-credentials.yml", func(f dotgithub.File, _ string) {
		compliant, ruleErrors, err := ruletest.Lint(2, rule, false, f, d)
		if err != nil {
			t.Errorf("CheckoutPersistedCredentials.Lint failed with an error: %s", err.Error())
		}

		if !compliant || len(ruleErrors) > 0 {
			t.Errorf(
				"CheckoutPersistedCredentials.Lint with false should be compliant, got %d errors",
				len(ruleErrors),
			)
		}
	})
}

func TestIsGitRemoteCommand(t *testing.T) {
	t.Parallel()

	tests := map[string]bool{
		"push origin HEAD":        true,
		"-C dir push":             true,
		"-c user.name=x fetch":    true,
		"--no-pager ls-remote":    true,
		"submodule update --init": true,
		"commit -m push":          false,
		"-C push commit":          false,
		"status":                  false,
		"":                        false,
	}

	for args, expected := range tests {
		words := []string{}
		if args != "" {
			words = strings.Fields(args)
		}

		if got := isGitRemoteCommand(words); got != expected {
			t.Errorf("isGitRemoteCommand(%q) = %v, want %v", args, got, expected)
		}
	}
}
