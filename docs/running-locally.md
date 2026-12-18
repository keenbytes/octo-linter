# Running locally

## Syntax
Check below help message for `lint` command:

```
Runs the linter on files from a specific directory

Usage:
octo-linter lint [flags]

Flags:
-c, --config string         Linter config with rules in YAML format
-h, --help                  help for lint
-l, --loglevel string       One of INFO, ERR, WARN, DEBUG
-m, --logmultiline          Each log entry key in a separate line
-o, --output string         Path to where summary markdown gets generated
-u, --output-errors int     Limit numbers of errors shown in the markdown output file
-p, --path string           Path to .github directory (required)
-s, --secrets-file string   Check if secret names exist in this file (one per line)
-z, --vars-file string      Check if variable names exist in this file (one per line)
```

Use `-p` argument to point to `.github` directories.  The tool will search for any actions in the `actions`
directory, where each action is in its own sub-directory and its filename is either `action.yaml` or
`action.yml`.  And, it will search for workflows' `*.yml` and `*.yaml` files in `workflows` directory.

Additionally, all the variable names (meaning `${{ vars.NAME }}`) as well as secrets (`${{ secrets.NAME }}`)
in the workflow can be checked against a list of possible names.  Use `-z` and `-s` arguments with paths
to files containing a list of possible variable or secret names, with names being separated by new line or
space.  The lists can be made with the GitHub CLI, see
[Checking that variables and secrets exist](rules/dependencies.md#checking-that-variables-and-secrets-exist).  Check [Demo](demo.md) for a sample usage.

## Download
If not compiled, binary can be download from [repository releases](https://github.com/keenbytes/octo-linter/releases).

## Using binary
Tweak below command with a path pointing to `.github` and configuration file:

````
./octo-linter lint -p /path/to/.github -l WARN -c config.yaml -m
````

## Using docker image
````
docker run --rm --name octo-linter \
  -v /path/to/.github:/dot-github -v $(pwd):/config \
  ghcr.io/keenbytes/octo-linter/octo-linter:v3.10.0 \
  lint -p /dot-github -l WARN -c /config/config.yml -m
````

## Checking secrets and vars
Check [Demo](demo.md) page to see an example with checking called `secrets` and `vars`.
