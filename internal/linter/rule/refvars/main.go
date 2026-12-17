// Package refvars contains rules checking variables referenced in action or workflow steps, eg. ${{ var }}.
package refvars

import (
	"errors"
	"fmt"
	"regexp"
	"sort"

	"octo-linter/internal/action"
	"octo-linter/internal/linter/glitch"
	"octo-linter/internal/linter/rule"
	"octo-linter/internal/step"
	"octo-linter/internal/workflow"
)

var (
	errFileInvalidType = errors.New("file is of invalid type")
	errValueNotBool    = errors.New("value should be bool")
)

var (
	regexpReferenceInDoubleQuote = regexp.MustCompile(`\"\${{[ ]*([a-zA-Z0-9\-_.]+)[ ]*}}\"`)
	regexpReference              = regexp.MustCompile(`\${{[ ]*([a-zA-Z0-9\-_]+)[ ]*}}`)
)

func processActionForRegexp(
	ruleConfigName string,
	actionInstance *action.Action,
	regexpToMatch *regexp.Regexp,
	chErrors chan<- glitch.Glitch,
	errorText string,
) bool {
	foundNotCompliant := false

	found := regexpToMatch.FindAllSubmatch(actionInstance.Raw, -1)
	for _, ref := range found {
		chErrors <- glitch.Glitch{
			Path:     actionInstance.Path,
			Name:     actionInstance.DirName,
			Type:     rule.DotGithubFileTypeAction,
			ErrText:  fmt.Sprintf("calls a variable '%s' that is %s", string(ref[1]), errorText),
			RuleName: ruleConfigName,
			IsError:  false,
		}

		foundNotCompliant = true
	}

	return foundNotCompliant
}

func processWorkflowForRegexp(
	ruleConfigName string,
	workflowInstance *workflow.Workflow,
	regexpToMatch *regexp.Regexp,
	chErrors chan<- glitch.Glitch,
	errorText string,
) bool {
	foundNotCompliant := false

	found := regexpToMatch.FindAllSubmatch(workflowInstance.Raw, -1)
	for _, ref := range found {
		chErrors <- glitch.Glitch{
			Path:     workflowInstance.Path,
			Name:     workflowInstance.DisplayName,
			Type:     rule.DotGithubFileTypeWorkflow,
			ErrText:  fmt.Sprintf("calls a variable '%s' that is %s", string(ref[1]), errorText),
			RuleName: ruleConfigName,
			IsError:  false,
		}

		foundNotCompliant = true
	}

	return foundNotCompliant
}

// runScript is the 'run' script of a step with a description of where it is.
type runScript struct {
	label string
	run   string
}

// runScripts returns the 'run' scripts of the steps of a workflow or an action in a stable order, and the path and
// the name of the file. Only scripts are checked, as double quotes elsewhere, e.g. around a YAML value, do not make
// a shell expand anything.
func runScripts(file any) ([]runScript, string, string, error) {
	switch fileInstance := file.(type) {
	case *workflow.Workflow:
		jobNames := make([]string, 0, len(fileInstance.Jobs))
		for jobName := range fileInstance.Jobs {
			jobNames = append(jobNames, jobName)
		}

		sort.Strings(jobNames)

		scripts := []runScript{}

		for _, jobName := range jobNames {
			if job := fileInstance.Jobs[jobName]; job != nil {
				scripts = append(
					scripts,
					stepScripts(fmt.Sprintf("job '%s', ", jobName), job.Steps)...)
			}
		}

		return scripts, fileInstance.Path, fileInstance.DisplayName, nil
	case *action.Action:
		if fileInstance.Runs == nil {
			return nil, fileInstance.Path, fileInstance.DirName, nil
		}

		return stepScripts(
			"",
			fileInstance.Runs.Steps,
		), fileInstance.Path, fileInstance.DirName, nil
	default:
		return nil, "", "", errFileInvalidType
	}
}

func stepScripts(prefix string, steps []*step.Step) []runScript {
	scripts := []runScript{}

	for index, stepInstance := range steps {
		if stepInstance == nil || stepInstance.Run == "" {
			continue
		}

		label := fmt.Sprintf("step #%d", index+1)

		switch {
		case stepInstance.ID != "":
			label = fmt.Sprintf("step '%s'", stepInstance.ID)
		case stepInstance.Name != "":
			label = fmt.Sprintf("step '%s'", stepInstance.Name)
		}

		scripts = append(scripts, runScript{label: prefix + label, run: stepInstance.Run})
	}

	return scripts
}
