package linter

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"octo-linter/internal/linter/rule"
)

func TestConfigWarningOnly(t *testing.T) {
	t.Parallel()

	//nolint:exhaustruct_v5
	cfg := &Config{}

	err := cfg.readBytesAndValidate([]byte(`version: '3'
rules:
  workflow_runners:
    not_latest: true
  security:
    workflow_permissions_required: true
    workflow_secrets_inherit_allowed_for: []
    warning_only:
      - workflow_permissions_required
`))
	if err != nil {
		t.Fatalf("readBytesAndValidate failed: %s", err.Error())
	}

	if cfg.IsError("security__workflow_permissions_required") {
		t.Errorf("rule listed in 'warning_only' should not be an error")
	}

	if !cfg.IsError("security__workflow_secrets_inherit_allowed_for") {
		t.Errorf("rule not listed in 'warning_only' should be an error")
	}

	if !cfg.IsError("workflow_runners__not_latest") {
		t.Errorf("rule in a group without 'warning_only' should be an error")
	}
}

func TestConfigWarningOnlyInvalid(t *testing.T) {
	t.Parallel()

	//nolint:exhaustruct_v5
	cfg := &Config{}

	err := cfg.readBytesAndValidate([]byte(`version: '3'
rules:
  workflow_runners:
    not_latest: true
    warning_only: not_latest
`))
	if !errors.Is(err, errWarningOnlyNotStringArray) {
		t.Errorf("readBytesAndValidate should fail when 'warning_only' is not a list, got: %v", err)
	}
}

func TestConfigWarningOnlyEmpty(t *testing.T) {
	t.Parallel()

	//nolint:exhaustruct_v5
	cfg := &Config{}

	err := cfg.readBytesAndValidate([]byte(`version: '3'
rules:
  workflow_runners:
    not_latest: true
    warning_only:
`))
	if err != nil {
		t.Errorf("readBytesAndValidate should accept an empty 'warning_only', got: %s", err.Error())
	}
}

func TestDefaultConfigHasAllRules(t *testing.T) {
	t.Parallel()

	//nolint:exhaustruct_v5
	cfg := &Config{}

	err := cfg.ReadDefaultFile()
	if err != nil {
		t.Fatalf("cannot read the default config: %s", err.Error())
	}

	inConfig := map[string]struct{}{}

	for groupName, group := range cfg.RulesConfig {
		for ruleName, value := range group {
			if ruleName == "warning_only" {
				for _, warningEntry := range value.([]any) { //nolint:forcetypeassert // checked when reading
					fullName := groupName + "__" + warningEntry.(string) //nolint:forcetypeassert // checked when reading
					if !IsRuleName(fullName) {
						t.Errorf(
							"'warning_only' in the default config has an unknown rule: %s",
							fullName,
						)
					}
				}

				continue
			}

			fullName := groupName + "__" + ruleName
			if !IsRuleName(fullName) {
				t.Errorf("the default config has an unknown rule: %s", fullName)
			}

			inConfig[fullName] = struct{}{}
		}
	}

	for _, ruleName := range RuleNames() {
		if _, found := inConfig[ruleName]; !found {
			t.Errorf(
				"rule %s is missing in the default config, so 'init' does not show it",
				ruleName,
			)
		}
	}
}

func TestConfigFalseDisablesRule(t *testing.T) {
	t.Parallel()

	//nolint:exhaustruct_v5
	cfg := &Config{}

	err := cfg.readBytesAndValidate([]byte(`version: '3'
rules:
  filenames:
    workflow_filename_extensions_allowed: false
    workflow_filename_base_format: dash-case
  security:
    workflow_permissions_write_allowed: false
    workflow_run_no_env_dump: false
`))
	if err != nil {
		t.Fatalf("'false' should be accepted for any rule, got: %s", err.Error())
	}

	if len(cfg.Rules) != 1 ||
		cfg.Rules[0].Rule.ConfigName(0) != "filenames__workflow_filename_base_format" {
		names := make([]string, 0, len(cfg.Rules))
		for _, entry := range cfg.Rules {
			names = append(names, entry.Rule.ConfigName(0))
		}

		t.Errorf("only filenames__workflow_filename_base_format should be enabled, got: %v", names)
	}
}

