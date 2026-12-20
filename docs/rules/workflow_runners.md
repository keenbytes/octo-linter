# workflow_runners

Group of rules checking various things related to runner.

Both rules are disabled in the config from `octo-linter init`. The example below enables them.

## Rules

```yaml
version: '3'
rules:
  workflow_runners:
    not_latest: true
    timeout_minutes_required: true
```

|Rule|Description|Value|
|----|-----------|-----|
|not_latest|Checks whether 'runs-on' does not contain the 'latest' string. In some case, runner version (image) should be frozen, instead of using the latest.|`bool`|
|timeout_minutes_required|Checks whether jobs have `timeout-minutes` set. See [below](#timeout_minutes_required).|`bool` or `int`|

### timeout_minutes_required

A job that hangs, e.g. on a test waiting for a network connection, runs for 6 hours by default: it uses up the
minutes of the account, and blocks a self-hosted runner. The rule reports jobs without `timeout-minutes`, with one
message per workflow:

```yaml
timeout_minutes_required: true   # every job sets 'timeout-minutes'
timeout_minutes_required: 60     # ... and it is at most 60 minutes
```

Jobs calling reusable workflows (`jobs.<id>.uses`) are not checked, as `timeout-minutes` cannot be set for them.
A timeout set with an expression, e.g. `${{ inputs.timeout }}`, is not compared with the maximum.

The rule is disabled (`false`) in the default configuration, as most jobs do not set `timeout-minutes`.
