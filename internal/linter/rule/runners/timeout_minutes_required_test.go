package runners

import (
	"strings"
	"testing"

	"octo-linter/internal/dotgithub"
	"octo-linter/internal/linter/ruletest"
)

func TestTimeoutMinutesRequiredValidate(t *testing.T) {
	t.Parallel()

	rule := TimeoutMinutesRequired{}

	for _, conf := range []any{true, false, 60} {
		if err := rule.Validate(conf); err != nil {
			t.Errorf("TimeoutMinutesRequired.Validate(%v) returned an error: %s", conf, err.Error())
		}
	}

	for _, conf := range []any{0, -5, "60", 1.5, []any{60}} {
		if rule.Validate(conf) == nil {
			t.Errorf("TimeoutMinutesRequired.Validate(%v) should return an error", conf)
		}
	}
}

func TestTimeoutMinutesRequired(t *testing.T) {
	t.Parallel()

	missing := "jobs 'build' and 'lint' should have 'timeout-minutes' set, as a job that hangs runs for 6 hours " +
		"by default"

	tests := map[string]struct {
		conf     any
		expected []string
	}{
		"required": {conf: true, expected: []string{missing}},
		"with a maximum": {
			conf: 60,
			expected: []string{
				missing,
				"job 'long' has 'timeout-minutes' of 120, which is more than 60",
			},
		},
		"maximum not hit": {conf: 120, expected: []string{missing}},
		"disabled":        {conf: false, expected: nil},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			d := ruletest.GetDotGithub()

			ruletest.Workflow(d, "runners-timeout-minutes.yml", func(f dotgithub.File, _ string) {
				compliant, ruleErrors, err := ruletest.Lint(
					2,
					TimeoutMinutesRequired{},
					test.conf,
					f,
					d,
				)
				if err != nil {
					t.Fatalf("TimeoutMinutesRequired.Lint failed with an error: %s", err.Error())
				}

				if compliant != (len(test.expected) == 0) || len(ruleErrors) != len(test.expected) {
					t.Errorf(
						"TimeoutMinutesRequired.Lint should send %d errors, sent:\n%s",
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
