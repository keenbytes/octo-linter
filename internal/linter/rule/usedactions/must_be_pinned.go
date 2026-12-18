package usedactions

import (
	"errors"
	"fmt"
	"regexp"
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

const (
	// PinSHA requires a full commit SHA, or a digest for a Docker image.
	PinSHA = "sha"
	// PinTag requires a version tag or a full commit SHA, and does not allow branches.
	PinTag = "tag"
	// PinAny allows any reference.
	PinAny = "any"

	dockerPrefix = "docker://"
)

var (
	errValueNotPinLevel = fmt.Errorf(
		"value should be '%s', '%s', '%s', false, or a map of action patterns to one of them",
		PinSHA, PinTag, PinAny,
	)
	errInvalidPinPattern = errors.New(
		"pattern should be '*', 'owner/*', 'owner/repo', 'owner/repo/path' or 'docker://image'",
	)

	regexpCommitSHA  = regexp.MustCompile(`^[0-9a-f]{40}$`)
	regexpVersionTag = regexp.MustCompile(`^v?[0-9]+(\.[0-9]+)*([-+.][0-9A-Za-z.\-+]*)?$`)
	regexpPinPattern = regexp.MustCompile(
		`^([A-Za-z0-9_.-]+/(\*|[A-Za-z0-9_.-]+(/[A-Za-z0-9_./-]+)?)|\*)$`,
	)
	regexpDockerImage = regexp.MustCompile(`^docker://[^\s]+$`)
)

// MustBePinned checks whether the actions and reusable workflows in 'uses' are pinned to a full commit SHA. A tag or
// a branch can be moved to other code by whoever controls the repository of the action, which is how supply chain
// attacks such as the one on tj-actions/changed-files worked. The required level of pinning can differ per owner or
// repository of the action.
type MustBePinned struct {
	FileTypeRequired string
}

// ConfigName returns the name of the rule as defined in the configuration file.
func (r MustBePinned) ConfigName(t int) string {
	switch t {
	case rule.DotGithubFileTypeWorkflow:
		return "used_actions_in_workflow_job_steps__must_be_pinned"
	case rule.DotGithubFileTypeAction:
		return "used_actions_in_action_steps__must_be_pinned"
	default:
		return "used_actions_in_*_steps__must_be_pinned"
	}
}

// FileType returns an integer that specifies the file types (action and/or workflow) the rule targets.
func (r MustBePinned) FileType() int {
	return rule.DotGithubFileTypeAction | rule.DotGithubFileTypeWorkflow
}

// Validate checks whether the given value is valid for this rule's configuration.
func (r MustBePinned) Validate(conf any) error {
	_, err := pinPolicy(conf)

	return err
}

// Lint runs a rule with the specified configuration on a dotgithub.File (action or workflow),
// reports any errors via the given channel, and returns whether the file is compliant.
func (r MustBePinned) Lint(
	conf any,
	file dotgithub.File,
	_ *dotgithub.DotGithub,
	chErrors chan<- glitch.Glitch,
) (bool, error) {
	policy, err := pinPolicy(conf)
	if err != nil {
		return false, err
	}

	if policy == nil {
		return true, nil
	}

	return lintUses(file, r.FileTypeRequired, r.ConfigName, policy.check, chErrors)
}

// pinRules maps patterns of actions to the required level of pinning.
type pinRules map[string]string

// pinPolicy returns the rules from the configuration value, or nil when the rule is disabled. A string is the level
// for all the actions.
func pinPolicy(conf any) (pinRules, error) {
	switch value := conf.(type) {
	case bool:
		if value {
			return nil, errValueNotPinLevel
		}

		return nil, nil //nolint:nilnil // disabled
	case string:
		if !isPinLevel(value) {
			return nil, errValueNotPinLevel
		}

		return pinRules{"*": value}, nil
	case map[any]any:
		rules := pinRules{}

		for key, level := range value {
			pattern, isString := key.(string)
			if !isString {
				return nil, errInvalidPinPattern
			}

			if !regexpPinPattern.MatchString(pattern) && !regexpDockerImage.MatchString(pattern) {
				return nil, fmt.Errorf("%w: '%s'", errInvalidPinPattern, pattern)
			}

			levelString, isString := level.(string)
			if !isString || !isPinLevel(levelString) {
				return nil, fmt.Errorf("%w: '%s' for '%s'", errValueNotPinLevel, level, pattern)
			}

			rules[pattern] = levelString
		}

		return rules, nil
	default:
		return nil, errValueNotPinLevel
	}
}

func isPinLevel(value string) bool {
	return value == PinSHA || value == PinTag || value == PinAny
}

// level returns the level of pinning required for the action: the one of the most specific pattern, i.e. the exact
// action ('owner/repo' or 'owner/repo/path'), then its repository, then its owner ('owner/*'), then '*'. An action
// without a matching pattern can use any reference.
func (p pinRules) level(name string) string {
	if strings.HasPrefix(name, dockerPrefix) {
		if level, found := p[name]; found {
			return level
		}

		return p.levelOrAny("*")
	}

	parts := strings.Split(name, "/")
	candidates := []string{name}

	if len(parts) > 2 {
		candidates = append(candidates, parts[0]+"/"+parts[1])
	}

	candidates = append(candidates, parts[0]+"/*", "*")

	for _, candidate := range candidates {
		for pattern, level := range p {
			if strings.EqualFold(pattern, candidate) {
				return level
			}
		}
	}

	return PinAny
}

func (p pinRules) levelOrAny(pattern string) string {
	if level, found := p[pattern]; found {
		return level
	}

	return PinAny
}

// check returns why the reference in 'uses' does not meet the required level, or an empty string when it does or
// when it is a local action.
func (p pinRules) check(uses string) string {
	if strings.HasPrefix(uses, "./") || strings.HasPrefix(uses, "../") {
		return ""
	}

	if strings.HasPrefix(uses, dockerPrefix) {
		return p.checkDocker(uses)
	}

	name, ref, hasRef := strings.Cut(uses, "@")
	if !hasRef {
		// A missing reference is reported by the 'source' rule.
		return ""
	}

	required := p.level(name)

	switch {
	case required == PinAny || regexpCommitSHA.MatchString(ref):
		return ""
	case !regexpVersionTag.MatchString(ref):
		return fmt.Sprintf(
			"and '%s' looks like a branch, which can change at any time; pin it to a full commit SHA, "+
				"e.g. '%s@<sha> # v1.2.3'",
			ref,
			name,
		)
	case required == PinSHA:
		return fmt.Sprintf(
			"which is not pinned to a full commit SHA, and a tag can be moved to other code; pin it to "+
				"the commit SHA of the tag, e.g. '%s@<sha> # %s'",
			name,
			ref,
		)
	default:
		return ""
	}
}

// checkDocker checks a Docker image in 'uses': 'sha' requires a digest, and 'tag' requires a tag other than 'latest'.
func (p pinRules) checkDocker(uses string) string {
	image := strings.TrimPrefix(uses, dockerPrefix)
	name, _, hasDigest := strings.Cut(image, "@sha256:")

	tag := ""
	if lastSlash := strings.LastIndex(name, "/"); strings.LastIndex(name, ":") > lastSlash {
		tag = name[strings.LastIndex(name, ":")+1:]
		name = name[:strings.LastIndex(name, ":")]
	}

	required := p.level(dockerPrefix + name)

	switch {
	case required == PinAny || hasDigest:
		return ""
	case tag == "" || tag == "latest":
		return "which uses the 'latest' tag of the image, which changes with every release; pin it to a digest, " +
			"e.g. '" + dockerPrefix + name + "@sha256:<digest>'"
	case required == PinSHA:
		return "which is not pinned to a digest, and a tag can be moved to another image; pin it to a digest, " +
			"e.g. '" + dockerPrefix + name + "@sha256:<digest>'"
	default:
		return ""
	}
}

// lintUses runs check on each reference in 'uses' of the file, if it is of the required type, and reports the
// references for which check returns a message.
func lintUses(
	file dotgithub.File,
	fileTypeRequiredName string,
	configName func(int) string,
	check func(string) string,
	chErrors chan<- glitch.Glitch,
) (bool, error) {
	fileTypeRequired := rule.DotGithubFileTypeWorkflow
	if fileTypeRequiredName == "action" {
		fileTypeRequired = rule.DotGithubFileTypeAction
	}

	if file.GetType() != fileTypeRequired {
		return true, nil
	}

	references, path, name, err := usesReferences(file)
	if err != nil {
		return false, err
	}

	compliant := true

	for _, reference := range references {
		message := check(reference.uses)
		if message == "" {
			continue
		}

		compliant = false

		chErrors <- glitch.Glitch{
			Path:     path,
			Name:     name,
			Type:     fileTypeRequired,
			ErrText:  reference.label + " uses '" + reference.uses + "', " + message,
			RuleName: configName(fileTypeRequired),
			IsError:  false,
			Line:     reference.line,
		}
	}

	return compliant, nil
}

// usesReference is a reference in 'uses' with a description of where it is.
type usesReference struct {
	label string
	uses  string
	// line is the line of 'uses' in the file.
	line int
}

// usesReferences returns the references in 'uses' of the steps and, for a workflow, of the jobs calling reusable
// workflows, in a stable order, and the path and the name of the file.
func usesReferences(file dotgithub.File) ([]usesReference, string, string, error) {
	switch fileInstance := file.(type) {
	case *workflow.Workflow:
		jobNames := make([]string, 0, len(fileInstance.Jobs))
		for jobName := range fileInstance.Jobs {
			jobNames = append(jobNames, jobName)
		}

		sort.Strings(jobNames)

		references := []usesReference{}

		for _, jobName := range jobNames {
			job := fileInstance.Jobs[jobName]
			if job == nil {
				continue
			}

			if job.Uses != "" {
				references = append(
					references,
					usesReference{
						label: fmt.Sprintf("job '%s'", jobName),
						uses:  job.Uses,
						line:  fileInstance.Line("jobs", jobName, "uses"),
					},
				)
			}

			references = append(
				references,
				stepReferences(
					fmt.Sprintf("job '%s', ", jobName),
					job.Steps,
					fileInstance.Positions,
					"jobs", jobName, "steps",
				)...)
		}

		return references, fileInstance.Path, fileInstance.DisplayName, nil
	case *action.Action:
		if fileInstance.Runs == nil {
			return nil, fileInstance.Path, fileInstance.DirName, nil
		}

		return stepReferences(
			"",
			fileInstance.Runs.Steps,
			fileInstance.Positions,
			"runs", "steps",
		), fileInstance.Path, fileInstance.DirName, nil
	default:
		return nil, "", "", errFileInvalidType
	}
}

func stepReferences(
	prefix string,
	steps []*step.Step,
	positions *yamlpos.Index,
	stepsPath ...any,
) []usesReference {
	references := []usesReference{}

	for index, stepInstance := range steps {
		if stepInstance == nil || stepInstance.Uses == "" {
			continue
		}

		label := fmt.Sprintf("step #%d", index+1)

		switch {
		case stepInstance.ID != "":
			label = fmt.Sprintf("step '%s'", stepInstance.ID)
		case stepInstance.Name != "":
			label = fmt.Sprintf("step '%s'", stepInstance.Name)
		}

		references = append(
			references,
			usesReference{
				label: prefix + label,
				uses:  stepInstance.Uses,
				line:  positions.Line(append(slices.Clone(stepsPath), index, "uses")...),
			},
		)
	}

	return references
}
