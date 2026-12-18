package naming

import (
	"fmt"

	"octo-linter/internal/action"
	"octo-linter/internal/casematch"
	"octo-linter/internal/dotgithub"
	"octo-linter/internal/linter/glitch"
	"octo-linter/internal/linter/rule"
	"octo-linter/internal/yamlpos"
)

// Action checks if the specified action field adheres to the selected naming convention.
type Action struct {
	Field int
}

const (
	_ = iota
	// ActionFieldInputName specifies that the rule targets the action's input name.
	ActionFieldInputName
	// ActionFieldOutputName specifies that the rule targets the action's output name.
	ActionFieldOutputName
	// ActionFieldReferencedVariable specifies that the rule targets all the variables referenced in the action.
	ActionFieldReferencedVariable
	// ActionFieldStepEnv specifies that the rule targets the 'env' section in the action steps.
	ActionFieldStepEnv
)

// ConfigName returns the name of the rule as defined in the configuration file.
func (r Action) ConfigName(int) string {
	switch r.Field {
	case ActionFieldInputName:
		return "naming_conventions__action_input_name_format"
	case ActionFieldOutputName:
		return "naming_conventions__action_output_name_format"
	case ActionFieldReferencedVariable:
		return "naming_conventions__action_referenced_variable_format"
	case ActionFieldStepEnv:
		return "naming_conventions__action_step_env_format"
	default:
		return "naming_conventions__action_*"
	}
}

// FileType returns an integer that specifies the file types (action and/or workflow) the rule targets.
func (r Action) FileType() int {
	return rule.DotGithubFileTypeAction
}

// Validate checks whether the given value is valid for this rule's configuration.
func (r Action) Validate(conf any) error {
	val, ok := conf.(string)
	if !ok {
		return errValueNotString
	}

	if val != "dash-case" && val != "camelCase" && val != "PascalCase" && val != "ALL_CAPS" {
		return errValueNotValid
	}

	return nil
}

// Lint runs a rule with the specified configuration on a dotgithub.File (action or workflow),
// reports any errors via the given channel, and returns whether the file is compliant.
//
//nolint:gocognit,funlen
func (r Action) Lint(
	conf any,
	file dotgithub.File,
	_ *dotgithub.DotGithub,
	chErrors chan<- glitch.Glitch,
) (bool, error) {
	confValue, confIsString := conf.(string)
	if !confIsString {
		return false, errValueNotString
	}

	if file.GetType() != rule.DotGithubFileTypeAction {
		return true, nil
	}

	actionInstance, ok := file.(*action.Action)
	if !ok {
		return false, errFileInvalidType
	}

	compliant := true

	switch r.Field {
	case ActionFieldInputName:
		for inputName := range actionInstance.Inputs {
			m := casematch.Match(inputName, confValue)
			if !m {
				chErrors <- glitch.Glitch{
					Path:     actionInstance.Path,
					Name:     actionInstance.DirName,
					Type:     rule.DotGithubFileTypeAction,
					ErrText:  fmt.Sprintf("input '%s' must be %s", inputName, confValue),
					RuleName: r.ConfigName(0),
					IsError:  false,
					Line:     actionInstance.Line("inputs", inputName),
				}

				compliant = false
			}
		}
	case ActionFieldOutputName:
		for outputName := range actionInstance.Outputs {
			m := casematch.Match(outputName, confValue)
			if !m {
				chErrors <- glitch.Glitch{
					Path:     actionInstance.Path,
					Name:     actionInstance.DirName,
					Type:     rule.DotGithubFileTypeAction,
					ErrText:  fmt.Sprintf("output '%s' must be %s", outputName, confValue),
					RuleName: r.ConfigName(0),
					IsError:  false,
					Line:     actionInstance.Line("outputs", outputName),
				}

				compliant = false
			}
		}
	case ActionFieldReferencedVariable:
		varTypes := []string{"env", "vars", "secrets"}
		for _, v := range varTypes {
			re := regexpRefs[v]
			if re == nil {
				continue
			}

			found := yamlpos.FindAll(re, actionInstance.Raw)
			for _, refVar := range found {
				m := casematch.Match(string(refVar.Groups[1]), confValue)
				if !m {
					chErrors <- glitch.Glitch{
						Path:     actionInstance.Path,
						Name:     actionInstance.DirName,
						Type:     rule.DotGithubFileTypeAction,
						ErrText:  fmt.Sprintf("references a variable '%s' that must be %s", string(refVar.Groups[1]), confValue),
						RuleName: r.ConfigName(0),
						IsError:  false,
						Line:     refVar.Line,
					}

					compliant = false
				}
			}
		}
	case ActionFieldStepEnv:
		if len(actionInstance.Runs.Steps) == 0 {
			return true, nil
		}

		for stepIdx, step := range actionInstance.Runs.Steps {
			if len(step.Env) == 0 {
				continue
			}

			for envName := range step.Env {
				m := casematch.Match(envName, confValue)
				if !m {
					chErrors <- glitch.Glitch{
						Path:     actionInstance.Path,
						Name:     actionInstance.DirName,
						Type:     rule.DotGithubFileTypeAction,
						ErrText:  fmt.Sprintf("step %d env '%s' must be %s", stepIdx+1, envName, confValue),
						RuleName: r.ConfigName(0),
						IsError:  false,
						Line:     actionInstance.Line("runs", "steps", stepIdx, "env", envName),
					}

					compliant = false
				}
			}
		}
	}

	return compliant, nil
}
