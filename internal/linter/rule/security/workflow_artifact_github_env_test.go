package security

import (
	"strings"
	"testing"

	"octo-linter/internal/dotgithub"
	"octo-linter/internal/linter/ruletest"
)

func TestWorkflowArtifactInGithubEnvValidate(t *testing.T) {
	t.Parallel()

	rule := WorkflowArtifactInGithubEnv{}

	if rule.Validate(4) == nil {
		t.Error("WorkflowArtifactInGithubEnv.Validate should return error when conf is not bool")
	}

	if rule.Validate(true) != nil {
		t.Error("WorkflowArtifactInGithubEnv.Validate should not return error when conf is bool")
	}
}

func TestWorkflowArtifactInGithubEnv(t *testing.T) {
	t.Parallel()

	const workflowRun = "runs on 'workflow_run' after 'Security PR code run on pull_request' " +
		"(security-pr-code-run-safe.yml), which runs for pull requests, with the secrets of the repository, and "

	tests := map[string][]string{
		"security-artifact-github-env.yml": {
			"job 'cat-direct' " + workflowRun +
				"step 'download' downloads an artifact, and step 'set-env': 'cat vars.env >> $GITHUB_ENV' writes data read from " +
				"a file to GITHUB_ENV; a line break",
			"job 'github-script-path' " + workflowRun +
				"step 'download' downloads an artifact, and step 'add-path': 'tee -a $GITHUB_PATH' writes data " +
				"read from a file to GITHUB_PATH;",
			"job 'same-step-variable' " + workflowRun +
				"step 'download-and-set' downloads an artifact, and 'echo PR=$PR >> $GITHUB_ENV' writes data read from a file " +
				"to GITHUB_ENV;",
			"job 'substitution' " + workflowRun +
				"step 'download' downloads an artifact, and step 'set-env': 'echo PR_NUMBER=$(cat pr_number.txt) >> " +
				"$GITHUB_ENV' writes data read from a file to GITHUB_ENV;",
		},
		"security-pr-code-run-target.yml": {
			"job 'artifact-env' runs on 'pull_request_target' with the secrets of the repository, and step " +
				"'download' downloads an artifact, and step 'set-env': 'echo REF=$(cat ref.txt) >> $GITHUB_ENV' writes data read " +
				"from a file to GITHUB_ENV;",
		},
		"security-workflow-run-code-run-push.yml": {},
		"valid-workflow.yml":                      {},
	}

	d := ruletest.GetDotGithub()
	rule := WorkflowArtifactInGithubEnv{}

	for file, expected := range tests {
		found := false

		ruletest.Workflow(d, file, func(f dotgithub.File, _ string) {
			found = true

			compliant, ruleErrors, err := ruletest.Lint(2, rule, true, f, d)
			if err != nil {
				t.Errorf(
					"WorkflowArtifactInGithubEnv.Lint on %s failed with an error: %s",
					file,
					err.Error(),
				)
			}

			if compliant != (len(expected) == 0) {
				t.Errorf(
					"WorkflowArtifactInGithubEnv.Lint on %s returned compliant=%v",
					file,
					compliant,
				)
			}

			if len(ruleErrors) != len(expected) {
				t.Errorf(
					"WorkflowArtifactInGithubEnv.Lint on %s sent %d errors, expected %d:\n%s",
					file,
					len(ruleErrors),
					len(expected),
					strings.Join(ruleErrors, "\n"),
				)

				return
			}

			for i, expectedError := range expected {
				if !strings.Contains(ruleErrors[i], expectedError) {
					t.Errorf(
						"error %d on %s is:\n%s\nexpected it to contain:\n%s",
						i,
						file,
						ruleErrors[i],
						expectedError,
					)
				}
			}
		})

		if !found {
			t.Errorf("test file %s not found", file)
		}
	}
}

func TestFileDataWrites(t *testing.T) {
	t.Parallel()

	tests := map[string]int{
		`echo "PR=$(cat pr.txt)" >> "$GITHUB_ENV"`:                                                1,
		"echo \"PR=`cat pr.txt`\" >> $GITHUB_ENV":                                                 1,
		`echo "PR=$(< pr.txt)" >> $GITHUB_ENV`:                                                    1,
		`jq -r '"VERSION=" + .version' meta.json >> "$GITHUB_ENV"`:                                1,
		"cat path.txt >> \"$GITHUB_PATH\"":                                                        1,
		"read_it() { :; }\nX=$(head -1 x)\nY=\"$X\"\necho \"Y=$Y\" >> $GITHUB_ENV":                1,
		"cat <<EOF >> $GITHUB_ENV\nPR=$(cat pr.txt)\nEOF":                                         1,
		`echo "PR=$(cat pr.txt)" >> "$GITHUB_OUTPUT"`:                                             0,
		`echo "PR=$(cat pr.txt)"`:                                                                 0,
		`echo "DATE=$(date)" >> "$GITHUB_ENV"`:                                                    0,
		`echo "PR=$PR" >> "$GITHUB_ENV"`:                                                          0,
		"PR=$(cat pr.txt)\nif [[ \"$PR\" =~ ^[0-9]+$ ]]; then echo \"PR=$PR\" >> $GITHUB_ENV; fi": 0,
	}

	for script, expected := range tests {
		if got := fileDataWrites(script); len(got) != expected {
			t.Errorf(
				"fileDataWrites(%q) found %d writes, want %d: %v",
				script,
				len(got),
				expected,
				got,
			)
		}
	}
}
