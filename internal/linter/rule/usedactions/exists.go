package usedactions

import (
	"errors"
	"fmt"
	"strings"

	"octo-linter/internal/action"
	"octo-linter/internal/dotgithub"
	"octo-linter/internal/linter/glitch"
	"octo-linter/internal/linter/rule"
	"octo-linter/internal/step"
	"octo-linter/internal/workflow"
)

// Exists verifies that the action referenced in a step actually exists.
type Exists struct {
	FileTypeRequired string
}

var errConfValue = errors.New("config value is invalid")

func errGettingConfValue(err error) error {
	return fmt.Errorf("%w: %s", errConfValue, err.Error())
}

// ConfigName returns the name of the rule as defined in the configuration file.
func (r Exists) ConfigName(t int) string {
	switch t {
	case rule.DotGithubFileTypeWorkflow:
		return "used_actions_in_workflow_job_steps__must_exist"
	case rule.DotGithubFileTypeAction:
		return "used_actions_in_action_steps__must_exist"
	default:
		return "used_actions_in_*_steps__must_exist"
	}
}

// FileType returns an integer that specifies the file types (action and/or workflow) the rule targets.
func (r Exists) FileType() int {
	return rule.DotGithubFileTypeAction | rule.DotGithubFileTypeWorkflow
}

// Validate checks whether the given value is valid for this rule's configuration.
func (r Exists) Validate(conf any) error {
	vals, ok := conf.([]any)
	if !ok {
		return errValueNotStringArray
	}

	for _, v := range vals {
		source, ok := v.(string)
		if !ok {
			return errValueNotStringArray
		}

		if source != "local" && source != "external" {
			return errValueNotLocalAndOrExternal
		}
	}

	return nil
}

// Lint runs a rule with the specified configuration on a dotgithub.File (action or workflow),
// reports any errors via the given channel, and returns whether the file is compliant.
func (r Exists) Lint(
	conf any,
	file dotgithub.File,
	dotGithub *dotgithub.DotGithub,
	chErrors chan<- glitch.Glitch,
) (bool, error) {
	var fileTypeRequired int
	if r.FileTypeRequired == "action" {
		fileTypeRequired = rule.DotGithubFileTypeAction
	}

	if r.FileTypeRequired == "workflow" {
		fileTypeRequired = rule.DotGithubFileTypeWorkflow
	}

	if file.GetType() != fileTypeRequired {
		return true, nil
	}

	checkLocal, checkExternal, err := r.getChecks(conf)
	if err != nil {
		return false, errGettingConfValue(err)
	}

	if !checkLocal && !checkExternal {
		return true, nil
	}

	var (
		steps    []*step.Step
		refs     []stepRef
		fileType int
		filePath string
		fileName string
	)

	if file.GetType() == rule.DotGithubFileTypeAction {
		actionInstance, ok := file.(*action.Action)
		if !ok {
			return false, errFileInvalidType
		}

		if len(actionInstance.Runs.Steps) == 0 {
			return true, nil
		}

		steps, refs, fileType, filePath, fileName = getStepsFromAction(actionInstance)
	}

	if file.GetType() == rule.DotGithubFileTypeWorkflow {
		workflowInstance, ok := file.(*workflow.Workflow)
		if !ok {
			return false, errFileInvalidType
		}

		if len(workflowInstance.Jobs) == 0 {
			return true, nil
		}

		steps, refs, fileType, filePath, fileName = getStepsFromWorkflow(workflowInstance)
	}

	compliant := r.processSteps(
		steps,
		refs,
		fileType,
		filePath,
		fileName,
		chErrors,
		checkLocal,
		checkExternal,
		dotGithub,
	)

	return compliant, nil
}

func (r Exists) processSteps(
	steps []*step.Step,
	refs []stepRef,
	fileType int,
	filePath string,
	fileName string,
	chErrors chan<- glitch.Glitch,
	checkLocal bool,
	checkExternal bool,
	dotGithub *dotgithub.DotGithub,
) bool {
	compliant := true

	for stepIdx, step := range steps {
		errPrefix := refs[stepIdx].prefix

		if step.Uses == "" {
			continue
		}

		isLocal := regexpLocalAction.MatchString(step.Uses)
		isExternal := regexpExternalAction.MatchString(step.Uses)

		if checkLocal && isLocal {
			actionName := strings.ReplaceAll(step.Uses, "./.github/actions/", "")

			actionInstance := dotGithub.GetAction(actionName)
			if actionInstance == nil {
				compliant = false

				chErrors <- glitch.Glitch{
					Path: filePath,
					Name: fileName,
					Type: fileType,
					ErrText: fmt.Sprintf(
						"%sstep %d calls non-existing local action '%s'",
						errPrefix,
						refs[stepIdx].number,
						actionName,
					),
					RuleName: r.ConfigName(fileType),
					IsError:  false,
					Line:     refs[stepIdx].line("uses"),
				}
			}
		}

		if checkExternal && isExternal {
			actionInstance := dotGithub.GetExternalAction(step.Uses)
			if actionInstance == nil {
				compliant = false

				chErrors <- glitch.Glitch{
					Path: filePath,
					Name: fileName,
					Type: fileType,
					ErrText: fmt.Sprintf(
						"%sstep %d calls non-existing external action '%s'",
						errPrefix,
						refs[stepIdx].number,
						step.Uses,
					),
					RuleName: r.ConfigName(fileType),
					IsError:  false,
					Line:     refs[stepIdx].line("uses"),
				}
			}
		}
	}

	return compliant
}

func (r Exists) getChecks(conf any) (bool, bool, error) {
	var (
		checkLocal    bool
		checkExternal bool
	)

	valInterfaces, confIsInterfaceArray := conf.([]any)
	if !confIsInterfaceArray {
		return false, false, errValueNotStringArray
	}

	for _, valInterface := range valInterfaces {
		val, ok := valInterface.(string)
		if !ok {
			return false, false, errValueNotStringArray
		}

		if val == "local" {
			checkLocal = true
		}

		if val == "external" {
			checkExternal = true
		}
	}

	return checkLocal, checkExternal, nil
}
