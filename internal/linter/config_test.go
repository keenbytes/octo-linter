package linter

import (
	"errors"
	"testing"
)

func TestConfigWarningOnly(t *testing.T) {
	t.Parallel()

	//nolint:exhaustruct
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

	//nolint:exhaustruct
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

	//nolint:exhaustruct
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
