// Package linter contains code related to octo-linter configuration.
package linter

import (
	_ "embed"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"gopkg.in/yaml.v2"

	"octo-linter/internal/linter/rule"
)

//go:generate go run ../../gen.go

//go:embed dotgithub.yml
var defaultConfig []byte

var errWarningOnlyNotStringArray = errors.New("'warning_only' should be a list of rule names")

// RuleEntry pairs a rule with its configuration value.
type RuleEntry struct {
	Rule  rule.Rule
	Value any
}

// Config represents the configuration file.
type Config struct {
	Version     string                    `yaml:"version"`
	RulesConfig map[string]map[string]any `yaml:"rules"`
	Rules       []RuleEntry               `yaml:"-"`
	WarningOnly map[string]struct{}       `yaml:"-"`
	Overrides   *Overrides                `yaml:"overrides,omitempty"`
	Paths       *Paths                    `yaml:"paths,omitempty"`
}

// GetDefaultConfig returns a default configuration file.
func GetDefaultConfig() []byte {
	return defaultConfig
}

// ReadFile parses configuration from a specified file.
func (cfg *Config) ReadFile(path string) error {
	b, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return fmt.Errorf("error reading file %s: %w", path, err)
	}

	err = cfg.readBytesAndValidate(b)
	if err != nil {
		return fmt.Errorf("error reading and/or validating config file %s: %w", path, err)
	}

	return nil
}

// ReadDefaultFile sets the Config from a default configuration file.
func (cfg *Config) ReadDefaultFile() error {
	err := cfg.readBytesAndValidate(defaultConfig)
	if err != nil {
		return fmt.Errorf("error reading and/or validating default config file: %w", err)
	}

	return nil
}

// IsError checks if the rule has been set to have a status of error.
func (cfg *Config) IsError(rule string) bool {
	_, isWarn := cfg.WarningOnly[rule]

	return !isWarn
}

func (cfg *Config) readBytesAndValidate(b []byte) error {
	cfg.Rules = make([]RuleEntry, 0)

	err := yaml.Unmarshal(b, &cfg)
	if err != nil {
		return fmt.Errorf("error unmarshalling: %w", err)
	}

	cfg.WarningOnly = make(map[string]struct{})

	for ruleGroupName, ruleGroup := range cfg.RulesConfig {
		warningOnly := make(map[string]struct{})

		// Parse out rules that are only warnings. These are a list in "warning_only".
		warningListInterface, keyExists := ruleGroup["warning_only"]
		if keyExists && warningListInterface != nil {
			// YAML lists are decoded as []any, not []string.
			warningList, castOk := warningListInterface.([]any)
			if !castOk {
				return fmt.Errorf("rule group %s: %w", ruleGroupName, errWarningOnlyNotStringArray)
			}

			for _, warningEntryInterface := range warningList {
				warningEntry, ok := warningEntryInterface.(string)
				if !ok {
					return fmt.Errorf(
						"rule group %s: %w",
						ruleGroupName,
						errWarningOnlyNotStringArray,
					)
				}

				fullRuleName := fmt.Sprintf("%s__%s", ruleGroupName, warningEntry)
				if !IsRuleName(fullRuleName) {
					slog.Warn(
						"unknown rule in 'warning_only' in config, ignoring it",
						slog.String("group", ruleGroupName),
						slog.String("rule", warningEntry),
					)
				}

				warningOnly[fullRuleName] = struct{}{}
			}
		}

		// Loop through rules in a group
		for ruleName, ruleConfig := range ruleGroup {
			if ruleName == "warning_only" {
				continue
			}

			fullRuleName := fmt.Sprintf("%s__%s", ruleGroupName, ruleName)

			if !IsRuleName(fullRuleName) {
				slog.Warn(
					"unknown rule in config, ignoring it",
					slog.String("group", ruleGroupName),
					slog.String("rule", ruleName),
				)

				continue
			}

			// 'false' disables any rule, whatever kind of value it takes otherwise.
			if isDisabled, isBool := ruleConfig.(bool); isBool && !isDisabled {
				continue
			}

			_, isError := warningOnly[fullRuleName]
			if isError {
				cfg.WarningOnly[fullRuleName] = struct{}{}
			}

			err := cfg.addRuleFromConfig(fullRuleName, ruleConfig)
			if err != nil {
				return fmt.Errorf("rule %s has invalid config: %w", fullRuleName, err)
			}
		}
	}

	if cfg.Overrides == nil {
		return nil
	}

	if len(cfg.Overrides.ExternalActionsOutputsConfig) > 0 {
		cfg.Overrides.ExternalActionsOutputs = make(
			map[string][]*regexp.Regexp,
			len(cfg.Overrides.ExternalActionsOutputsConfig),
		)
		for actionPath, output := range cfg.Overrides.ExternalActionsOutputsConfig {
			cfg.Overrides.ExternalActionsOutputs[actionPath] = make([]*regexp.Regexp, len(output))
			for i, outputRegex := range output {
				cfg.Overrides.ExternalActionsOutputs[actionPath][i], err = regexp.Compile(
					outputRegex,
				)
				if err != nil {
					return fmt.Errorf(
						"error compiling external action output regex %s: %w",
						outputRegex,
						err,
					)
				}
			}
		}
	}

	return nil
}

// IsRuleName returns whether the full name of a rule, as 'group__rule', is a name of an existing rule.
func IsRuleName(fullRuleName string) bool {
	return slices.Contains(ruleNames, fullRuleName)
}

// RuleNames returns the full names of all the rules, as 'group__rule'.
func RuleNames() []string {
	return slices.Clone(ruleNames)
}
