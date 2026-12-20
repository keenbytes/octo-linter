package usedactions

import (
	"strings"
	"testing"

	"octo-linter/internal/dotgithub"
	"octo-linter/internal/linter/ruletest"
)

func TestValidInputsValidate(t *testing.T) {
	t.Parallel()

	rule := ValidInputs{
		FileTypeRequired: "",
	}

	confBad := 4

	err := rule.Validate(confBad)
	if err == nil {
		t.Errorf("ValidInputs.Validate should return error when conf is %v", confBad)
	}

	confGood := true

	err = rule.Validate(confGood)
	if err != nil {
		t.Errorf(
			"ValidInputs.Validate should not return error (%s) when conf is %v",
			err.Error(),
			confGood,
		)
	}
}

func TestValidInputsNotCompliant(t *testing.T) {
	t.Parallel()

	rule := ValidInputs{
		FileTypeRequired: "workflow",
	}
	conf := true
	d := ruletest.GetDotGithub()

	fn := func(f dotgithub.File, _ string) {
		compliant, ruleErrors, err := ruletest.Lint(2, rule, conf, f, d)
		if compliant {
			t.Errorf(
				"ValidInputs.Lint should return false when there invalid inputs used when calling an action",
			)
		}

		if err != nil {
			t.Errorf("ValidInputs.Lint failed with an error: %s", err.Error())
		}

		if len(ruleErrors) == 0 {
			t.Errorf("ValidInputs.Lint should send an error over the channel")
		}
	}

	ruletest.Workflow(d, "usedactions-valid-inputs.yml", fn)
}

func TestValidInputsCompliant(t *testing.T) {
	t.Parallel()

	rule := ValidInputs{
		FileTypeRequired: "workflow",
	}
	conf := true
	d := ruletest.GetDotGithub()

	fn := func(f dotgithub.File, _ string) {
		compliant, ruleErrors, err := ruletest.Lint(2, rule, conf, f, d)
		if !compliant {
			t.Errorf("ValidInputs.Lint should return true when there are not any invalid inputs")
		}

		if err != nil {
			t.Errorf("ValidInputs.Lint failed with an error: %s", err.Error())
		}

		if len(ruleErrors) > 0 {
			t.Errorf(
				"ValidInputs.Lint should not send any error over the channel, sent %s",
				strings.Join(ruleErrors, "|"),
			)
		}
	}

	ruletest.Workflow(d, "valid-workflow.yml", fn)
}

func TestValidInputsRequiredWithDefault(t *testing.T) {
	t.Parallel()

	for _, fileType := range []string{"workflow", "action"} {
		rule := ValidInputs{
			FileTypeRequired: fileType,
		}
		d := ruletest.GetDotGithub()

		fn := func(f dotgithub.File, _ string) {
			_, ruleErrors, err := ruletest.Lint(2, rule, true, f, d)
			if err != nil {
				t.Errorf("ValidInputs.Lint failed with an error: %s", err.Error())
			}

			want := "called action requires input 'required-input-1'"
			found := false

			for _, ruleError := range ruleErrors {
				if strings.Contains(ruleError, "required-input-with-default") {
					t.Errorf(
						"ValidInputs.Lint should not report a required input with a default value: %s",
						ruleError,
					)
				}

				if strings.Contains(ruleError, want) {
					found = true
				}
			}

			if !found {
				t.Errorf(
					"ValidInputs.Lint should report a missing required input without a default value",
				)
			}
		}

		if fileType == "workflow" {
			ruletest.Workflow(d, "usedactions-valid-inputs.yml", fn)
		} else {
			ruletest.Action(d, "usedactions-valid-inputs", fn)
		}
	}
}
