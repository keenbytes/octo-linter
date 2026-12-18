package refvars

import (
	"fmt"
	"strings"

	"octo-linter/internal/dotgithub"
	"octo-linter/internal/linter/glitch"
	"octo-linter/internal/linter/rule"
)

// NotInDoubleQuotes scans for all variable references enclosed in double quotes. It is safer to use single quotes, as
// double quotes expand certain characters and may allow the execution of sub-commands.
type NotInDoubleQuotes struct {
	FileTypeRequired string
}

// ConfigName returns the name of the rule as defined in the configuration file.
func (r NotInDoubleQuotes) ConfigName(t int) string {
	switch t {
	case rule.DotGithubFileTypeWorkflow:
		return "referenced_variables_in_workflows__not_in_double_quotes"
	case rule.DotGithubFileTypeAction:
		return "referenced_variables_in_actions__not_in_double_quotes"
	default:
		return "referenced_variables_in_*__not_in_double_quotes"
	}
}

// FileType returns an integer that specifies the file types (action and/or workflow) the rule targets.
func (r NotInDoubleQuotes) FileType() int {
	return rule.DotGithubFileTypeAction | rule.DotGithubFileTypeWorkflow
}

// Validate checks whether the given value is valid for this rule's configuration.
func (r NotInDoubleQuotes) Validate(conf any) error {
	_, ok := conf.(bool)
	if !ok {
		return errValueNotBool
	}

	return nil
}

// Lint runs a rule with the specified configuration on a dotgithub.File (action or workflow),
// reports any errors via the given channel, and returns whether the file is compliant.
func (r NotInDoubleQuotes) Lint(
	conf any,
	file dotgithub.File,
	_ *dotgithub.DotGithub,
	chErrors chan<- glitch.Glitch,
) (bool, error) {
	confValue, confIsBool := conf.(bool)
	if !confIsBool {
		return false, errValueNotBool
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

	if !confValue {
		return true, nil
	}

	compliant := true

	scripts, path, name, err := runScripts(file)
	if err != nil {
		return false, err
	}

	for _, script := range scripts {
		for _, index := range regexpReferenceInDoubleQuote.FindAllStringSubmatchIndex(script.run, -1) {
			reference := script.run[index[2]:index[3]]

			// Values of a matrix are set by the author of the workflow, so they are not reported.
			if strings.HasPrefix(reference, "matrix.") {
				continue
			}

			chErrors <- glitch.Glitch{
				Path: path,
				Name: name,
				Type: file.GetType(),
				ErrText: fmt.Sprintf(
					"%s: calls a variable '%s' that is in double quotes",
					script.label,
					reference,
				),
				RuleName: r.ConfigName(file.GetType()),
				IsError:  false,
				Line:     script.line(index[0]),
			}

			compliant = false
		}
	}

	return compliant, nil
}
