package security

import (
	"fmt"
	"sort"
	"strings"

	"octo-linter/internal/action"
	"octo-linter/internal/dotgithub"
	"octo-linter/internal/linter/glitch"
	"octo-linter/internal/linter/rule"
	"octo-linter/internal/step"
	"octo-linter/internal/workflow"
)

const (
	// CheckEnvDump finds commands that print all environment variables, e.g. 'env', in a step using secrets.
	CheckEnvDump = "env-dump"
	// CheckXtrace finds 'set -x' and shells with '-x', which print every command with expanded variables,
	// in a step using secrets.
	CheckXtrace = "xtrace"
	// CheckInterpolation finds secrets put straight into the script with '${{ }}'.
	CheckInterpolation = "interpolation"
	// CheckTransform finds secrets changed, e.g. with 'base64', and printed, which GitHub does not mask.
	CheckTransform = "transform"
	// CheckUnmaskedOutput finds secrets that GitHub does not mask written to GITHUB_OUTPUT, GITHUB_ENV or
	// GITHUB_STATE without '::add-mask::'.
	CheckUnmaskedOutput = "unmasked-output"
	// CheckCredentialsPrint finds commands that print credentials, e.g. 'aws ecr get-login-password'.
	CheckCredentialsPrint = "credentials-print"
)

//nolint:gochecknoglobals
var runChecks = map[string]struct {
	configName string
	function   func(analysis *runAnalysis) []string
}{
	CheckEnvDump:          {"run_no_env_dump", checkEnvDump},
	CheckXtrace:           {"run_no_xtrace_with_secrets", checkXtrace},
	CheckInterpolation:    {"run_no_secrets_interpolation", checkInterpolation},
	CheckTransform:        {"run_no_secret_transform", checkTransform},
	CheckUnmaskedOutput:   {"run_no_unmasked_secret_output", checkUnmaskedOutput},
	CheckCredentialsPrint: {"run_no_credentials_print", checkCredentialsPrint},
}

// RunSecretLeaks checks 'run' steps for ways of leaking secrets to the log. Check selects one of the checks, see
// the Check* constants. Most of the checks are heuristics, as the scripts are not fully parsed.
type RunSecretLeaks struct {
	Check            string
	FileTypeRequired string
}

// ConfigName returns the name of the rule as defined in the configuration file.
func (r RunSecretLeaks) ConfigName(t int) string {
	name := runChecks[r.Check].configName

	switch t {
	case rule.DotGithubFileTypeWorkflow:
		return "security__workflow_" + name
	case rule.DotGithubFileTypeAction:
		return "security__action_" + name
	default:
		return "security__*_" + name
	}
}

// FileType returns an integer that specifies the file types (action and/or workflow) the rule targets.
func (r RunSecretLeaks) FileType() int {
	return rule.DotGithubFileTypeAction | rule.DotGithubFileTypeWorkflow
}

// Validate checks whether the given value is valid for this rule's configuration.
func (r RunSecretLeaks) Validate(conf any) error {
	if _, isKnown := runChecks[r.Check]; !isKnown {
		return fmt.Errorf("%w: '%s'", errUnknownRunCheck, r.Check)
	}

	if _, ok := conf.(bool); !ok {
		return errValueNotBool
	}

	return nil
}

// Lint runs a rule with the specified configuration on a dotgithub.File (action or workflow),
// reports any errors via the given channel, and returns whether the file is compliant.
func (r RunSecretLeaks) Lint(
	conf any,
	file dotgithub.File,
	_ *dotgithub.DotGithub,
	chErrors chan<- glitch.Glitch,
) (bool, error) {
	err := r.Validate(conf)
	if err != nil {
		return false, err
	}

	fileTypeRequired := rule.DotGithubFileTypeWorkflow
	if r.FileTypeRequired == "action" {
		fileTypeRequired = rule.DotGithubFileTypeAction
	}

	if file.GetType() != fileTypeRequired ||
		!conf.(bool) { //nolint:forcetypeassert // checked in Validate
		return true, nil
	}

	steps, path, name, err := r.runSteps(file)
	if err != nil {
		return false, err
	}

	compliant := true
	check := runChecks[r.Check].function

	for _, runStepInstance := range steps {
		analysis := analyseRun(
			runStepInstance.step.Run,
			runStepInstance.shell,
			runStepInstance.env,
			runStepInstance.inputs,
		)

		reported := map[string]struct{}{}

		for _, message := range check(analysis) {
			if _, isReported := reported[message]; isReported {
				continue
			}

			reported[message] = struct{}{}
			compliant = false

			chErrors <- glitch.Glitch{
				Path:     path,
				Name:     name,
				Type:     fileTypeRequired,
				ErrText:  runStepInstance.label + ": " + message,
				RuleName: r.ConfigName(fileTypeRequired),
				IsError:  false,
				Line:     runStepInstance.messageLine(message),
			}
		}
	}

	return compliant, nil
}

