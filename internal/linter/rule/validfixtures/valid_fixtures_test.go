// Package validfixtures_test checks the valid fixtures in tests/rules with all the rules of the default configuration.
package validfixtures_test

import (
	"maps"
	"strings"
	"testing"

	"octo-linter/internal/dotgithub"
	"octo-linter/internal/linter"
	"octo-linter/internal/linter/ruletest"
)

// pinningExceptionsForFixtures are the actions that the valid fixtures use with a tag, as the overrides of their
// outputs and of their source in the tests are set for these exact references.
//
//nolint:gochecknoglobals
var pinningExceptionsForFixtures = map[any]any{
	"fake-username/fake-external-action": "tag",
	"aws-actions/amazon-ecr-login":       "tag",
}

// TestDefaultConfigOnValidFixtures runs every rule of the default configuration on the valid workflow and action in
// tests/rules and checks that none of them reports anything. A new rule that reports something in them is either
// wrong or needs the fixtures to be fixed.
func TestDefaultConfigOnValidFixtures(t *testing.T) {
	t.Parallel()

	//nolint:exhaustruct
	cfg := &linter.Config{}

	err := cfg.ReadDefaultFile()
	if err != nil {
		t.Fatalf("cannot read the default config: %s", err.Error())
	}

	if len(cfg.Rules) == 0 {
		t.Fatal("the default config has no rules")
	}

	d := ruletest.GetDotGithub()

	for _, ruleEntry := range cfg.Rules {
		value := ruleEntry.Value

		if strings.HasSuffix(ruleEntry.Rule.ConfigName(0), "__must_be_pinned") {
			policy, isMap := value.(map[any]any)
			if !isMap {
				t.Fatalf(
					"unexpected value of the must_be_pinned rule in the default config: %v",
					value,
				)
			}

			policy = maps.Clone(policy)
			maps.Copy(policy, pinningExceptionsForFixtures)
			value = policy
		}

		lint := func(file dotgithub.File, fileType int) {
			_, ruleErrors, err := ruletest.Lint(2, ruleEntry.Rule, value, file, d)
			if err != nil {
				t.Errorf(
					"rule %s failed with an error: %s",
					ruleEntry.Rule.ConfigName(fileType),
					err.Error(),
				)
			}

			for _, ruleError := range ruleErrors {
				t.Errorf(
					"rule %s reported in a valid fixture: %s",
					ruleEntry.Rule.ConfigName(fileType),
					ruleError,
				)
			}
		}

		ruletest.Workflow(d, "valid-workflow.yml", func(file dotgithub.File, _ string) {
			lint(file, file.GetType())
		})
		ruletest.Action(d, "valid-action", func(file dotgithub.File, _ string) {
			lint(file, file.GetType())
		})
	}
}
