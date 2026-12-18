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
  
  used_actions_in_workflow_job_steps:
    source: local-or-external
    must_exist: ['local', 'external']
    must_have_valid_inputs: true
    must_be_pinned:
      '*': sha
      'actions/*': tag
      'github/*': tag
    allowed_owners: ['actions', 'github', 'my-org']
```

|Rule|Description|Value|
|----|-----------|-----|
|source|Referenced action (in `uses`) in steps must have valid path. This rule can be configured to allow local actions, external actions, or both.|One of [Allowed Scopes](#allowed-sources)|
|must_exist|Verifies that the action referenced in a step actually exists. It can be configured to allow only local actions (within the same repository), external actions, or both.|`[]string` that contains `local` and/or `external`|
|must_have_valid_inputs|Verifies that all required inputs are provided when referencing an action in a step, and that no undefined inputs are used.|`bool`|
|must_be_pinned|Checks whether external actions, reusable workflows (in workflows) and Docker images in `uses` are pinned to a full commit SHA or a digest, or at least to a version tag, as required per owner or repository. See [below](#must_be_pinned).|`sha`, `tag`, `any`, `false`, or `map[string]string`|
|allowed_owners|Checks whether external actions, reusable workflows (in workflows) and Docker images in `uses` come from the allowed owners, repositories or images. See [below](#allowed_owners).|`false` or `[]string`|

### Allowed Sources

Below is the list of possible values for the allowed action source:

* `local-or-external`
* `local`
* `external`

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

The linter does not check whether a commit SHA belongs to the repository of the action: a commit from a fork of the
repository works too.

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

