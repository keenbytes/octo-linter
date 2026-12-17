package workflow

import (
	"errors"
	"fmt"
	"slices"

	"gopkg.in/yaml.v2"
)

const (
	eventWorkflowCall     = "workflow_call"
	eventWorkflowDispatch = "workflow_dispatch"
	eventWorkflowRun      = "workflow_run"
)

var (
	errOnInvalidType = errors.New(
		"'on' must be an event name, a list of event names or a map of events",
	)
	errOnInvalidEventName  = errors.New("event name in 'on' must be a string")
	errOnInvalidEventValue = errors.New("invalid event configuration in 'on'")
)

// On represents a 'on' field in a GitHub Actions workflow parsed from YAML.
//
// GitHub accepts three forms of the field: a single event name (on: push), a list of
// event names (on: [push, pull_request]) and a map of events with their configuration.
// All of them are parsed into this struct.
type On struct {
	WorkflowCall     *Call     `yaml:"workflow_call"`
	WorkflowDispatch *Dispatch `yaml:"workflow_dispatch"`
	WorkflowRun      *Run      `yaml:"workflow_run"`

	// Events contains the names of all the events that trigger the workflow, in the order
	// they appear in the file.
	Events []string `yaml:"-"`
}

// HasEvent returns true when the workflow is triggered by the given event.
func (o *On) HasEvent(name string) bool {
	if o == nil {
		return false
	}

	return slices.Contains(o.Events, name)
}

// UnmarshalYAML parses all the forms of the 'on' field.
func (o *On) UnmarshalYAML(unmarshal func(any) error) error {
	var raw any

	err := unmarshal(&raw)
	if err != nil {
		return fmt.Errorf("%w: %w", errOnInvalidType, err)
	}

	switch value := raw.(type) {
	case string:
		o.setEvents([]string{value})

		return nil
	case []any:
		names := make([]string, 0, len(value))

		for _, item := range value {
			name, isString := item.(string)
			if !isString {
				return fmt.Errorf("%w: %v", errOnInvalidEventName, item)
			}

			names = append(names, name)
		}

		o.setEvents(names)

		return nil
	case map[any]any:
		return o.unmarshalMap(unmarshal)
	default:
		return errOnInvalidType
	}
}

// unmarshalMap parses the map form of the 'on' field.
func (o *On) unmarshalMap(unmarshal func(any) error) error {
	var events yaml.MapSlice

	err := unmarshal(&events)
	if err != nil {
		return fmt.Errorf("%w: %w", errOnInvalidType, err)
	}

	names := make([]string, 0, len(events))

	for _, event := range events {
		name, isString := event.Key.(string)
		if !isString {
			return fmt.Errorf("%w: %v", errOnInvalidEventName, event.Key)
		}

		names = append(names, name)
	}

	// Configuration of the events that the linter reads.
	var configs struct {
		WorkflowCall     *Call     `yaml:"workflow_call"`
		WorkflowDispatch *Dispatch `yaml:"workflow_dispatch"`
		WorkflowRun      *Run      `yaml:"workflow_run"`
	}

	err = unmarshal(&configs)
	if err != nil {
		return fmt.Errorf("%w: %w", errOnInvalidEventValue, err)
	}

	o.WorkflowCall = configs.WorkflowCall
	o.WorkflowDispatch = configs.WorkflowDispatch
	o.WorkflowRun = configs.WorkflowRun
	o.setEvents(names)

	return nil
}

// setEvents sets the list of events. An event that can be configured but has no
// configuration (e.g. 'on: [workflow_dispatch]' or 'workflow_dispatch:' with an empty
// value) gets an empty configuration so that it is not mistaken for a missing event.
func (o *On) setEvents(names []string) {
	o.Events = names

	if o.WorkflowCall == nil && o.HasEvent(eventWorkflowCall) {
		o.WorkflowCall = &Call{Inputs: nil}
	}

	if o.WorkflowDispatch == nil && o.HasEvent(eventWorkflowDispatch) {
		o.WorkflowDispatch = &Dispatch{Inputs: nil}
	}

	if o.WorkflowRun == nil && o.HasEvent(eventWorkflowRun) {
		o.WorkflowRun = &Run{Workflows: nil}
	}
}
