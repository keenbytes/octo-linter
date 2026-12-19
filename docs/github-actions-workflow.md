# GitHub Actions Workflow

## Using the action

The simplest way to run octo-linter in a workflow is the action from this repository:

````yaml
---
name: Lint GitHub Actions

on:
  pull_request:
    paths:
      - '.github/**'

permissions:
  contents: read

jobs:
  main:
    runs-on: ubuntu-24.04
    timeout-minutes: 10
    steps:
      - uses: actions/checkout@v4
        with:
          persist-credentials: false

      - uses: keenbytes/octo-linter@v3.11.0
````

It lints the `.github` directory with `.github/dotgithub.yml` as the config, or with the built-in default config
when that file does not exist, and shows the findings as annotations on the files and lines in the summary of the
workflow run, and in the "Files changed" tab of the pull request.

Pin the action to the commit SHA of the release, e.g. `keenbytes/octo-linter@<sha> # v3.11.0`, as the
`must_be_pinned` rule suggests.

### Inputs

|Input|Default|Description|
|-----|-------|-----------|
|`path`|`.github`|Path of the directory with workflows and actions in the repository.|
|`config`|empty|Path of the config file in the repository. When empty, `<path>/dotgithub.yml` is used if it exists, and the built-in default config otherwise.|
|`loglevel`|`WARN`|Lowest level of the log messages, one of `ERR`, `WARN`, `INFO` and `DEBUG`.|
|`vars-file`|empty|Path of a file with the names of the variables of the repository, to check that referenced variables exist.|
|`secrets-file`|empty|Path of a file with the names of the secrets of the repository, to check that referenced secrets exist.|
|`annotations`|`true`|Show the findings as annotations on the files and lines.|
|`fail-on-warnings`|`false`|Fail the step also when there are only warnings, and no errors.|
|`sarif`|empty|Path of a file to write the findings to in the SARIF format, to upload them to code scanning. See [below](#code-scanning). Available from the release after v3.11.0.|

The step fails when there are errors. When there are only warnings, it succeeds, unless `fail-on-warnings` is
`true`.

### Checking variables and secrets

The lists of variables and secrets can be made in a step before, see
[Checking that variables and secrets exist](rules/dependencies.md#checking-that-variables-and-secrets-exist).
Listing secrets needs a token with access to them, e.g. from a secret:

````yaml
      - name: List variables and secrets
        env:
          GH_TOKEN: ${{ secrets.OCTO_LINTER_TOKEN }}
        run: |
          gh variable list --json name -q '.[].name' > vars.txt
          gh secret list --json name -q '.[].name' > secrets.txt

      - uses: keenbytes/octo-linter@v3.11.0
        with:
          vars-file: vars.txt
          secrets-file: secrets.txt
````

### Annotations

GitHub shows at most 10 error and 10 warning annotations for each step, and 50 for each job. All the findings
are still in the log.

### Code scanning

The findings can also be uploaded to GitHub code scanning, which shows them in the "Security" tab of the
repository. Unlike annotations, code scanning keeps an alert until the problem is fixed, shows when it appeared
and when it was fixed, has no limit on the number of findings, and lets you dismiss an alert as a false positive.
Code scanning is available in public repositories, and in private ones with GitHub Advanced Security.

The `sarif` input writes the findings to a file in the SARIF 2.1.0 format, and
`github/codeql-action/upload-sarif` uploads it. The upload needs the `security-events: write` permission, and
`if: always()`, as the linter step fails when there are errors:

````yaml
jobs:
  main:
    runs-on: ubuntu-24.04
    timeout-minutes: 10
    permissions:
      contents: read
      security-events: write
    steps:
      - uses: actions/checkout@v4
        with:
          persist-credentials: false

      - uses: keenbytes/octo-linter@<version>
        with:
          sarif: octo-linter.sarif

      - uses: github/codeql-action/upload-sarif@v4
        if: always()
        with:
          sarif_file: octo-linter.sarif
          category: octo-linter
````

Each rule links to the documentation of its group, and has the group as a tag, e.g. `security`. Findings about
a whole file, e.g. a missing `description`, are shown on its first line. The file is written also when there are
no findings, so that code scanning closes the alerts that were fixed.

With the CLI, use the `--sarif` flag, e.g. `octo-linter lint -p .github --sarif octo-linter.sarif`. As with
annotations, the paths in the file are made relative to the repository with `--github-annotations-prefix`.

## Using the Docker image

The image can also be run directly:

````yaml
---
name: GitHub Actions YAML linter

on:
  pull_request:
    paths:
      - '.github/**.yml'
      - '.github/**.yaml'

jobs:
  main:
    name: Lint
    runs-on: ubuntu-24.04
    steps:
      - name: Checkout code
        uses: actions/checkout@v4

      - name: Run octo-linter
        run: |
          # we assume that the dotgithub.yml file 
          # is present in .github directory
          docker run --rm --name octo-linter \
            -v $(pwd)/.github:/dot-github \
            ghcr.io/keenbytes/octo-linter/octo-linter:v3.11.0 \
            lint -p /dot-github -l WARN -m -a
````

The `-a` (`--github-annotations`) flag prints the findings as GitHub Actions annotations. The paths in the
annotations are made relative to the repository with `--github-annotations-prefix`, which is `.github` by
default, so they are correct also when the directory is mounted elsewhere in a container, as `/dot-github` above.
