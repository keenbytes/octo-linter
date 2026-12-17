package security

import (
	"strings"
	"testing"

	"octo-linter/internal/dotgithub"
	"octo-linter/internal/linter/ruletest"
)

func TestRunSecretLeaksValidate(t *testing.T) {
	t.Parallel()

	for check := range runChecks {
		rule := RunSecretLeaks{Check: check, FileTypeRequired: "workflow"}

		err := rule.Validate(4)
		if err == nil {
			t.Errorf("RunSecretLeaks(%s).Validate should return error when conf is not bool", check)
		}

		err = rule.Validate(true)
		if err != nil {
			t.Errorf("RunSecretLeaks(%s).Validate should not return error when conf is bool", check)
		}
	}

	rule := RunSecretLeaks{Check: "unknown", FileTypeRequired: "workflow"}

	err := rule.Validate(true)
	if err == nil {
		t.Errorf("RunSecretLeaks.Validate should return error when the check is unknown")
	}
}

func TestRunSecretLeaksConfigName(t *testing.T) {
	t.Parallel()

	rule := RunSecretLeaks{Check: CheckXtrace, FileTypeRequired: "workflow"}

	if name := rule.ConfigName(2); name != "security__workflow_run_no_xtrace_with_secrets" {
		t.Errorf("unexpected workflow config name: %s", name)
	}

	if name := rule.ConfigName(1); name != "security__action_run_no_xtrace_with_secrets" {
		t.Errorf("unexpected action config name: %s", name)
	}
}

// Each expected error is the beginning of the message: the job and the step.
//
//nolint:gochecknoglobals
var runSecretLeaksExpected = map[string]struct {
	workflow []string
	action   []string
}{
	CheckEnvDump: {
		workflow: []string{
			"job 'env-dump', step 'dump-env': 'env' prints",
			"job 'env-dump', step 'dump-printenv-sorted': 'printenv' prints",
			"job 'env-dump', step 'dump-export': 'export -p' prints",
		},
		action: []string{"step 'Leaks': 'env' prints"},
	},
	CheckXtrace: {
		workflow: []string{
			"job 'xtrace', step 'set-x': 'set -x' prints",
			"job 'xtrace', step 'set-eux': 'set -euxo pipefail' prints",
			"job 'xtrace', step 'set-o-xtrace': 'set -o xtrace' prints",
			"job 'xtrace', step 'bash-x': 'bash -x ./deploy.sh' prints",
			"job 'xtrace', step 'shell-x': shell 'bash -x {0}' prints",
			"job 'xtrace-defaults', step 'deploy': shell 'bash -ex {0}' prints",
		},
		action: []string{"step 'Leaks': 'set -x' prints"},
	},
	CheckInterpolation: {
		workflow: []string{
			"job 'interpolation', step 'inline-secret': '${{ secrets.DEPLOY_TOKEN }}' puts",
			"job 'interpolation', step 'inline-github-token': '${{ github.token }}' puts",
			"job 'interpolation', step 'inline-pwsh': '${{ secrets.DEPLOY_TOKEN }}' puts",
			"job 'transform', step 'expression': '${{ secrets.DEPLOY_TOKEN }}' puts",
		},
		action: []string{"step 'Leaks': '${{ inputs.api-token }}' puts"},
	},
	CheckTransform: {
		workflow: []string{
			"job 'transform', step 'base64': 'echo $DEPLOY_TOKEN | base64' changes",
			"job 'transform', step 'jq': 'echo $CREDS | jq -r .password' changes",
			"job 'transform', step 'here-string': 'base64 <<< $DEPLOY_TOKEN' changes",
			"job 'transform', step 'substring': 'echo ${DEPLOY_TOKEN:0:4}' changes",
			"job 'transform', step 'expression': 'echo ${{ secrets.DEPLOY_TOKEN }} | rev' changes",
		},
		action: []string{"step 'Leaks': 'echo ${{ inputs.api-token }} | base64' changes"},
	},
	CheckUnmaskedOutput: {
		workflow: []string{
			"job 'unmasked-output', step 'runtime-token': 'echo token=$TOKEN >> $GITHUB_OUTPUT' " +
				"writes '$TOKEN' to GITHUB_OUTPUT",
			"job 'unmasked-output', step 'from-json': 'echo DB_PASSWORD=$DB_PASSWORD >> $GITHUB_ENV' " +
				"writes '$DB_PASSWORD' to GITHUB_ENV",
			"job 'unmasked-output', step 'tee': 'tee -a $GITHUB_OUTPUT' writes '$PASSWORD' to GITHUB_OUTPUT",
			"job 'unmasked-output', step 'heredoc': 'cat <<EOF >> $GITHUB_ENV' writes '$SESSION' to GITHUB_ENV",
			"job 'unmasked-output', step 'substring': 'echo short=$SHORT >> $GITHUB_OUTPUT' writes '$SHORT' to GITHUB_OUTPUT",
		},
		action: []string{
			"step 'Leaks': 'echo token=$TOKEN_B64 >> $GITHUB_OUTPUT' writes '$TOKEN_B64' to GITHUB_OUTPUT",
		},
	},
	CheckCredentialsPrint: {
		workflow: []string{
			"job 'credentials-print', step 'ecr-print': 'aws ecr get-login-password --region eu-west-1' prints",
			"job 'credentials-print', step 'gh-token': 'gh auth token' prints",
			"job 'credentials-print', step 'sts-jq': 'aws sts assume-role",
		},
		action: []string{"step 'Leaks': 'gh auth token' prints"},
	},
}

