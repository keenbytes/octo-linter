package security

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"octo-linter/internal/action"
	"octo-linter/internal/dotgithub"
	"octo-linter/internal/linter/glitch"
	"octo-linter/internal/linter/rule"
	"octo-linter/internal/step"
	"octo-linter/internal/workflow"
	"octo-linter/internal/yamlpos"
)

// gitRemoteCommands are the git subcommands that connect to the remote repository, and so can need the credentials
// that 'actions/checkout' persists.
//
//nolint:gochecknoglobals
var gitRemoteCommands = map[string]struct{}{
	"fetch":     {},
	"ls-remote": {},
	"pull":      {},
	"push":      {},
	"submodule": {},
}

// gitOptionsWithValue are the options of git that come before the subcommand and take the next word as value.
//
//nolint:gochecknoglobals
var gitOptionsWithValue = map[string]struct{}{
	"-C":          {},
	"-c":          {},
	"--git-dir":   {},
	"--work-tree": {},
	"--namespace": {},
}

// pushingActions are the actions that push with the credentials persisted by 'actions/checkout'.
//
//nolint:gochecknoglobals
var pushingActions = []string{
	"stefanzweifel/git-auto-commit-action",
	"endbug/add-and-commit",
}

// CheckoutPersistedCredentials checks for 'actions/checkout' steps without 'persist-credentials: false'. By default,
// the action writes the token to '.git/config', where every later step of the job can read it, and where it ends up
// in artifacts that upload the working directory.
type CheckoutPersistedCredentials struct {
	FileTypeRequired string
}

// ConfigName returns the name of the rule as defined in the configuration file.
func (r CheckoutPersistedCredentials) ConfigName(t int) string {
	switch t {
	case rule.DotGithubFileTypeWorkflow:
		return "security__workflow_checkout_no_persisted_credentials"
	case rule.DotGithubFileTypeAction:
		return "security__action_checkout_no_persisted_credentials"
	default:
		return "security__*_checkout_no_persisted_credentials"
	}
}

// FileType returns an integer that specifies the file types (action and/or workflow) the rule targets.
func (r CheckoutPersistedCredentials) FileType() int {
	return rule.DotGithubFileTypeAction | rule.DotGithubFileTypeWorkflow
}

// Validate checks whether the given value is valid for this rule's configuration.
func (r CheckoutPersistedCredentials) Validate(conf any) error {
	if _, ok := conf.(bool); !ok {
		return errValueNotBool
	}

	return nil
}

// Lint runs a rule with the specified configuration on a dotgithub.File (action or workflow),
// reports any errors via the given channel, and returns whether the file is compliant.
func (r CheckoutPersistedCredentials) Lint(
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

	groups, path, name, err := stepGroups(file)
	if err != nil {
		return false, err
	}

	compliant := true

	for _, group := range groups {
		for index, stepInstance := range group.steps {
			if stepInstance == nil || !persistsCredentials(stepInstance) ||
				usesCredentialsLater(group.steps[index+1:]) {
				continue
			}

			compliant = false

			location := newStepLocation(group.positions, append(slices.Clone(group.path), index)...)

			line := location.line("uses")
			if _, isSet := stepInstance.With["persist-credentials"]; isSet {
				line = location.line("with", "persist-credentials")
			}

			chErrors <- glitch.Glitch{
				Path: path,
				Name: name,
				Type: fileTypeRequired,
				ErrText: fmt.Sprintf(
					"%s uses 'actions/checkout' without 'persist-credentials: false', so the token is stored in "+
						"'.git/config', where every later step and any artifact with the working directory can "+
						"read it; set 'persist-credentials: false'",
					group.label+stepLabel(stepInstance, index),
				),
				RuleName: r.ConfigName(fileTypeRequired),
				IsError:  false,
				Line:     line,
			}
		}
	}

	return compliant, nil
}

// stepGroup is the steps of a job, or of a composite action, with the prefix of their labels and their path in
// the file.
type stepGroup struct {
	label     string
	steps     []*step.Step
	positions *yamlpos.Index
	path      []any
}

// stepGroups returns the steps of each job of a workflow, sorted by the name of the job, or the steps of an action.
func stepGroups(file dotgithub.File) ([]stepGroup, string, string, error) {
	switch fileInstance := file.(type) {
	case *workflow.Workflow:
		jobNames := make([]string, 0, len(fileInstance.Jobs))
		for jobName := range fileInstance.Jobs {
			jobNames = append(jobNames, jobName)
		}

		sort.Strings(jobNames)

		groups := make([]stepGroup, 0, len(jobNames))

		for _, jobName := range jobNames {
			job := fileInstance.Jobs[jobName]
			if job == nil {
				continue
			}

			groups = append(groups, stepGroup{
				label:     fmt.Sprintf("job '%s', ", jobName),
				steps:     job.Steps,
				positions: fileInstance.Positions,
				path:      []any{"jobs", jobName, "steps"},
			})
		}

		return groups, fileInstance.Path, fileInstance.DisplayName, nil
	case *action.Action:
		if fileInstance.Runs == nil {
			return nil, fileInstance.Path, fileInstance.DirName, nil
		}

		return []stepGroup{{
			label:     "",
			steps:     fileInstance.Runs.Steps,
			positions: fileInstance.Positions,
			path:      []any{"runs", "steps"},
		}}, fileInstance.Path, fileInstance.DirName, nil
	default:
		return nil, "", "", errFileInvalidType
	}
}

// persistsCredentials returns whether the step uses 'actions/checkout' without 'persist-credentials: false'. A value
// with an expression is not reported, as it is not known.
func persistsCredentials(stepInstance *step.Step) bool {
	name, _, _ := strings.Cut(stepInstance.Uses, "@")
	if !strings.EqualFold(name, "actions/checkout") {
		return false
	}

	value := strings.TrimSpace(stepInstance.With["persist-credentials"])

	return !strings.EqualFold(value, "false") && !strings.Contains(value, "${{")
}

// usesCredentialsLater returns whether any of the steps can need the credentials persisted by 'actions/checkout':
// a script with a git command that connects to the remote repository, e.g. 'git push', or an action that pushes
// with them.
func usesCredentialsLater(steps []*step.Step) bool {
	for _, stepInstance := range steps {
		if stepInstance == nil {
			continue
		}

		name, _, _ := strings.Cut(stepInstance.Uses, "@")

		isPushing := slices.ContainsFunc(pushingActions, func(pushing string) bool {
			return strings.EqualFold(name, pushing)
		})
		if isPushing {
			return true
		}

		for _, command := range scriptCommands(stepInstance.Run) {
			if command.name == "git" && isGitRemoteCommand(command.args) {
				return true
			}
		}
	}

	return false
}

// isGitRemoteCommand returns whether the arguments of git start with a subcommand that connects to the remote
// repository. Options before the subcommand, e.g. '-C dir', are skipped.
func isGitRemoteCommand(args []string) bool {
	for index := 0; index < len(args); index++ {
		arg := args[index]

		if _, hasValue := gitOptionsWithValue[arg]; hasValue {
			index++

			continue
		}

		if strings.HasPrefix(arg, "-") {
			continue
		}

		_, isRemote := gitRemoteCommands[arg]

		return isRemote
	}

	return false
}
