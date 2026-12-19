package usedactions

import (
	"fmt"

	"octo-linter/internal/action"
	"octo-linter/internal/dotgithub"
	"octo-linter/internal/linter/glitch"
	"octo-linter/internal/linter/rule"
	"octo-linter/internal/step"
	"octo-linter/internal/workflow"
)

// Source checks if the referenced action (in `uses`) in steps has a valid path.
// This rule can be configured to allow local actions, external actions, or both.
type Source struct {
	FileTypeRequired string
}

// ConfigName returns the name of the rule as defined in the configuration file.
func (r Source) ConfigName(t int) string {
	switch t {
	case rule.DotGithubFileTypeWorkflow:
		return "used_actions_in_workflow_job_steps__source"
	case rule.DotGithubFileTypeAction:
		return "used_actions_in_action_steps__source"
	default:
		return "used_actions_in_*_steps__source"
	}
}

// FileType returns an integer that specifies the file types (action and/or workflow) the rule targets.
func (r Source) FileType() int {
	return rule.DotGithubFileTypeAction | rule.DotGithubFileTypeWorkflow
}

// Validate checks whether the given value is valid for this rule's configuration.
func (r Source) Validate(conf any) error {
	val, ok := conf.(string)
	if !ok {
		return errValueNotString
	}

	if val != ValueLocalOnly && val != ValueLocalOrExternal && val != ValueExternalOnly &&
		val != "" {
		return errValueNotEmptyOrLocalOrExternalOrBoth
	}

	return nil
}

// Lint runs a rule with the specified configuration on a dotgithub.File (action or workflow),
// reports any errors via the given channel, and returns whether the file is compliant.
func (r Source) Lint(
	conf any,
	file dotgithub.File,
	_ *dotgithub.DotGithub,
	chErrors chan<- glitch.Glitch,
) (bool, error) {
	confValue, confIsString := conf.(string)
	if !confIsString {
		return false, errValueNotString
	}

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

	if confValue == "" {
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

	compliant := r.processSteps(steps, refs, fileType, filePath, fileName, chErrors, confValue)

	return compliant, nil
}

//nolint:funlen
func (r Source) processSteps(
	steps []*step.Step,
	refs []stepRef,
	fileType int,
	filePath string,
	fileName string,
	chErrors chan<- glitch.Glitch,
	confValue string,
) bool {
	compliant := true

	for stepIdx, step := range steps {
		errPrefix := refs[stepIdx].prefix

		if step.Uses == "" {
			continue
		}

		isLocal := regexpLocalAction.MatchString(step.Uses) ||
			regexpLocalPath.MatchString(step.Uses)
		// A Docker image, e.g. 'docker://alpine:3.20', comes from outside the repository too.
		isExternal := regexpExternalAction.MatchString(step.Uses) ||
			regexpDockerImage.MatchString(step.Uses)

		if confValue == ValueLocalOnly && !isLocal {
			chErrors <- glitch.Glitch{
				Path: filePath,
				Name: fileName,
				Type: fileType,
				ErrText: fmt.Sprintf(
					"%sstep %d calls action '%s' that is not a valid local path",
					errPrefix,
					refs[stepIdx].number,
					step.Uses,
				),
				RuleName: r.ConfigName(fileType),
				IsError:  false,
				Line:     refs[stepIdx].line("uses"),
			}

			compliant = false
		}

		if confValue == ValueExternalOnly && !isExternal {
			chErrors <- glitch.Glitch{
				Path: filePath,
				Name: fileName,
				Type: fileType,
				ErrText: fmt.Sprintf(
					"%sstep %d calls action '%s' that is not external",
					errPrefix,
					refs[stepIdx].number,
					step.Uses,
				),
				RuleName: r.ConfigName(fileType),
				IsError:  false,
				Line:     refs[stepIdx].line("uses"),
			}

			compliant = false
		}

		if confValue == ValueLocalOrExternal && !isLocal && !isExternal {
			chErrors <- glitch.Glitch{
				Path: filePath,
				Name: fileName,
				Type: fileType,
				ErrText: fmt.Sprintf(
					"%sstep %d calls action '%s' that is neither external nor local",
					errPrefix,
					refs[stepIdx].number,
					step.Uses,
				),
				RuleName: r.ConfigName(fileType),
				IsError:  false,
				Line:     refs[stepIdx].line("uses"),
			}

			compliant = false
		}
	}

	return compliant
}