func TestRunSecretLeaks(t *testing.T) {
	t.Parallel()

	d := ruletest.GetDotGithub()

	for check, expected := range runSecretLeaksExpected {
		for _, fileType := range []string{"workflow", "action"} {
			rule := RunSecretLeaks{Check: check, FileTypeRequired: fileType}

			expectedErrors := expected.workflow
			if fileType == "action" {
				expectedErrors = expected.action
			}

			found := false

			fn := func(f dotgithub.File, _ string) {
				found = true

				compliant, ruleErrors, err := ruletest.Lint(2, rule, true, f, d)
				if err != nil {
					t.Errorf("RunSecretLeaks(%s).Lint failed with an error: %s", check, err.Error())
				}

				if compliant {
					t.Errorf(
						"RunSecretLeaks(%s).Lint on %s should not be compliant",
						check,
						fileType,
					)
				}

				assertRunSecretLeaksErrors(t, check+" "+fileType, ruleErrors, expectedErrors)
			}

			if fileType == "workflow" {
				ruletest.Workflow(d, "security-run-secret-leaks.yml", fn)
			} else {
				ruletest.Action(d, "security-run-secret-leaks", fn)
			}

			if !found {
				t.Errorf("test %s for check %s not found", fileType, check)
			}
		}
	}
}

func assertRunSecretLeaksErrors(t *testing.T, name string, ruleErrors, expectedErrors []string) {
	t.Helper()

	if len(ruleErrors) != len(expectedErrors) {
		t.Errorf(
			"RunSecretLeaks (%s) sent %d errors, expected %d:\n%s",
			name,
			len(ruleErrors),
			len(expectedErrors),
			strings.Join(ruleErrors, "\n"),
		)

		return
	}

	for i, expectedError := range expectedErrors {
		// ruletest.Lint prefixes the message with the path and the rule name.
		_, message, _ := strings.Cut(ruleErrors[i], ": ")
		if !strings.HasPrefix(message, expectedError) {
			t.Errorf(
				"RunSecretLeaks (%s) error %d is:\n%s\nexpected it to start with:\n%s",
				name,
				i,
				message,
				expectedError,
			)
		}
	}
}

func TestRunSecretLeaksCompliant(t *testing.T) {
	t.Parallel()

	d := ruletest.GetDotGithub()

	for check := range runChecks {
		for _, fileType := range []string{"workflow", "action"} {
			rule := RunSecretLeaks{Check: check, FileTypeRequired: fileType}

			fn := func(f dotgithub.File, _ string) {
				compliant, ruleErrors, err := ruletest.Lint(2, rule, true, f, d)
				if err != nil {
					t.Errorf("RunSecretLeaks(%s).Lint failed with an error: %s", check, err.Error())
				}

				if !compliant || len(ruleErrors) > 0 {
					t.Errorf(
						"RunSecretLeaks(%s).Lint on valid %s should be compliant, got: %s",
						check,
						fileType,
						strings.Join(ruleErrors, "|"),
					)
				}
			}

			ruletest.Workflow(d, "valid-workflow.yml", fn)
			ruletest.Action(d, "valid-action", fn)
		}
	}
}
