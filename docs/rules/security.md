# security

Group of rules checking permissions and secrets in workflows.

## Rules

```yaml
version: '3'
rules:
  security:
    workflow_permissions_required: workflow-or-job
    workflow_secrets_inherit_allowed_for: []
    warning_only:
      - workflow_permissions_required
      - workflow_secrets_inherit_allowed_for
```

|Rule|Description|Value|
|----|-----------|-----|
|workflow_permissions_required|Checks whether `permissions` are set explicitly, so the workflow does not rely on the default `GITHUB_TOKEN` permissions, which can grant write access. See [below](#workflow_permissions_required) for the possible values.|`bool` or `string`|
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
