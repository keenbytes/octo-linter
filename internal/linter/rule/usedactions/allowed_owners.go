package usedactions

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"octo-linter/internal/dotgithub"
	"octo-linter/internal/linter/glitch"
	"octo-linter/internal/linter/rule"
)

var (
	errValueNotOwnerList = errors.New(
		"value should be false or a list of 'owner', 'owner/repo', 'owner/repo/path' or 'docker://image'",
	)

	regexpAllowedOwner = regexp.MustCompile(
		`^[A-Za-z0-9_.-]+(/[A-Za-z0-9_.-]+(/[A-Za-z0-9_./-]+)?)?$`,
	)
	regexpAllowedImage = regexp.MustCompile(`^docker://[^\s:@]+$`)
)

// AllowedOwners checks whether the external actions and reusable workflows in 'uses' come from the allowed owners or
// repositories, and the Docker images are allowed ones. Anything else should be reviewed before it is added to the
// list, as it runs with the secrets and the token of the workflow.
type AllowedOwners struct {
	FileTypeRequired string
}

// ConfigName returns the name of the rule as defined in the configuration file.
func (r AllowedOwners) ConfigName(t int) string {
	switch t {
	case rule.DotGithubFileTypeWorkflow:
		return "used_actions_in_workflow_job_steps__allowed_owners"
	case rule.DotGithubFileTypeAction:
		return "used_actions_in_action_steps__allowed_owners"
	default:
		return "used_actions_in_*_steps__allowed_owners"
	}
}

// FileType returns an integer that specifies the file types (action and/or workflow) the rule targets.
func (r AllowedOwners) FileType() int {
	return rule.DotGithubFileTypeAction | rule.DotGithubFileTypeWorkflow
}

// Validate checks whether the given value is valid for this rule's configuration.
func (r AllowedOwners) Validate(conf any) error {
	_, err := allowedOwnersList(conf)

	return err
}

// Lint runs a rule with the specified configuration on a dotgithub.File (action or workflow),
// reports any errors via the given channel, and returns whether the file is compliant.
func (r AllowedOwners) Lint(
	conf any,
	file dotgithub.File,
	_ *dotgithub.DotGithub,
	chErrors chan<- glitch.Glitch,
) (bool, error) {
	allowed, err := allowedOwnersList(conf)
	if err != nil {
		return false, err
	}

	if allowed == nil {
		return true, nil
	}

	return lintUses(file, r.FileTypeRequired, r.ConfigName, allowed.check, chErrors)
}

// ownerList contains the allowed owners, repositories, actions and Docker images, in lower case.
type ownerList map[string]struct{}

// allowedOwnersList returns the list from the configuration value, or nil when the rule is disabled.
func allowedOwnersList(conf any) (ownerList, error) {
	switch value := conf.(type) {
	case bool:
		if value {
			return nil, errValueNotOwnerList
		}

		return nil, nil //nolint:nilnil // disabled
	case []any:
		list := ownerList{}

		for _, entry := range value {
			entryString, isString := entry.(string)
			if !isString {
				return nil, errValueNotOwnerList
			}

			if !regexpAllowedOwner.MatchString(entryString) &&
				!regexpAllowedImage.MatchString(entryString) {
				return nil, fmt.Errorf("%w: '%v'", errValueNotOwnerList, entry)
			}

			list[strings.ToLower(entryString)] = struct{}{}
		}

		return list, nil
	default:
		return nil, errValueNotOwnerList
	}
}

func (l ownerList) has(entry string) bool {
	_, found := l[strings.ToLower(entry)]

	return found
}

// check returns why the reference in 'uses' is not allowed, or an empty string when it is or when it is a local
// action. An action is allowed when its owner, its repository or the action itself is in the list.
func (l ownerList) check(uses string) string {
	if strings.HasPrefix(uses, "./") || strings.HasPrefix(uses, "../") {
		return ""
	}

	if image, isImage := strings.CutPrefix(uses, dockerPrefix); isImage {
		image = imageName(image)
		if l.has(dockerPrefix + image) {
			return ""
		}

		return fmt.Sprintf(
			"and the image '%s' is not allowed; review it, and add '%s%s' to 'allowed_owners' if it can be trusted",
			image,
			dockerPrefix,
			image,
		)
	}

	name, _, _ := strings.Cut(uses, "@")
	parts := strings.Split(name, "/")

	if l.has(parts[0]) || l.has(name) || (len(parts) > 2 && l.has(parts[0]+"/"+parts[1])) {
		return ""
	}

	return fmt.Sprintf(
		"and its owner '%s' is not allowed; review the action, and add '%s' or '%s' to 'allowed_owners' if it "+
			"can be trusted",
		parts[0],
		parts[0],
		strings.Join(parts[:min(len(parts), 2)], "/"),
	)
}

// imageName returns the name of a Docker image without its tag and digest.
func imageName(image string) string {
	name, _, _ := strings.Cut(image, "@")

	if lastColon := strings.LastIndex(name, ":"); lastColon > strings.LastIndex(name, "/") {
		name = name[:lastColon]
	}

	return name
}
