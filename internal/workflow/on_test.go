package workflow

import (
	"slices"
	"testing"

	"gopkg.in/yaml.v2"
)

func TestOnUnmarshal(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		yaml   string
		events []string
		// The fields below are set only by the cases that need them.
		hasCall      bool     //exhaustruct:optional
		hasDispatch  bool     //exhaustruct:optional
		dispatchArgs int      //exhaustruct:optional
		workflows    []string //exhaustruct:optional
	}{
		"single event": {
			yaml:   "on: push",
			events: []string{"push"},
		},
		"list of events": {
			yaml:   "on: [push, pull_request_target]",
			events: []string{"push", "pull_request_target"},
		},
		"list with workflow_dispatch": {
			yaml:        "on: [push, workflow_dispatch]",
			events:      []string{"push", "workflow_dispatch"},
			hasDispatch: true,
		},
		"single workflow_call": {
			yaml:    "on: workflow_call",
			events:  []string{"workflow_call"},
			hasCall: true,
		},
		"map with empty values": {
			yaml:        "on:\n  push:\n  workflow_dispatch:\n",
			events:      []string{"push", "workflow_dispatch"},
			hasDispatch: true,
		},
		"map with configuration": {
			yaml: "on:\n  pull_request:\n    branches: [main]\n  workflow_call:\n  " +
				"workflow_dispatch:\n    inputs:\n      a:\n        required: true\n      b:\n        default: x\n",
			events:       []string{"pull_request", "workflow_call", "workflow_dispatch"},
			hasCall:      true,
			hasDispatch:  true,
			dispatchArgs: 2,
		},
		"workflow_run": {
			yaml:      "on:\n  workflow_run:\n    workflows: [Tests, Lint]\n    types: [completed]\n",
			events:    []string{"workflow_run"},
			workflows: []string{"Tests", "Lint"},
		},
		"empty map": {
			yaml:   "on: {}",
			events: []string{},
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var parsed struct {
				On *On `yaml:"on"`
			}

			err := yaml.Unmarshal([]byte(test.yaml), &parsed)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if parsed.On == nil {
				t.Fatal("'on' was not parsed")
			}

			if !slices.Equal(parsed.On.Events, test.events) {
				t.Errorf("events = %v, want %v", parsed.On.Events, test.events)
			}

			if (parsed.On.WorkflowCall != nil) != test.hasCall {
				t.Errorf(
					"workflow_call present = %v, want %v",
					parsed.On.WorkflowCall != nil,
					test.hasCall,
				)
			}

			if (parsed.On.WorkflowDispatch != nil) != test.hasDispatch {
				t.Errorf(
					"workflow_dispatch present = %v, want %v",
					parsed.On.WorkflowDispatch != nil,
					test.hasDispatch,
				)
			}

			if test.hasDispatch && len(parsed.On.WorkflowDispatch.Inputs) != test.dispatchArgs {
				t.Errorf(
					"workflow_dispatch inputs = %d, want %d",
					len(parsed.On.WorkflowDispatch.Inputs),
					test.dispatchArgs,
				)
			}

			if test.workflows != nil &&
				(parsed.On.WorkflowRun == nil || !slices.Equal(parsed.On.WorkflowRun.Workflows, test.workflows)) {
				t.Errorf(
					"workflow_run = %+v, want workflows %v",
					parsed.On.WorkflowRun,
					test.workflows,
				)
			}

			for _, event := range test.events {
				if !parsed.On.HasEvent(event) {
					t.Errorf("HasEvent(%q) = false", event)
				}
			}

			if parsed.On.HasEvent("schedule") {
				t.Error("HasEvent(\"schedule\") = true for an event that is not there")
			}
		})
	}
}

func TestOnUnmarshalInvalid(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"number":                 "on: 5",
		"list of maps":           "on: [{push: {}}]",
		"invalid workflow_call":  "on:\n  workflow_call: [a]\n",
		"non-string event name":  "on:\n  1: {}\n",
		"invalid dispatch input": "on:\n  workflow_dispatch:\n    inputs: [a]\n",
	}

	for name, input := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var parsed struct {
				On *On `yaml:"on"`
			}

			err := yaml.Unmarshal([]byte(input), &parsed)
			if err == nil {
				t.Errorf("expected an error, got events %v", parsed.On.Events)
			}
		})
	}
}

func TestOnHasEventNil(t *testing.T) {
	t.Parallel()

	var on *On
	if on.HasEvent("push") {
		t.Error("HasEvent on nil 'on' returned true")
	}
}
