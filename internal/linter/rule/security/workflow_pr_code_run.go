package security

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strings"

	"octo-linter/internal/dotgithub"
	"octo-linter/internal/linter/glitch"
	"octo-linter/internal/linter/rule"
	"octo-linter/internal/step"
	"octo-linter/internal/workflow"
)

// pullRequestRefPattern matches references to the code of a pull request: its refs, its head commit or branch,
// and the repository it comes from.
const pullRequestRefPattern = `refs/pull/|(^|[\s:/+])pull/[^/\s]+/(head|merge)|head\.(sha|ref)\b|` +
	`(github\.|github_)head_ref\b|merge_commit_sha\b|head\.repo\.(full_name|clone_url|ssh_url|git_url)\b`

var regexpPullRequestRef = regexp.MustCompile(`(?i)(` + pullRequestRefPattern + `)`)

// privilegedPullRequestEvents are the events that run a workflow from the base branch, with its secrets and
// write permissions, for pull requests from forks too.
//
//nolint:gochecknoglobals
var privilegedPullRequestEvents = []string{"pull_request_target", "issue_comment"}

// gitCheckoutCommands are the git subcommands that get code into the working tree.
//
//nolint:gochecknoglobals
var gitCheckoutCommands = map[string]struct{}{
	"checkout":    {},
	"cherry-pick": {},
	"clone":       {},
	"fetch":       {},
	"merge":       {},
	"pull":        {},
	"rebase":      {},
	"reset":       {},
	"switch":      {},
	"worktree":    {},
}

// passiveCommands are the commands that do not run the code that was checked out.
//
//nolint:gochecknoglobals
var passiveCommands = map[string]struct{}{
	"cd":     {},
	"echo":   {},
	"gh":     {},
	"git":    {},
	"ls":     {},
	"printf": {},
	"pwd":    {},
	"true":   {},
	":":      {},
}

// WorkflowPullRequestCodeRun checks for jobs in workflows triggered by 'pull_request_target' or 'issue_comment',
// which have the secrets and write permissions of the repository, that check out the code of a pull request and
// then run it. Anyone can open a pull request from a fork, so the code can do anything with the secrets.
type WorkflowPullRequestCodeRun struct{}

// ConfigName returns the name of the rule as defined in the configuration file.
func (r WorkflowPullRequestCodeRun) ConfigName(int) string {
	return "security__workflow_privileged_trigger_no_pr_code_run"
}

// FileType returns an integer that specifies the file types (action and/or workflow) the rule targets.
func (r WorkflowPullRequestCodeRun) FileType() int {
	return rule.DotGithubFileTypeWorkflow
}

// Validate checks whether the given value is valid for this rule's configuration.
func (r WorkflowPullRequestCodeRun) Validate(conf any) error {
	if _, ok := conf.(bool); !ok {
		return errValueNotBool
	}

	return nil
}

// Lint runs a rule with the specified configuration on a dotgithub.File (action or workflow),
// reports any errors via the given channel, and returns whether the file is compliant.
func (r WorkflowPullRequestCodeRun) Lint(
	conf any,
	file dotgithub.File,
	_ *dotgithub.DotGithub,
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

	events := []string{}

	for _, event := range privilegedPullRequestEvents {
		if workflowInstance.On.HasEvent(event) {
			events = append(events, "'"+event+"'")
		}
	}

	if len(events) == 0 {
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

		message, checkoutIndex := pullRequestCodeRunMessage(
			job.Steps,
			[]map[string]string{workflowInstance.Env, job.Env},
			regexpPullRequestRef,
			"the pull request",
		)
		if message == "" {
			continue
		}

		compliant = false

		chErrors <- glitch.Glitch{
			Path: workflowInstance.Path,
			Name: workflowInstance.DisplayName,
			Type: rule.DotGithubFileTypeWorkflow,
			ErrText: fmt.Sprintf(
				"job '%s' runs on %s with the secrets and write permissions of the repository, and %s; "+
					"anyone can open a pull request with code that steals them, so run the code in a workflow "+
					"triggered by 'pull_request' instead",
				jobName,
				strings.Join(events, " and "),
				message,
			),
			RuleName: r.ConfigName(rule.DotGithubFileTypeWorkflow),
			IsError:  false,
			Line:     workflowInstance.Line("jobs", jobName, "steps", checkoutIndex),
		}
	}

	return compliant, nil
}

