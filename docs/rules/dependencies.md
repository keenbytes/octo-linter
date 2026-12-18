# dependencies

Group of rules checking various dependencies between action steps, workflow jobs etc.

## Rules

```yaml
version: '3'
rules:
  dependencies:
    workflow_needs_field_must_contain_already_existing_jobs: true
    action_referenced_input_must_exists: true
    action_referenced_step_output_must_exist: true
    workflow_referenced_input_must_exists: true
    workflow_referenced_variable_must_exists_in_attached_file: true
```

|Rule|Description|Value|
|----|-----------|-----|
|workflow_needs_field_must_contain_already_existing_jobs|Checks if `needs` field references existing jobs.|`bool`|
|action_referenced_input_must_exists|Scans the action code for all input references and verifies that each has been previously defined. During action execution, if a reference to an undefined input is found, it is replaced with an empty string.|`bool`|
|action_referenced_step_output_must_exist|Checks whether references to step outputs correspond to outputs defined in preceding steps. During execution, referencing a non-existent step output results in an empty string. |`bool`|
|workflow_referenced_input_must_exists|Scans the code for all input references and verifies that each has been previously defined. During execution, if a reference to an undefined input is found, it is replaced with an empty string.|`bool`|
|workflow_referenced_variable_must_exists_in_attached_file|Checks if called variables and secrets exist. This rule requires a list of variables and secrets to be checked against, see below.|`bool`|

### Checking that variables and secrets exist

GitHub does not report a reference to a variable or a secret that does not exist: `${{ secrets.DEPLOY_TOKN }}`
with a typo becomes an empty string, and the workflow fails later, e.g. when logging in, or runs with the empty
value. The `workflow_referenced_variable_must_exists_in_attached_file` rule finds such references, comparing
`${{ vars.NAME }}` and `${{ secrets.NAME }}` with lists of names given with `-z` (`--vars-file`) and
`-s` (`--secrets-file`). Without a list, the rule checks nothing.

A list is a file with names separated by new lines or spaces. The values of secrets cannot be read, but their
names can, so the lists can be made with the [GitHub CLI](https://cli.github.com/):

```sh
# repository
gh secret list --json name -q '.[].name' > secrets.txt
gh variable list --json name -q '.[].name' > vars.txt

# organization, when the repository uses its secrets and variables
gh secret list --org my-org --json name -q '.[].name' >> secrets.txt
gh variable list --org my-org --json name -q '.[].name' >> vars.txt

# environments, for jobs with 'environment'
gh secret list --env production --json name -q '.[].name' >> secrets.txt
gh variable list --env production --json name -q '.[].name' >> vars.txt
```

Listing them needs access to the repository as a collaborator, or a token with the `repo` scope, so in
a workflow use a token from a secret rather than the default `GITHUB_TOKEN`.

Names are compared ignoring case, as GitHub does. `GITHUB_TOKEN`, which GitHub gives to every workflow run,
is always allowed, so it does not have to be in the list.
