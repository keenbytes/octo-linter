# octo-linter

![octo-linter](octo-linter.png "octo-linter")

[![Test build](https://github.com/keenbytes/octo-linter/actions/workflows/test.yml/badge.svg)](https://github.com/keenbytes/octo-linter/actions/workflows/test.yml)
[![Release](https://img.shields.io/github/v/release/keenbytes/octo-linter)](https://github.com/keenbytes/octo-linter/releases)
[![License](https://img.shields.io/github/license/keenbytes/octo-linter)](LICENSE)

A linter for the rules and the consistency of GitHub Actions workflows and actions, made for keeping many of them,
across many repositories, the way your organization wants them. It checks:

- **conventions of your organization**: names of files, jobs, inputs and variables, required fields such as
  descriptions, and allowed owners of actions,
- **references between files**, which GitHub does not check: inputs and step outputs that do not exist, `needs`
  with missing jobs, external actions that do not exist or are called with unknown inputs, and variables and
  secrets missing in the repository,
- **security issues**: code injection with `${{ }}`, pull request code run with secrets on `pull_request_target`
  and `workflow_run`, missing or too broad `permissions`, secrets leaking to logs, and actions not pinned to
  a commit, or pinned to a commit from a fork.

Every rule can be turned off or made a warning, and findings are shown on the lines of the files in pull requests.

octo-linter complements [actionlint](https://github.com/rhysd/actionlint), which checks the syntax, the expressions
and the scripts of workflows, and does not need a config. Run both: actionlint finds what GitHub would reject, and
octo-linter what your rules do not allow and what GitHub silently accepts. The rules of conventions that differ
between projects, such as the names of jobs, are disabled in the config from `octo-linter init`, and can be enabled
there.

## Why

GitHub Actions fails quietly in many cases: a reference to an input, a step output or a secret that does not
exist becomes an empty string, so a typo shows up only when a job fails, or never. octo-linter was written
during the refactoring of GitHub Actions code spread across many repositories in two companies, to automate
the checks that would otherwise fall to reviewers.

## Quick start

Add this step to a workflow, after `actions/checkout`:

```yaml
- uses: keenbytes/octo-linter@v3.13.0
```

It lints `.github` with `.github/dotgithub.yml` as the config, or with the built-in one, and shows the findings
as annotations on the lines in the pull request. See [GitHub Actions Workflow](docs/github-actions-workflow.md)
for the inputs and a full workflow.

## Example

For this workflow:

```yaml
name: PR checks

on:
  pull_request_target:

jobs:
  test:
    runs-on: ubuntu-latest
    needs: [build]
    steps:
      - uses: actions/checkout@v4
        with:
          ref: ${{ github.event.pull_request.head.sha }}
      - run: npm ci && npm test
      - run: echo "Testing ${{ github.event.pull_request.title }}"
      - uses: some-org/setup-tool@v1
```

octo-linter reports, among others:

```
level=ERROR msg="job 'test' has non-existing job 'build' in 'needs' field" path=.github/workflows/pr.yml line=9 rule=dependencies__workflow_needs_field_must_contain_already_existing_jobs
level=ERROR msg="job 'test' runs on 'pull_request_target' with the secrets and write permissions of the repository, and step #1 checks out the code of the pull request, and step #2 runs it; anyone can open a pull request with code that steals them, so run the code in a workflow triggered by 'pull_request' instead" path=.github/workflows/pr.yml line=11 rule=security__workflow_privileged_trigger_no_pr_code_run
level=ERROR msg="job 'test', step #3: '${{ github.event.pull_request.title }}' puts data that anyone can set straight into the script, which allows injecting code; pass it in 'env' and use the variable instead" path=.github/workflows/pr.yml line=15 rule=security__workflow_run_no_untrusted_input_interpolation
level=ERROR msg="job 'test', step 4 calls non-existing external action 'some-org/setup-tool@v1'" path=.github/workflows/pr.yml line=16 rule=used_actions_in_workflow_job_steps__must_exist
level=WARN msg="job 'test' should have 'permissions' defined, or the workflow should have them at the top level" path=.github/workflows/pr.yml line=7 rule=security__workflow_permissions_required
```

With `-a` the same findings are also printed as GitHub Actions annotations, which GitHub shows on the lines of
the files, and with `-o` as a Markdown summary:

```
::error file=.github/workflows/pr.yml,line=9,title=octo-linter%3A dependencies__workflow_needs_field_must_contain_already_existing_jobs::job 'test' has non-existing job 'build' in 'needs' field
```

## Rules

|Group|What it checks|
|-----|--------------|
|[Filenames](docs/rules/filenames.md)|Format and extensions of the names of workflow files and action directories.|
|[Naming Conventions](docs/rules/naming_conventions.md)|Format of the names of jobs, inputs, outputs, `env` and referenced variables, e.g. `dash-case` or `ALL_CAPS`.|
|[Required Fields](docs/rules/required_fields.md)|Fields that must be set, e.g. `name` and `description` of actions, inputs and outputs.|
|[Referenced Variables](docs/rules/referenced_variables.md)|How `${{ }}` is used in scripts, e.g. not in double quotes.|
|[Used Actions](docs/rules/used_actions.md)|Local and external actions: they exist, get valid inputs, are pinned to a commit SHA, come from allowed owners, and are not pinned to a commit from a fork.|
|[Dependencies](docs/rules/dependencies.md)|References that GitHub turns into empty strings: inputs, step outputs, `needs`, and variables and secrets missing in the repository.|
|[Workflow Runners](docs/rules/workflow_runners.md)|`runs-on` with `latest`, and jobs without `timeout-minutes`.|
|[Security](docs/rules/security.md)|Code injection, pull request code run with secrets, `permissions`, `secrets: inherit`, secrets in logs, self-hosted runners on public triggers.|

Run `octo-linter init` to get a config file with all the rules, each with a short description.

## Documentation

- [Configuration](docs/configuration.md)
- [Building](docs/building.md)
- [Running locally](docs/running-locally.md)
- [GitHub Actions Workflow](docs/github-actions-workflow.md)
- [Demo](docs/demo.md)
- [Adding a New Rule](docs/add_rule.md)

## Running
Check below help message for `lint` command:

```
Runs the linter on files from a specific directory

Usage:
octo-linter lint [flags]

Flags:
-c, --config string                      Linter config with rules in YAML format
-a, --github-annotations                 Print findings as GitHub Actions annotations to stdout, to show them on files and lines
    --github-annotations-prefix string   Path of the linted directory in the repository, used in paths of GitHub Actions annotations and SARIF (default ".github")
-h, --help                               help for lint
-l, --loglevel string                    One of INFO, ERR, WARN, DEBUG
-m, --logmultiline                       Each log entry key in a separate line
-o, --output string                      Path to where summary markdown gets generated
-u, --output-errors int                  Limit numbers of errors shown in the markdown output file
-p, --path string                        Path to .github directory (required)
    --sarif string                       Write findings to this file in the SARIF format, e.g. for GitHub code scanning
-s, --secrets-file string                Check if secret names exist in this file (one per line)
-z, --vars-file string                   Check if variable names exist in this file (one per line)
```

Use `-p` argument to point to `.github` directories.  The tool will search for any actions in the `actions`
directory, where each action is in its own sub-directory and its filename is either `action.yaml` or
`action.yml`.  And, it will search for workflows' `*.yml` and `*.yaml` files in `workflows` directory.

Additionally, all the variable names (meaning `${{ vars.NAME }}`) as well as secrets (`${{ secrets.NAME }}`)
in the workflow can be checked against a list of possible names.  Use `-z` and `-s` arguments with paths
to files containing a list of possible variable or secret names, with names being separated by new line or
space.  The lists can be made with the GitHub CLI, see
[Checking that variables and secrets exist](docs/rules/dependencies.md#checking-that-variables-and-secrets-exist).

### Configuration file
Octo-linter can be told what rules should be executed and which of them should be classified as errors.  The
rest will be shown as warnings.

If config is not passed, then the default one is used.  It can be found in 
[`internal/linter/dotgithub.yml`](internal/linter/dotgithub.yml).

**Use `init` command to create a default `dotgithub.yml` configuration file in current directory.** It lists all the
rules, each with a short description and a link to its documentation.

A rule runs only when it is in the configuration file, so rules added in a newer version of octo-linter do not run
with a configuration file created before. After upgrading, compare your file with a new default one, e.g.
`octo-linter init -d /tmp/dotgithub.yml`, and copy the new rules you want.

### Using docker image
Note that the image has to be present.
Replace the path to the `.github` directory.

````
git clone https://github.com/keenbytes/octo-linter.git

mkdir output

cd octo-linter/example
docker run --rm --name octo-linter \
  -v $(pwd)/dot-github:/dot-github \
  -v $(pwd):/config \
  -v $(pwd)/output:/output \
  ghcr.io/keenbytes/octo-linter/octo-linter:v3.13.0 \
  lint -p /dot-github -l WARN -c /config/config.yml -o /output -u 10
````


## Exit code
Tool exits with exit code `0` when everything is fine.  `1` when there are errors, `2` when there are only
warnings.  Additionally, it may exit with a different code, e.g. `22`.  These numbers indicate another error
whilst reading files.

