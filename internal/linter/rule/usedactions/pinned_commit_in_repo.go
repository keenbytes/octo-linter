package usedactions

import (
	"log/slog"
	"strings"

	"octo-linter/internal/dotgithub"
	"octo-linter/internal/linter/glitch"
	"octo-linter/internal/linter/rule"
)

// PinnedCommitInRepo checks whether the commits that external actions and reusable workflows are pinned to are on
// a branch or a tag of the repository of the action. GitHub also serves the commits of the forks of a repository
// from the repository itself, so a commit from a fork made by anyone works as if it was a commit of the action.
// The rule needs access to github.com, and uses the token in GITHUB_TOKEN for the API if it is set. A commit that
// cannot be checked, e.g. without network, is logged as a warning and not reported.
type PinnedCommitInRepo struct {
	FileTypeRequired string

	verifier commitVerifier
}

// ConfigName returns the name of the rule as defined in the configuration file.
func (r PinnedCommitInRepo) ConfigName(t int) string {
	switch t {
	case rule.DotGithubFileTypeWorkflow:
		return "used_actions_in_workflow_job_steps__pinned_commit_must_be_in_repo"
	case rule.DotGithubFileTypeAction:
		return "used_actions_in_action_steps__pinned_commit_must_be_in_repo"
	default:
		return "used_actions_in_*_steps__pinned_commit_must_be_in_repo"
	}
}

// FileType returns an integer that specifies the file types (action and/or workflow) the rule targets.
func (r PinnedCommitInRepo) FileType() int {
	return rule.DotGithubFileTypeAction | rule.DotGithubFileTypeWorkflow
}

// Validate checks whether the given value is valid for this rule's configuration.
func (r PinnedCommitInRepo) Validate(conf any) error {
	_, ok := conf.(bool)
	if !ok {
		return errValueNotBool
	}

	return nil
}

// Lint runs a rule with the specified configuration on a dotgithub.File (action or workflow),
// reports any errors via the given channel, and returns whether the file is compliant.
func (r PinnedCommitInRepo) Lint(
	conf any,
	file dotgithub.File,
	_ *dotgithub.DotGithub,
	chErrors chan<- glitch.Glitch,
) (bool, error) {
	enabled, ok := conf.(bool)
	if !ok {
		return false, errValueNotBool
	}

	if !enabled {
		return true, nil
	}

	verifier := r.verifier
	if verifier == nil {
		verifier = getDefaultCommitVerifier()
	}

	check := func(uses string) string {
		owner, repo, sha := pinnedCommit(uses)
		if sha == "" {
			return ""
		}

		inRepo, err := verifier.commitInRepo(owner, repo, sha)
		if err != nil {
			slog.Warn(
				"cannot check whether the commit of an action is in its repository",
				slog.String("uses", uses),
				slog.String("err", err.Error()),
			)

			return ""
		}

		if inRepo {
			return ""
		}

		return "and the commit is not on any branch or tag of '" + owner + "/" + repo + "'; it may come from " +
			"a fork of the repository, which can be made by anyone, so check where it comes from and pin the " +
			"action to the commit of a release"
	}

	return lintUses(file, r.FileTypeRequired, r.ConfigName, check, chErrors)
}

// pinnedCommit returns the owner, the repository and the commit of an external action or reusable workflow pinned
// to a full commit SHA, or empty strings for anything else.
func pinnedCommit(uses string) (string, string, string) {
	if strings.HasPrefix(uses, "./") || strings.HasPrefix(uses, "../") ||
		strings.HasPrefix(uses, dockerPrefix) {
		return "", "", ""
	}

	name, ref, hasRef := strings.Cut(uses, "@")
	if !hasRef || !regexpCommitSHA.MatchString(ref) {
		return "", "", ""
	}

	parts := strings.Split(name, "/")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return "", "", ""
	}

	return parts[0], parts[1], ref
}
