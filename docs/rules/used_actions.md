# used_actions_*

Groups of rules checking paths of actions used in steps.

## Rules

```yaml
version: '3'
rules:
  used_actions_in_action_steps:
    source: local-or-external
    must_exist: ['local', 'external']
    must_have_valid_inputs: true
    must_be_pinned:
      '*': sha
      'actions/*': tag
      'github/*': tag
    allowed_owners: false
    pinned_commit_must_be_in_repo: false
  
  used_actions_in_workflow_job_steps:
    source: local-or-external
    must_exist: ['local', 'external']
    must_have_valid_inputs: true
    must_be_pinned:
      '*': sha
      'actions/*': tag
      'github/*': tag
    allowed_owners: ['actions', 'github', 'my-org']
    pinned_commit_must_be_in_repo: true
```

|Rule|Description|Value|
|----|-----------|-----|
|source|Referenced action (in `uses`) in steps must have valid path. This rule can be configured to allow local actions, external actions, or both.|One of [Allowed Scopes](#allowed-sources)|
|must_exist|Verifies that the action referenced in a step actually exists. It can be configured to allow only local actions (within the same repository), external actions, or both.|`[]string` that contains `local` and/or `external`|
|must_have_valid_inputs|Verifies that all required inputs are provided when referencing an action in a step, and that no undefined inputs are used.|`bool`|
|must_be_pinned|Checks whether external actions, reusable workflows (in workflows) and Docker images in `uses` are pinned to a full commit SHA or a digest, or at least to a version tag, as required per owner or repository. See [below](#must_be_pinned).|`sha`, `tag`, `any`, `false`, or `map[string]string`|
|allowed_owners|Checks whether external actions, reusable workflows (in workflows) and Docker images in `uses` come from the allowed owners, repositories or images. See [below](#allowed_owners).|`false` or `[]string`|
|pinned_commit_must_be_in_repo|Checks whether the commits that external actions and reusable workflows (in workflows) are pinned to are on a branch or a tag of the repository of the action, and do not come from a fork of it. Needs access to github.com. See [below](#pinned_commit_must_be_in_repo).|`bool`|

### Allowed Sources

Below is the list of possible values for the allowed action source:

* `local-or-external`
* `local-only`
* `external-only`

A local action is any path in the repository starting with `./`, e.g. `./.github/actions/setup`, or `./` for the
action in the root of the repository. Only the actions in `.github/actions` can be checked by other rules, e.g.
`must_exist`, as octo-linter reads only the `.github` directory.

An external action is an action from another repository, e.g. `actions/checkout@v4` or `owner/repo/path@v1`, or
a Docker image, e.g. `docker://alpine:3.20`. Other rules check Docker images too: `must_be_pinned` (a digest) and
`allowed_owners` (a list of images). `must_exist` and `must_have_valid_inputs` skip them, as images have no
`action.yml`.

### must_be_pinned

A tag or a branch of an action can be moved to other code by whoever controls the repository of the action, e.g.
an attacker who stole a token of its maintainer. This is how the attack on `tj-actions/changed-files` in 2025 worked:
the tags were moved to a commit that printed the secrets of every workflow using the action. A full commit SHA cannot
be changed. Tools such as Dependabot and Renovate update pinned actions and keep the version in a comment:

```yaml
- uses: golangci/golangci-lint-action@0123456789abcdef0123456789abcdef01234567 # v8.0.0
```

A pinned action is not updated by itself, also when a new version fixes a vulnerability. Turn on updates of actions,
e.g. with Dependabot in `.github/dependabot.yml`:

```yaml
version: 2
updates:
  - package-ecosystem: "github-actions"
    directory: "/"
    schedule:
      interval: "weekly"
```

Dependabot also updates the version in the comment after the SHA.

The value is the level of pinning required for all the actions, or a map of patterns to levels:

|Level|Allowed references|
|-----|------------------|
|`sha`|A full, 40 characters long commit SHA. For a Docker image (`docker://`), a digest (`@sha256:...`).|
|`tag`|A full commit SHA or a version tag, e.g. `v4` or `v1.2.3`, but not a branch such as `main`. For a Docker image, a digest or a tag other than `latest`.|
|`any`|Any reference.|

|Pattern|Applies to|
|-------|----------|
|`'*'`|All actions. It must be quoted, as a bare `*` has a special meaning in YAML.|
|`'owner/*'`|All actions of an owner, e.g. `'actions/*'`.|
|`owner/repo`|One action, including actions in its subdirectories, e.g. `github/codeql-action` for `github/codeql-action/init`.|
|`owner/repo/path`|One action in a subdirectory of a repository.|
|`docker://image`|One Docker image, e.g. `docker://alpine`.|

The most specific pattern is used: the action, then its repository, then its owner, then `'*'`. An action that no
pattern matches can use any reference. Local actions (`./...`) are not checked. Setting the value to `false` disables
the rule.

The default configuration requires a full commit SHA for all actions except those of GitHub (`actions/*` and
`github/*`), which can use a version tag:

```yaml
must_be_pinned:
  '*': sha
  'actions/*': tag
  'github/*': tag
  'my-org/*': any      # e.g. your own actions
```

A reference that is neither a commit SHA nor a version tag, e.g. `main`, `master` or `stable`, is reported as
a branch with any level other than `any`. In workflows, the rule also checks jobs calling reusable workflows
(`jobs.<id>.uses`).

A commit from a fork of the repository of the action works too: see
[pinned_commit_must_be_in_repo](#pinned_commit_must_be_in_repo).

### allowed_owners

An action runs with the secrets and the token of the workflow, so a new action should be reviewed before it is used.
The rule reports external actions, reusable workflows and Docker images that are not in the list, so that a new one
is noticed in review:

```yaml
allowed_owners:
  - actions                       # all the actions of an owner
  - github
  - my-org
  - aws-actions/configure-aws-credentials   # one repository
  - some-org/actions/setup        # one action in a subdirectory of a repository
  - docker://alpine               # one Docker image, with any tag or digest
```

An action is allowed when its owner, its repository or the action itself is in the list. Names are not case
sensitive. Local actions (`./...`) are not checked. An empty list allows local actions only. In workflows, the rule
also checks jobs calling reusable workflows (`jobs.<id>.uses`).

The rule is disabled (`false`) in the default configuration, as the list depends on the organization.

### pinned_commit_must_be_in_repo

GitHub stores the commits of a repository and of all its forks together, so a commit that exists only in a fork,
which anyone can make, can be used as if it was a commit of the repository:

```yaml
- uses: actions/checkout@<commit from a fork of actions/checkout>  # v4.2.2
```

Such a reference looks like a pinned official action, but runs the code from the fork. It can be slipped in with
a pull request that "updates" the SHA of an action. The rule reports commits that are not on a branch or a tag of
the repository of the action:

1. A commit of a branch or a tag is found in the list of refs of the repository, which is downloaded once per
   repository like with `git ls-remote`, without the API of GitHub. Actions are usually pinned to the commit of
   a release, so this is enough for most of them.
2. Any other commit is compared with the default branch, the branches of releases, e.g. `releases/v1` or `v1`, and
   the 5 latest version tags, at most 10 of them, using the API of GitHub. The commit is in the repository when it is
   in the history of one of them.

The API allows 60 requests an hour without a token, so set `GITHUB_TOKEN` when many actions are pinned to commits
that are not of a branch or a tag, e.g. in a GitHub Actions workflow:

```yaml
- run: octo-linter lint -p .github
  env:
    GITHUB_TOKEN: ${{ github.token }}
```

The rule needs access to github.com. A commit that cannot be checked, e.g. without network or after reaching the
rate limit, is logged as a warning and not reported, so the linter still works offline. Commits on other branches
of the repository, which are neither its default branch nor branches of releases, are reported too.

The rule is disabled (`false`) in the default configuration, as it needs network.