// pullRequestCodeRunMessage returns what the job does with the code of a pull request, or an empty string when
// it does not check it out and run it. env is the 'env' of the workflow and the job, refs matches references to the
// code, and source says where the code comes from.
func pullRequestCodeRunMessage(
	steps []*step.Step,
	env []map[string]string,
	refs *regexp.Regexp,
	source string,
) (string, int) {
	checkoutLabel := ""
	checkoutIndex := 0

	for index, stepInstance := range steps {
		if stepInstance == nil {
			continue
		}

		label := stepLabel(stepInstance, index)

		if checkoutLabel == "" {
			checkedOut, runsAfter := checksOutPullRequest(stepInstance, env, refs)
			if !checkedOut {
				continue
			}

			if runsAfter {
				return label + " checks out the code of " + source + " and runs it", index
			}

			checkoutLabel = label
			checkoutIndex = index

			continue
		}

		if runsCode(stepInstance) {
			return fmt.Sprintf(
				"%s checks out the code of %s, and %s runs it",
				checkoutLabel,
				source,
				label,
			), checkoutIndex
		}
	}

	return "", 0
}

// checksOutPullRequest returns whether the step checks out the code of a pull request and, for a script, whether
// the script runs a command afterwards. env is the 'env' of the workflow and the job.
func checksOutPullRequest(
	stepInstance *step.Step,
	env []map[string]string,
	refs *regexp.Regexp,
) (bool, bool) {
	refVars := refEnvVars(append(slices.Clone(env), stepInstance.Env), refs)

	name, _, _ := strings.Cut(stepInstance.Uses, "@")
	if strings.EqualFold(name, "actions/checkout") {
		isRef := func(value string) bool {
			return refs.MatchString(value) || referencesVar(value, refVars)
		}

		return isRef(stepInstance.With["ref"]) || isRef(stepInstance.With["repository"]), false
	}

	if stepInstance.Run == "" {
		return false, false
	}

	checkedOut := false

	for _, command := range scriptCommands(stepInstance.Run) {
		if !checkedOut {
			checkedOut = isPullRequestCheckoutCommand(command, refs, refVars)

			continue
		}

		if _, isPassive := passiveCommands[command.name]; !isPassive {
			return true, true
		}
	}

	return checkedOut, false
}

// isPullRequestCheckoutCommand returns whether a command gets the code of a pull request, e.g. 'gh pr checkout'
// or 'git fetch origin pull/1/head'.
func isPullRequestCheckoutCommand(
	command *shellCommand,
	refs *regexp.Regexp,
	refVars []string,
) bool {
	switch command.name {
	case "gh":
		return len(command.args) >= 2 && command.args[0] == "pr" && command.args[1] == "checkout"
	case "git":
		if len(command.args) == 0 {
			return false
		}

		if _, isCheckout := gitCheckoutCommands[command.args[0]]; !isCheckout {
			return false
		}

		return slices.ContainsFunc(command.args[1:], func(arg string) bool {
			return refs.MatchString(arg) || referencesVar(arg, refVars)
		})
	}

	return false
}

// runsCode returns whether the step can run the code in the working tree: a local action, or a script with
// a command other than e.g. 'echo' or 'git'.
func runsCode(stepInstance *step.Step) bool {
	if strings.HasPrefix(stepInstance.Uses, "./") {
		return true
	}

	for _, command := range scriptCommands(stepInstance.Run) {
		if _, isPassive := passiveCommands[command.name]; !isPassive {
			return true
		}
	}

	return false
}

// scriptCommands returns the commands of a script in order. Spaces in '${{ }}' expressions are removed, so that
// each expression stays in one word.
func scriptCommands(script string) []*shellCommand {
	script = regexpExpression.ReplaceAllStringFunc(script, func(expression string) string {
		content := regexpExpression.FindStringSubmatch(expression)[1]

		return "${{" + strings.ReplaceAll(content, " ", "") + "}}"
	})

	commands := []*shellCommand{}

	for _, pipeline := range parseShellScript(script) {
		commands = append(commands, pipeline.commands...)
	}

	return commands
}

// refEnvVars returns the names of the environment variables set to a reference to the code of a pull request, e.g.
// 'HEAD_SHA: ${{ github.event.pull_request.head.sha }}'. env is the 'env' of the workflow, the job and the step, in
// this order: a variable set again later replaces the earlier value.
func refEnvVars(env []map[string]string, refs *regexp.Regexp) []string {
	values := map[string]string{}

	for _, level := range env {
		maps.Copy(values, level)
	}

	names := []string{}

	for name, value := range values {
		if refs.MatchString(value) {
			names = append(names, name)
		}
	}

	return names
}

// referencesVar returns whether the text refers to any of the variables, as '$NAME', '${NAME}' or 'env.NAME'.
func referencesVar(text string, names []string) bool {
	for _, name := range names {
		quoted := regexp.QuoteMeta(name)
		if regexp.MustCompile(`\$(\{` + quoted + `\}|` + quoted + `\b)|\benv\.` + quoted + `\b`).
			MatchString(text) {
			return true
		}
	}

	return false
}
