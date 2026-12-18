package security

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"octo-linter/internal/action"
	"octo-linter/internal/dotgithub"
	"octo-linter/internal/linter/glitch"
	"octo-linter/internal/linter/rule"
	"octo-linter/internal/step"
	"octo-linter/internal/workflow"
)

// untrustedPaths are the context fields that anyone can set, e.g. by opening a pull request from a fork or by
// writing a comment. '*' stands for any array index. Based on the list of GitHub Security Lab.
//
//nolint:gochecknoglobals
var untrustedPaths = [][]string{
	strings.Split("github.head_ref", "."),
	strings.Split("github.event.issue.title", "."),
	strings.Split("github.event.issue.body", "."),
	strings.Split("github.event.pull_request.title", "."),
	strings.Split("github.event.pull_request.body", "."),
	strings.Split("github.event.pull_request.head.ref", "."),
	strings.Split("github.event.pull_request.head.label", "."),
	strings.Split("github.event.pull_request.head.repo.default_branch", "."),
	strings.Split("github.event.pull_request.head.repo.description", "."),
	strings.Split("github.event.pull_request.head.repo.homepage", "."),
	strings.Split("github.event.discussion.title", "."),
	strings.Split("github.event.discussion.body", "."),
	strings.Split("github.event.comment.body", "."),
	strings.Split("github.event.review.body", "."),
	strings.Split("github.event.review_comment.body", "."),
	strings.Split("github.event.pages.*.page_name", "."),
	strings.Split("github.event.commits.*.message", "."),
	strings.Split("github.event.commits.*.author.name", "."),
	strings.Split("github.event.commits.*.author.email", "."),
	strings.Split("github.event.commits.*.committer.name", "."),
	strings.Split("github.event.commits.*.committer.email", "."),
	strings.Split("github.event.head_commit.message", "."),
	strings.Split("github.event.head_commit.author.name", "."),
	strings.Split("github.event.head_commit.author.email", "."),
	strings.Split("github.event.head_commit.committer.name", "."),
	strings.Split("github.event.head_commit.committer.email", "."),
	strings.Split("github.event.merge_group.head_commit.message", "."),
	strings.Split("github.event.merge_group.head_commit.author.name", "."),
	strings.Split("github.event.merge_group.head_commit.author.email", "."),
	strings.Split("github.event.workflow_run.head_commit.message", "."),
	strings.Split("github.event.workflow_run.head_commit.author.name", "."),
	strings.Split("github.event.workflow_run.head_commit.author.email", "."),
	strings.Split("github.event.workflow_run.head_branch", "."),
	strings.Split("github.event.workflow_run.display_title", "."),
	strings.Split("github.event.workflow_run.pull_requests.*.head.ref", "."),
}

var (
	regexpExpressionString    = regexp.MustCompile(`'(?:[^']|'')*'`)
	regexpExpressionKeyIndex  = regexp.MustCompile(`\[\s*'([A-Za-z0-9_-]+)'\s*\]`)
	regexpExpressionAnyIndex  = regexp.MustCompile(`\[[^\]]*\]`)
	regexpExpressionGithubRef = regexp.MustCompile(
		`(?i)(?:^|[^A-Za-z0-9_.-])(github(?:\.[A-Za-z0-9_*-]+)*)`,
	)
)

// UntrustedInputInterpolation checks for '${{ }}' expressions with data that anyone can set, e.g. the title of
// a pull request, put straight into a 'run' script or into the code of 'actions/github-script'. Such a value can
// change the code that is run (script injection).
type UntrustedInputInterpolation struct {
	FileTypeRequired string
}

// ConfigName returns the name of the rule as defined in the configuration file.
func (r UntrustedInputInterpolation) ConfigName(t int) string {
	switch t {
	case rule.DotGithubFileTypeWorkflow:
		return "security__workflow_run_no_untrusted_input_interpolation"
	case rule.DotGithubFileTypeAction:
		return "security__action_run_no_untrusted_input_interpolation"
	default:
		return "security__*_run_no_untrusted_input_interpolation"
	}
}

// FileType returns an integer that specifies the file types (action and/or workflow) the rule targets.
func (r UntrustedInputInterpolation) FileType() int {
	return rule.DotGithubFileTypeAction | rule.DotGithubFileTypeWorkflow
}

// Validate checks whether the given value is valid for this rule's configuration.
func (r UntrustedInputInterpolation) Validate(conf any) error {
	if _, ok := conf.(bool); !ok {
		return errValueNotBool
	}

	return nil
}

// Lint runs a rule with the specified configuration on a dotgithub.File (action or workflow),
// reports any errors via the given channel, and returns whether the file is compliant.
func (r UntrustedInputInterpolation) Lint(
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

	steps, path, name, err := labelledSteps(file)
	if err != nil {
		return false, err
	}

	compliant := true

	for _, labelled := range steps {
		for _, finding := range untrustedInputFindings(labelled.step) {
			compliant = false

			chErrors <- glitch.Glitch{
				Path:     path,
				Name:     name,
				Type:     fileTypeRequired,
				ErrText:  labelled.label + ": " + finding.message,
				RuleName: r.ConfigName(fileTypeRequired),
				IsError:  false,
				Line:     labelled.location.lineInValue(finding.offset, finding.field...),
			}
		}
	}

	return compliant, nil
}

