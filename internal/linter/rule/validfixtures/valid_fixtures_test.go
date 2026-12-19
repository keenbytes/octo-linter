// Package validfixtures_test checks the valid fixtures in tests/rules with all the rules of the default configuration.
package validfixtures_test

import (
	"maps"
	"strings"
	"testing"

	"octo-linter/internal/dotgithub"
	"octo-linter/internal/linter"
	"octo-linter/internal/linter/rule"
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

	//nolint:exhaustruct_v5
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

// rulesWithoutFixtures are the rules of the default config that report nothing in tests/rules, with the reason.
//
//nolint:gochecknoglobals
var rulesWithoutFixtures = map[string]string{
	// It needs lists of variables and secrets, and is tested with them in its own package.
	"dependencies__workflow_referenced_variable_must_exists_in_attached_file": "needs lists",
	// The fixtures have valid names, as the other tests find them by their names. These rules are tested with
	// their own files in their package.
	"filenames__workflow_filename_base_format":        "names of fixtures",
	"filenames__workflow_filename_extensions_allowed": "names of fixtures",
	"filenames__action_filename_extensions_allowed":   "names of fixtures",
	"filenames__action_directory_name_format":         "names of fixtures",
}

// TestDefaultConfigRulesReport runs every rule enabled in the default config on all the fixtures in tests/rules and
// checks that each reports something. A rule that reports nothing does not work, e.g. it skips files when it is
// enabled, or it has no fixture.
func TestDefaultConfigRulesReport(t *testing.T) {
	t.Parallel()

	//nolint:exhaustruct_v5
	cfg := &linter.Config{}

	err := cfg.ReadDefaultFile()
	if err != nil {
		t.Fatalf("cannot read the default config: %s", err.Error())
	}

	d := ruletest.GetDotGithub()

	files := make([]dotgithub.File, 0, len(d.Workflows)+len(d.Actions))
	for _, workflowInstance := range d.Workflows {
		files = append(files, workflowInstance)
	}

	for _, actionInstance := range d.Actions {
		files = append(files, actionInstance)
	}

	for _, ruleEntry := range cfg.Rules {
		if enabled, isBool := ruleEntry.Value.(bool); isBool && !enabled {
			continue
		}

		reported := false

		for _, file := range files {
			if ruleEntry.Rule.FileType()&file.GetType() == 0 {
				continue
			}

			_, ruleErrors, err := ruletest.Lint(2, ruleEntry.Rule, ruleEntry.Value, file, d)
			if err != nil {
				t.Errorf(
					"rule %s failed with an error: %s",
					ruleEntry.Rule.ConfigName(file.GetType()),
					err.Error(),
				)
			}

			if len(ruleErrors) > 0 {
				reported = true

				break
			}
		}

		// A rule can be configured for workflows and actions under different names, and it is not known here
		// which one this entry is, so the message names both.
		name := ruleEntry.Rule.ConfigName(rule.DotGithubFileTypeWorkflow)
		if actionName := ruleEntry.Rule.ConfigName(
			rule.DotGithubFileTypeAction,
		); actionName != name {
			name += " or " + actionName
		}

		_, isWorkflowException := rulesWithoutFixtures[ruleEntry.Rule.ConfigName(rule.DotGithubFileTypeWorkflow)]
		_, isActionException := rulesWithoutFixtures[ruleEntry.Rule.ConfigName(rule.DotGithubFileTypeAction)]

		if isWorkflowException || isActionException {
			if reported {
				t.Errorf("rule %s reports something now, remove it from rulesWithoutFixtures", name)
			}

			continue
		}

		if !reported {
			t.Errorf(
				"rule %s is enabled in the default config, but reports nothing in tests/rules",
				name,
			)
		}
	}
}
