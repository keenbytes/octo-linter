# GitHub Actions Workflow

Below is an example of a workflow that uses octo-linter docker to check files in `.github`.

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
            ghcr.io/keenbytes/octo-linter/octo-linter:v3.10.0 \
            lint -p /dot-github -l WARN -m -a
````

The `-a` (`--github-annotations`) flag prints the findings as GitHub Actions annotations, so they are shown
on the files and lines in the summary of the workflow run, and in the "Files changed" tab of the pull request.
The paths in the annotations are made relative to the repository with `--github-annotations-prefix`, which
is `.github` by default, so they are correct also when the directory is mounted elsewhere in a container,
as `/dot-github` above.

GitHub shows at most 10 error and 10 warning annotations for each step, and 50 for each job. All of them
are still in the log.