func TestConfigUnknownRuleIgnored(t *testing.T) {
	t.Parallel()

	//nolint:exhaustruct_v5
	cfg := &Config{}

	err := cfg.readBytesAndValidate([]byte(`version: '3'
rules:
  referenced_variables_in_workflows:
    not_in_double_quote: true
    not_one_word: true
    warning_only:
      - not_in_double_quote
`))
	if err != nil {
		t.Fatalf("an unknown rule should be ignored, got: %s", err.Error())
	}

	if len(cfg.Rules) != 1 {
		t.Errorf("only the known rule should be added, got %d rules", len(cfg.Rules))
	}
}

func TestRuleConfigNamesMatchConfigKeys(t *testing.T) {
	t.Parallel()

	//nolint:exhaustruct_v5
	defaultCfg := &Config{}

	err := defaultCfg.ReadDefaultFile()
	if err != nil {
		t.Fatalf("cannot read the default config: %s", err.Error())
	}

	for groupName, group := range defaultCfg.RulesConfig {
		for ruleName, value := range group {
			if ruleName == "warning_only" {
				continue
			}

			fullName := groupName + "__" + ruleName

			// A rule disabled by default gets a valid value, so that it is added.
			if disabled, isBool := value.(bool); isBool && !disabled {
				switch {
				case strings.HasSuffix(fullName, "__allowed_owners"):
					value = []any{"actions"}
				case strings.HasSuffix(fullName, "__workflow_single_job_only_name"):
					value = "main"
				case strings.HasSuffix(fullName, "_format"):
					value = "dash-case"
				default:
					value = true
				}
			}

			//nolint:exhaustruct_v5
			cfg := &Config{}

			err := cfg.addRuleFromConfig(fullName, value)
			if err != nil || len(cfg.Rules) != 1 {
				t.Errorf("cannot add rule %s: %v", fullName, err)

				continue
			}

			// The linter gets the name with the type of the linted file, and uses it in messages and to find the rule
			// in 'warning_only', so it must be the config key for one of the types.
			ruleInstance := cfg.Rules[0].Rule
			actionName := ruleInstance.ConfigName(rule.DotGithubFileTypeAction)
			workflowName := ruleInstance.ConfigName(rule.DotGithubFileTypeWorkflow)

			if actionName != fullName && workflowName != fullName {
				t.Errorf(
					"rule %s returns different names from ConfigName: %s and %s",
					fullName,
					actionName,
					workflowName,
				)
			}
		}
	}
}

// TestRepositoryConfigHasAllRules checks that the configuration of this repository, which is used to lint its own
// workflows, has the same rules as the default one, so new rules also run on them.
func TestRepositoryConfigHasAllRules(t *testing.T) {
	t.Parallel()

	repoConfig, err := os.ReadFile(filepath.Join("..", "..", ".github", "dotgithub.yml"))
	if err != nil {
		t.Fatalf("cannot read the config of the repository: %s", err.Error())
	}

	//nolint:exhaustruct_v5
	repoCfg := &Config{}

	err = repoCfg.readBytesAndValidate(repoConfig)
	if err != nil {
		t.Fatalf("invalid config of the repository: %s", err.Error())
	}

	//nolint:exhaustruct_v5
	defaultCfg := &Config{}

	err = defaultCfg.ReadDefaultFile()
	if err != nil {
		t.Fatalf("cannot read the default config: %s", err.Error())
	}

	for groupName, group := range defaultCfg.RulesConfig {
		for ruleName := range group {
			if _, found := repoCfg.RulesConfig[groupName][ruleName]; !found {
				t.Errorf("rule %s__%s is missing in .github/dotgithub.yml", groupName, ruleName)
			}
		}
	}
}