// untrustedInputMessages returns a message for each expression with untrusted data in the code of a step.
func untrustedInputFindings(stepInstance *step.Step) []untrustedInput {
	code, codeKind, advice, field := stepCode(stepInstance)
	if code == "" {
		return nil
	}

	findings := []untrustedInput{}
	reported := map[string]struct{}{}

	for _, match := range regexpExpression.FindAllStringSubmatchIndex(code, -1) {
		expression := code[match[2]:match[3]]
		if _, isReported := reported[expression]; isReported || !isUntrustedExpression(expression) {
			continue
		}

		reported[expression] = struct{}{}

		findings = append(findings, untrustedInput{
			message: fmt.Sprintf(
				"'${{ %s }}' puts data that anyone can set straight into the %s, which allows injecting code; %s",
				expression,
				codeKind,
				advice,
			),
			offset: match[0],
			field:  field,
		})
	}

	return findings
}

// untrustedInput is an expression with untrusted data in the code of a step.
type untrustedInput struct {
	message string
	// offset is the offset of the expression in the code, which is in the field of the step.
	offset int
	field  []any
}

// stepCode returns the code of a step that GitHub puts '${{ }}' expressions into, what kind of code it is, and
// how to pass the data safely.
func stepCode(stepInstance *step.Step) (string, string, string, []any) {
	if stepInstance.Run != "" {
		return stepInstance.Run, "script", "pass it in 'env' and use the variable instead", []any{
			"run",
		}
	}

	if isGithubScript(stepInstance.Uses) && stepInstance.With != nil {
		return stepInstance.With["script"],
			"JavaScript code",
			"pass it in 'env' and read it from 'process.env'",
			[]any{"with", "script"}
	}

	return "", "", "", nil
}

func isGithubScript(uses string) bool {
	name, _, _ := strings.Cut(uses, "@")

	return strings.EqualFold(name, "actions/github-script")
}

// isUntrustedExpression returns true when the expression refers to an untrusted field, or to an object that
// contains one, e.g. 'toJSON(github.event)'.
func isUntrustedExpression(expression string) bool {
	expression = regexpExpressionKeyIndex.ReplaceAllString(expression, ".$1")
	expression = regexpExpressionString.ReplaceAllString(expression, "''")
	expression = regexpExpressionAnyIndex.ReplaceAllString(expression, ".*")

	for _, match := range regexpExpressionGithubRef.FindAllStringSubmatch(expression, -1) {
		if isUntrustedPath(strings.Split(match[1], ".")) {
			return true
		}
	}

	return false
}

// isUntrustedPath returns true when the path is an untrusted field or a part of one.
func isUntrustedPath(path []string) bool {
	for _, untrusted := range untrustedPaths {
		if len(path) > len(untrusted) {
			continue
		}

		matches := true

		for index, segment := range path {
			if untrusted[index] != "*" && segment != "*" &&
				!strings.EqualFold(untrusted[index], segment) {
				matches = false

				break
			}
		}

		if matches {
			return true
		}
	}

	return false
}

// labelledStep is a step with its name used in messages.
type labelledStep struct {
	label    string
	step     *step.Step
	location stepLocation
}

// labelledSteps returns all the steps of a workflow or an action, and the path and the name of the file.
func labelledSteps(file dotgithub.File) ([]*labelledStep, string, string, error) {
	switch fileInstance := file.(type) {
	case *workflow.Workflow:
		jobNames := make([]string, 0, len(fileInstance.Jobs))
		for jobName := range fileInstance.Jobs {
			jobNames = append(jobNames, jobName)
		}

		sort.Strings(jobNames)

		steps := []*labelledStep{}

		for _, jobName := range jobNames {
			job := fileInstance.Jobs[jobName]
			if job == nil {
				continue
			}

			for index, stepInstance := range job.Steps {
				if stepInstance != nil {
					steps = append(steps, &labelledStep{
						label: fmt.Sprintf("job '%s', %s", jobName, stepLabel(stepInstance, index)),
						step:  stepInstance,
						location: newStepLocation(
							fileInstance.Positions,
							"jobs", jobName, "steps", index,
						),
					})
				}
			}
		}

		return steps, fileInstance.Path, fileInstance.DisplayName, nil
	case *action.Action:
		steps := []*labelledStep{}

		if fileInstance.Runs != nil {
			for index, stepInstance := range fileInstance.Runs.Steps {
				if stepInstance != nil {
					steps = append(
						steps,
						&labelledStep{
							label: stepLabel(stepInstance, index),
							step:  stepInstance,
							location: newStepLocation(
								fileInstance.Positions,
								"runs",
								"steps",
								index,
							),
						},
					)
				}
			}
		}

		return steps, fileInstance.Path, fileInstance.DirName, nil
	default:
		return nil, "", "", errFileInvalidType
	}
}