// runStep is a step with 'run' and its context.
type runStep struct {
	label    string
	step     *step.Step
	shell    string
	env      []map[string]string
	inputs   []string
	location stepLocation
}

// runSteps returns the steps with 'run' of a workflow or an action, and the path and the name of the file.
func (r RunSecretLeaks) runSteps(file dotgithub.File) ([]*runStep, string, string, error) {
	switch fileInstance := file.(type) {
	case *workflow.Workflow:
		return workflowRunSteps(fileInstance), fileInstance.Path, fileInstance.DisplayName, nil
	case *action.Action:
		return actionRunSteps(fileInstance), fileInstance.Path, fileInstance.DirName, nil
	default:
		return nil, "", "", errFileInvalidType
	}
}

func workflowRunSteps(workflowInstance *workflow.Workflow) []*runStep {
	inputs := []string{}

	if workflowInstance.On != nil && workflowInstance.On.WorkflowCall != nil {
		for input := range workflowInstance.On.WorkflowCall.Inputs {
			inputs = append(inputs, input)
		}
	}

	if workflowInstance.On != nil && workflowInstance.On.WorkflowDispatch != nil {
		for input := range workflowInstance.On.WorkflowDispatch.Inputs {
			inputs = append(inputs, input)
		}
	}

	jobNames := make([]string, 0, len(workflowInstance.Jobs))
	for jobName := range workflowInstance.Jobs {
		jobNames = append(jobNames, jobName)
	}

	sort.Strings(jobNames)

	steps := []*runStep{}

	for _, jobName := range jobNames {
		job := workflowInstance.Jobs[jobName]
		if job == nil {
			continue
		}

		defaultShell := job.Defaults.RunShell()
		if defaultShell == "" {
			defaultShell = workflowInstance.Defaults.RunShell()
		}

		for index, stepInstance := range job.Steps {
			if stepInstance == nil || stepInstance.Run == "" {
				continue
			}

			shell := stepInstance.Shell
			if shell == "" {
				shell = defaultShell
			}

			steps = append(steps, &runStep{
				label:  fmt.Sprintf("job '%s', %s", jobName, stepLabel(stepInstance, index)),
				step:   stepInstance,
				shell:  shell,
				env:    []map[string]string{workflowInstance.Env, job.Env, stepInstance.Env},
				inputs: inputs,
				location: newStepLocation(
					workflowInstance.Positions,
					"jobs", jobName, "steps", index,
				),
			})
		}
	}

	return steps
}

func actionRunSteps(actionInstance *action.Action) []*runStep {
	if actionInstance.Runs == nil {
		return nil
	}

	inputs := make([]string, 0, len(actionInstance.Inputs))
	for input := range actionInstance.Inputs {
		inputs = append(inputs, input)
	}

	steps := []*runStep{}

	for index, stepInstance := range actionInstance.Runs.Steps {
		if stepInstance == nil || stepInstance.Run == "" {
			continue
		}

		steps = append(steps, &runStep{
			label:  stepLabel(stepInstance, index),
			step:   stepInstance,
			shell:  stepInstance.Shell,
			env:    []map[string]string{stepInstance.Env},
			inputs: inputs,
			location: newStepLocation(
				actionInstance.Positions,
				"runs", "steps", index,
			),
		})
	}

	return steps
}

// stepLabel returns how a step is named in messages: by its id, its name or its number.
func stepLabel(stepInstance *step.Step, index int) string {
	switch {
	case stepInstance.ID != "":
		return fmt.Sprintf("step '%s'", stepInstance.ID)
	case stepInstance.Name != "":
		return fmt.Sprintf("step '%s'", stepInstance.Name)
	default:
		return fmt.Sprintf("step #%d", index+1)
	}
}

// messageLine returns the line in the file that a message about the step points to: of the shell when the
// message is about the shell of the step, or of the part of the script that the message quotes.
func (s *runStep) messageLine(message string) int {
	if strings.HasPrefix(message, "shell '") && s.step.Shell != "" {
		return s.location.line("shell")
	}

	return s.location.snippetLine(s.step.Run, message, "run")
}
