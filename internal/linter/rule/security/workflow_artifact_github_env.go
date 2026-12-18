package security

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"octo-linter/internal/dotgithub"
	"octo-linter/internal/linter/glitch"
	"octo-linter/internal/linter/rule"
	"octo-linter/internal/step"
	"octo-linter/internal/workflow"
)

// regexpReadsFile matches a command substitution that reads a file, e.g. '$(cat pr.txt)' or '$(< pr.txt)'.
var regexpReadsFile = regexp.MustCompile(
	"(\\$\\(|`)\\s*(<|(cat|head|tail|jq|yq|sed|awk|cut|grep|sort|uniq|xargs)\\b)",
)

// fileReaders are the commands that print the content of the files given as arguments.
//
//nolint:gochecknoglobals
var fileReaders = map[string]struct{}{
	"awk":  {},
	"cat":  {},
	"cut":  {},
	"grep": {},
	"head": {},
	"jq":   {},
	"sed":  {},
	"sort": {},
	"tail": {},
	"uniq": {},
	"yq":   {},
}

// environmentFiles are the files that set environment variables and the PATH for the next steps.
//
//nolint:gochecknoglobals
var environmentFiles = []string{"GITHUB_ENV", "GITHUB_PATH"}

// WorkflowArtifactInGithubEnv checks for jobs in privileged workflows, i.e. triggered by 'pull_request_target',
// 'issue_comment' or 'workflow_run' after a workflow that runs for pull requests, that download an artifact and
// write data read from a file to GITHUB_ENV or GITHUB_PATH. The artifact can come from a pull request from a fork, and
// a line break in the data can set any variable, e.g. LD_PRELOAD, for the next steps, which have the secrets.
type WorkflowArtifactInGithubEnv struct{}

// ConfigName returns the name of the rule as defined in the configuration file.
func (r WorkflowArtifactInGithubEnv) ConfigName(int) string {
	return "security__workflow_privileged_trigger_no_artifact_in_github_env"
}

// FileType returns an integer that specifies the file types (action and/or workflow) the rule targets.
func (r WorkflowArtifactInGithubEnv) FileType() int {
	return rule.DotGithubFileTypeWorkflow
}

// Validate checks whether the given value is valid for this rule's configuration.
func (r WorkflowArtifactInGithubEnv) Validate(conf any) error {
	if _, ok := conf.(bool); !ok {
		return errValueNotBool
	}

	return nil
}

// Lint runs a rule with the specified configuration on a dotgithub.File (action or workflow),
// reports any errors via the given channel, and returns whether the file is compliant.
func (r WorkflowArtifactInGithubEnv) Lint(
	conf any,
	file dotgithub.File,
	dotGithub *dotgithub.DotGithub,
	chErrors chan<- glitch.Glitch,
) (bool, error) {
	err := r.Validate(conf)
	if err != nil {
		return false, err
	}

	if file.GetType() != rule.DotGithubFileTypeWorkflow ||
		!conf.(bool) { //nolint:forcetypeassert // checked in Validate
		return true, nil
	}

	workflowInstance, ok := file.(*workflow.Workflow)
	if !ok {
		return false, errFileInvalidType
	}

	triggers := privilegedTriggers(workflowInstance, dotGithub)
	if triggers == "" {
		return true, nil
	}

	jobNames := make([]string, 0, len(workflowInstance.Jobs))
	for jobName := range workflowInstance.Jobs {
		jobNames = append(jobNames, jobName)
	}

	sort.Strings(jobNames)

	compliant := true

	for _, jobName := range jobNames {
		job := workflowInstance.Jobs[jobName]
		if job == nil {
			continue
		}

		for _, write := range artifactInGithubEnvWrites(job.Steps) {
			location := newStepLocation(
				workflowInstance.Positions,
				"jobs",
				jobName,
				"steps",
				write.stepIndex,
			)

			compliant = false

			chErrors <- glitch.Glitch{
				Path: workflowInstance.Path,
				Name: workflowInstance.DisplayName,
				Type: rule.DotGithubFileTypeWorkflow,
				ErrText: fmt.Sprintf(
					"job '%s' runs on %s with the secrets of the repository, and %s; a line break in the data "+
						"can set any variable, e.g. LD_PRELOAD, and take over the next steps, so check the data "+
						"before writing it, e.g. that it is a number",
					jobName,
					triggers,
					write.message,
				),
				RuleName: r.ConfigName(rule.DotGithubFileTypeWorkflow),
				IsError:  false,
				Line:     location.snippetLine(write.run, "'"+write.command+"'", "run"),
			}
		}
	}

	return compliant, nil
}

// privilegedTriggers returns the events of the workflow that run it with the secrets for pull requests from forks,
// as a part of a message, or an empty string when there are none.
func privilegedTriggers(
	workflowInstance *workflow.Workflow,
	dotGithub *dotgithub.DotGithub,
) string {
	triggers := []string{}

	for _, event := range privilegedPullRequestEvents {
		if workflowInstance.On.HasEvent(event) {
			triggers = append(triggers, "'"+event+"'")
		}
	}

	if workflowInstance.On != nil && workflowInstance.On.WorkflowRun != nil {
		sources := pullRequestSourceWorkflows(workflowInstance.On.WorkflowRun.Workflows, dotGithub)
		if len(sources) > 0 {
			triggers = append(triggers, fmt.Sprintf(
				"'workflow_run' after %s, which runs for pull requests,",
				strings.Join(sources, " and "),
			))
		}
	}

	return strings.Join(triggers, " and ")
}

