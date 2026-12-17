# security

Group of rules checking permissions and secrets in workflows.

## Rules

```yaml
version: '3'
rules:
  security:
    workflow_permissions_required: workflow-or-job
    workflow_permissions_write_allowed: ['pull-requests', 'checks', 'statuses']
    workflow_secrets_inherit_allowed_for: []
    warning_only:
      - workflow_permissions_required
      - workflow_permissions_write_allowed
      - workflow_secrets_inherit_allowed_for
```

|Rule|Description|Value|
|----|-----------|-----|
|workflow_permissions_required|Checks whether `permissions` are set explicitly, so the workflow does not rely on the default `GITHUB_TOKEN` permissions, which can grant write access. See [below](#workflow_permissions_required) for the possible values.|`bool` or `string`|
|workflow_permissions_write_allowed|Checks whether `permissions` set to `write` only the allowed scopes, globally or per workflow and job. `permissions: write-all` is never allowed. See [below](#workflow_permissions_write_allowed).|`[]string` or `map[string][]string`|
|workflow_secrets_inherit_allowed_for|Checks whether jobs calling a reusable workflow use `secrets: inherit`, which passes all the caller's secrets to the called workflow. It is allowed only for the called workflows in the list. See [below](#workflow_secrets_inherit_allowed_for).|`[]string`|

### workflow_permissions_required

Job-level `permissions` override the workflow-level ones. `permissions: {}` counts as set: it removes all permissions from
`GITHUB_TOKEN`. Jobs calling a reusable workflow (`uses`) are checked too, as the caller job sets the token's permissions
for the called workflow.

|Value|Requires `permissions`|
|-----|-----------------------|
|`workflow-or-job` or `true`|At the top level of the workflow, or in every job when they are not set at the top level.|
|`workflow`|At the top level of the workflow.|
|`job`|In every job.|
|`false`|Nowhere: the rule is disabled.|

### workflow_permissions_write_allowed

Lists the scopes that can be set to `write`, for example `contents`, `packages`, `id-token` or `pull-requests`. Any other
scope set to `write` is reported. `read`, `none`, `read-all` and `permissions: {}` are always allowed.
`permissions: write-all` is always reported, as it also grants scopes that GitHub adds in the future: list only the
scopes the job needs instead. An unknown scope in the configuration is a configuration error, to catch typos.

The value is either a list of scopes allowed in all workflows:

```yaml
    workflow_permissions_write_allowed: ['pull-requests', 'checks']
```

or a map with exceptions for workflows and jobs:

```yaml
    workflow_permissions_write_allowed:
      '*': ['pull-requests', 'checks']         # all workflows
      'release.yml': ['contents']              # all jobs in release.yml
      'publish.yml:docker': ['packages']       # job 'docker' in publish.yml
      'publish:sign': ['id-token']             # the extension can be left out
```

|Key|Scopes allowed in|
|---|-----------------|
|`'*'`|All workflows. It must be quoted, as a bare `*` has a special meaning in YAML.|
|workflow file name, with or without the extension|All jobs of the workflow, and its top-level `permissions`.|
|`workflow:job`|The job only.|

The scopes allowed for a job are the sum of the ones for `'*'`, its workflow and the job itself. The top-level `permissions`
of a workflow apply to all its jobs, so they are checked against `'*'` and the workflow's entry only: when only one job needs
a scope, set it in that job's `permissions` and add a `workflow:job` entry.

### workflow_secrets_inherit_allowed_for

Each entry is compared with the job's `uses` field:

* an entry with `@` must match exactly, for example `my-org/workflows/.github/workflows/deploy.yml@v1`,
* an entry without `@` matches any ref, for example `my-org/workflows/.github/workflows/deploy.yml`,
* a local workflow is written as in `uses`, for example `./.github/workflows/deploy.yml`.

An empty list does not allow `secrets: inherit` at all. Instead of inheriting, pass only the secrets the called workflow needs:

```yaml
jobs:
  deploy:
    uses: ./.github/workflows/deploy.yml
    secrets:
      DEPLOY_TOKEN: ${{ secrets.DEPLOY_TOKEN }}
```
