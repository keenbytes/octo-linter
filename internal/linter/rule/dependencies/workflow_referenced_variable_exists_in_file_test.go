package dependencies

import (
	"slices"
	"strings"
	"testing"

	"octo-linter/internal/action"
	"octo-linter/internal/dotgithub"
	"octo-linter/internal/linter/ruletest"
	"octo-linter/internal/workflow"
)

const testWorkflowWithVarsAndSecrets = `name: Deploy
on: push
jobs:
  main:
    runs-on: ubuntu-24.04
    steps:
      - run: ./deploy.sh "$REGION"
        env:
          REGION: ${{ vars.region }}
          MISSING_VAR: ${{ vars.REGOIN }}
          TOKEN: ${{ secrets.deploy_token }}
          GH_TOKEN: ${{ secrets.GITHUB_TOKEN }}
          MISSING_SECRET: ${{ secrets.DEPLOY_TOKN }}
`

func TestWorkflowReferencedVariableExistsInFile(t *testing.T) {
	t.Parallel()

	//nolint:exhaustruct_v5
	workflowInstance := &workflow.Workflow{
		Path: "deploy.yml",
		Raw:  []byte(testWorkflowWithVarsAndSecrets),
	}

	err := workflowInstance.Unmarshal(true)
	if err != nil {
		t.Fatal(err)
	}

	newDotGithub := func(vars, secrets map[string]bool) *dotgithub.DotGithub {
		return &dotgithub.DotGithub{
			Actions:         map[string]*action.Action{},
			ExternalActions: map[string]*action.Action{},
			Workflows:       map[string]*workflow.Workflow{"deploy.yml": workflowInstance},
			Vars:            vars,
			Secrets:         secrets,
		}
	}

	rule := WorkflowReferencedVariableExistsInFile{}

	t.Run("reports names missing from the lists", func(t *testing.T) {
		t.Parallel()

		// Names are stored in upper case when the lists are read.
		d := newDotGithub(map[string]bool{"REGION": true}, map[string]bool{"DEPLOY_TOKEN": true})

		compliant, glitches, err := ruletest.LintGlitches(2, rule, true, workflowInstance, d)
		if err != nil {
			t.Fatal(err)
		}

		if compliant {
			t.Error("the rule should report the missing names")
		}

		got := make([]string, 0, len(glitches))
		for _, finding := range glitches {
			got = append(got, finding.ErrText)

			if finding.Line == 0 {
				t.Errorf("finding without a line: %s", finding.ErrText)
			}
		}

		slices.Sort(got)

		want := []string{
			"calls a secret 'DEPLOY_TOKN' that does not exist in the secrets file",
			"calls a variable 'REGOIN' that does not exist in the vars file",
		}
		if !slices.Equal(got, want) {
			t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	})

	t.Run("checks nothing without lists", func(t *testing.T) {
		t.Parallel()

		d := newDotGithub(map[string]bool{}, map[string]bool{})

		compliant, glitches, err := ruletest.LintGlitches(2, rule, true, workflowInstance, d)
		if err != nil || !compliant || len(glitches) > 0 {
			t.Errorf(
				"the rule should check nothing without lists, got: %v %v %v",
				compliant,
				glitches,
				err,
			)
		}
	})

	t.Run("disabled", func(t *testing.T) {
		t.Parallel()

		d := newDotGithub(map[string]bool{"REGION": true}, map[string]bool{"DEPLOY_TOKEN": true})

		compliant, glitches, err := ruletest.LintGlitches(2, rule, false, workflowInstance, d)
		if err != nil || !compliant || len(glitches) > 0 {
			t.Errorf(
				"a disabled rule should check nothing, got: %v %v %v",
				compliant,
				glitches,
				err,
			)
		}
	})
}
