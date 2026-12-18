# octo-linter

![octo-linter](octo-linter.png "octo-linter")

A tool that validates GitHub Actions workflow and action YAML files. It checks for syntax errors, such as
invalid inputs and outputs, and lints for missing descriptions, invalid rules, and other best practice
violations, ensuring your workflows are error-free and adhere to GitHub Actions standards.

This application is a refactored and enhanced software that I
have created few years ago.  In the new version, rules can be configured, checks are executed in parallel,
and log level command line argument has been introduced.  Also, each rule's source code is now extracted
to a separate file for better maintenance.

## Quick start

Add this step to a workflow, after `actions/checkout`:

```yaml
- uses: keenbytes/octo-linter@v3.10.1
```

It lints `.github` and shows the findings as annotations on the lines of the files in the pull request. See
[GitHub Actions Workflow](docs/github-actions-workflow.md) for the inputs, and a full workflow.

## Documentation

Complete documentation can be found in the `docs` directory.

### Getting Started
- [Configuration](docs/configuration.md)
- [Building](docs/building.md)
- [Running locally](docs/running-locally.md)
- [GitHub Actions Workflow](docs/github-actions-workflow.md)
- [Demo](docs/demo.md)

### Rules
- [Filenames](docs/rules/filenames.md)
- [Naming Conventions](docs/rules/naming_conventions.md)
- [Required Fields](docs/rules/required_fields.md)
- [Referenced Variables](docs/rules/referenced_variables.md)
- [Used Actions](docs/rules/used_actions.md)
- [Dependencies](docs/rules/dependencies.md)
- [Workflow Runners](docs/rules/workflow_runners.md)
- [Security](docs/rules/security.md)

### Development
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
    --github-annotations-prefix string   Path of the linted directory in the repository, used in paths of GitHub Actions annotations (default ".github")
-h, --help                               help for lint
-l, --loglevel string                    One of INFO, ERR, WARN, DEBUG
-m, --logmultiline                       Each log entry key in a separate line
-o, --output string                      Path to where summary markdown gets generated
-u, --output-errors int                  Limit numbers of errors shown in the markdown output file
-p, --path string                        Path to .github directory (required)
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
docker run --platform=linux/amd64 --rm --name octo-linter \
  -v $(pwd)/dot-github:/dot-github \
  -v $(pwd):/config \
  -v $(pwd)/output:/output \
  ghcr.io/keenbytes/octo-linter/octo-linter:v3.10.1 \
  lint -p /dot-github -l WARN -c /config/config.yml -o /output -u 10
````


## Exit code
Tool exits with exit code `0` when everything is fine.  `1` when there are errors, `2` when there are only
warnings.  Additionally, it may exit with a different code, e.g. `22`.  These numbers indicate another error
whilst reading files.