// artifactInGithubEnvMessages returns a message for each write of data read from a file to GITHUB_ENV or GITHUB_PATH
// after a step that downloads an artifact.
func artifactInGithubEnvWrites(steps []*step.Step) []artifactWrite {
	downloadLabel := ""
	writes := []artifactWrite{}

	for index, stepInstance := range steps {
		if stepInstance == nil {
			continue
		}

		label := stepLabel(stepInstance, index)

		if downloadLabel == "" {
			if !downloadsArtifact(stepInstance) {
				continue
			}

			downloadLabel = label

			// A script can download the artifact and use it right away.
			for _, write := range fileDataWrites(stepInstance.Run) {
				writes = append(writes, artifactWrite{
					message: fmt.Sprintf(
						"%s downloads an artifact, and '%s' writes data read from a file to %s",
						label,
						write.command,
						write.file,
					),
					stepIndex: index,
					command:   write.command,
					run:       stepInstance.Run,
				})
			}

			continue
		}

		for _, write := range fileDataWrites(stepInstance.Run) {
			writes = append(writes, artifactWrite{
				message: fmt.Sprintf(
					"%s downloads an artifact, and %s: '%s' writes data read from a file to %s",
					downloadLabel,
					label,
					write.command,
					write.file,
				),
				stepIndex: index,
				command:   write.command,
				run:       stepInstance.Run,
			})
		}
	}

	return writes
}

// artifactWrite is a command that writes data read from a file to GITHUB_ENV or GITHUB_PATH after an artifact is
// downloaded.
type artifactWrite struct {
	message   string
	stepIndex int
	command   string
	run       string
}

// downloadsArtifact returns whether the step downloads an artifact of another workflow run.
func downloadsArtifact(stepInstance *step.Step) bool {
	name, _, _ := strings.Cut(stepInstance.Uses, "@")

	switch strings.ToLower(name) {
	case "actions/download-artifact":
		return stepInstance.With["run-id"] != ""
	case "dawidd6/action-download-artifact":
		return true
	case "actions/github-script":
		return strings.Contains(stepInstance.With["script"], "downloadArtifact")
	}

	for _, command := range scriptCommands(stepInstance.Run) {
		if command.name == "gh" && len(command.args) >= 2 && command.args[0] == "run" &&
			command.args[1] == "download" {
			return true
		}
	}

	return false
}

// fileDataWrite is a command that writes data read from a file to an environment file.
type fileDataWrite struct {
	command string
	file    string
}

// fileDataWrites returns the commands of the script that write data read from a file to GITHUB_ENV or GITHUB_PATH:
// directly ('cat vars.txt >> "$GITHUB_ENV"'), with a command substitution ('echo "PR=$(cat pr.txt)"'), from
// a command earlier in the pipeline, or with a variable set from a file earlier in the script.
func fileDataWrites(script string) []fileDataWrite {
	if script == "" {
		return nil
	}

	writes := []fileDataWrite{}
	fileVars := []string{}

	for _, pipeline := range parseShellScript(script) {
		readsFile := false

		for _, command := range pipeline.commands {
			fileVars = withoutValidatedVars(command, fileVars)

			for name, value := range command.assignments {
				if regexpReadsFile.MatchString(value) || referencesVar(value, fileVars) {
					fileVars = append(fileVars, name)
				}
			}

			readsFile = readsFile || readsFileData(command, fileVars)

			environmentFile := writtenEnvironmentFile(command)
			if environmentFile != "" && readsFile {
				writes = append(
					writes,
					fileDataWrite{command: command.text(), file: environmentFile},
				)
			}
		}
	}

	return writes
}

// readsFileData returns whether the output of the command can contain data read from a file.
func readsFileData(command *shellCommand, fileVars []string) bool {
	text := command.refText()
	if regexpReadsFile.MatchString(text) || referencesVar(text, fileVars) {
		return true
	}

	if _, isReader := fileReaders[command.name]; !isReader {
		return false
	}

	for _, arg := range command.args {
		if !strings.HasPrefix(arg, "-") {
			return true
		}
	}

	return false
}

// writtenEnvironmentFile returns GITHUB_ENV or GITHUB_PATH when the command writes to it.
func writtenEnvironmentFile(command *shellCommand) string {
	targets := command.stdoutTargets
	if command.name == "tee" {
		targets = append(targets, command.args...)
	}

	for _, target := range targets {
		for _, environmentFile := range environmentFiles {
			if strings.Contains(target, environmentFile) {
				return environmentFile
			}
		}
	}

	return ""
}

// withoutValidatedVars returns the variables without the ones that the command checks against a regular expression,
// e.g. '[[ "$PR" =~ ^[0-9]+$ ]]', so that a variable that is checked is not reported.
func withoutValidatedVars(command *shellCommand, names []string) []string {
	text := command.text()
	if !strings.Contains(text, "=~") {
		return names
	}

	kept := []string{}

	for _, name := range names {
		if !referencesVar(text, []string{name}) {
			kept = append(kept, name)
		}
	}

	return kept
}
