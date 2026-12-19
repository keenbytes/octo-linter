// Package main contains utils.
package main

import (
	"bytes"
	_ "embed"
	"go/format"
	"log"
	"os"
	"text/template"
)

// configRulesTemplate is the template of the rule registry. It is embedded so
// that the generator never reads a path built from runtime input.
//
//go:embed internal/linter/config_rules.go.tpl
var configRulesTemplate string

// generatedConfigRulesFile is the output file. The generator is run by a
// generate directive in internal/linter, and go generate always runs it from
// that package's directory, so a path relative to it is enough.
const generatedConfigRulesFile = "generated_config_rules.go"

// S represents a struct that is about to be generated.
type S struct {
	N string
	F map[string]string
}

const (
	// FileModeConfigRules defines mode for the config rules generated file.
	FileModeConfigRules = 0o600
)

//nolint:maintidx // the rule registry is a long literal
func main() {
	tplObj := struct {
		Rules map[string]S
	}{
		Rules: map[string]S{
			"filenames__action_filename_extensions_allowed": {
				N: "filenames.FilenameExtensionsAllowed",
				F: map[string]string{"FileTypeRequired": `"action"`},
			},
			//nolint:exhaustruct_v5
			"filenames__action_directory_name_format": {
				N: "filenames.ActionDirectoryNameFormat",
			},
			"filenames__workflow_filename_extensions_allowed": {
				N: "filenames.FilenameExtensionsAllowed",
				F: map[string]string{"FileTypeRequired": `"workflow"`},
			},
			//nolint:exhaustruct_v5
			"filenames__workflow_filename_base_format": {
				N: "filenames.WorkflowFilenameBaseFormat",
			},
			//nolint:exhaustruct_v5
			"workflow_runners__not_latest": {
				N: "runners.NotLatest",
			},
			//nolint:exhaustruct_v5
			"workflow_runners__timeout_minutes_required": {
				N: "runners.TimeoutMinutesRequired",
			},
			"referenced_variables_in_actions__not_one_word": {
				N: "refvars.NotOneWord",
				F: map[string]string{"FileTypeRequired": `"action"`},
			},
			"referenced_variables_in_actions__not_in_double_quotes": {
				N: "refvars.NotInDoubleQuotes",
				F: map[string]string{"FileTypeRequired": `"action"`},
			},
			"referenced_variables_in_workflows__not_one_word": {
				N: "refvars.NotOneWord",
				F: map[string]string{"FileTypeRequired": `"workflow"`},
			},
			"referenced_variables_in_workflows__not_in_double_quotes": {
				N: "refvars.NotInDoubleQuotes",
				F: map[string]string{"FileTypeRequired": `"workflow"`},
			},
			//nolint:exhaustruct_v5
			"dependencies__workflow_needs_field_must_contain_already_existing_jobs": {
				N: "dependencies.WorkflowNeedsWithExistingJobs",
			},
			"dependencies__action_referenced_input_must_exists": {
				N: "dependencies.ReferencedInputExists",
				F: map[string]string{"FileTypeRequired": `"action"`},
			},
			//nolint:exhaustruct_v5
			"dependencies__action_referenced_step_output_must_exist": {
				N: "dependencies.ActionReferencedStepOutputExists",
			},
			//nolint:exhaustruct_v5
			"dependencies__workflow_referenced_variable_must_exists_in_attached_file": {
				N: "dependencies.WorkflowReferencedVariableExistsInFile",
			},
			"dependencies__workflow_referenced_input_must_exists": {
				N: "dependencies.ReferencedInputExists",
				F: map[string]string{"FileTypeRequired": `"workflow"`},
			},
			"used_actions_in_action_steps__source": {
				N: "usedactions.Source",
				F: map[string]string{"FileTypeRequired": `"action"`},
			},
			"used_actions_in_action_steps__must_exist": {
				N: "usedactions.Exists",
				F: map[string]string{"FileTypeRequired": `"action"`},
			},
			"used_actions_in_action_steps__must_have_valid_inputs": {
				N: "usedactions.ValidInputs",
				F: map[string]string{"FileTypeRequired": `"action"`},
			},
			"used_actions_in_action_steps__must_be_pinned": {
				N: "usedactions.MustBePinned",
				F: map[string]string{"FileTypeRequired": `"action"`},
			},
			"used_actions_in_action_steps__allowed_owners": {
				N: "usedactions.AllowedOwners",
				F: map[string]string{"FileTypeRequired": `"action"`},
			},
			"used_actions_in_action_steps__pinned_commit_must_be_in_repo": {
				N: "usedactions.PinnedCommitInRepo",
				F: map[string]string{"FileTypeRequired": `"action"`},
			},
			"used_actions_in_workflow_job_steps__source": {
				N: "usedactions.Source",
				F: map[string]string{"FileTypeRequired": `"workflow"`},
			},
			"used_actions_in_workflow_job_steps__must_exist": {
				N: "usedactions.Exists",
				F: map[string]string{"FileTypeRequired": `"workflow"`},
			},
			"used_actions_in_workflow_job_steps__must_have_valid_inputs": {
				N: "usedactions.ValidInputs",
				F: map[string]string{"FileTypeRequired": `"workflow"`},
			},
			"used_actions_in_workflow_job_steps__must_be_pinned": {
				N: "usedactions.MustBePinned",
				F: map[string]string{"FileTypeRequired": `"workflow"`},
			},
			"used_actions_in_workflow_job_steps__allowed_owners": {
				N: "usedactions.AllowedOwners",
				F: map[string]string{"FileTypeRequired": `"workflow"`},
			},
			"used_actions_in_workflow_job_steps__pinned_commit_must_be_in_repo": {
				N: "usedactions.PinnedCommitInRepo",
				F: map[string]string{"FileTypeRequired": `"workflow"`},
			},
			"naming_conventions__action_input_name_format": {
				N: "naming.Action",
				F: map[string]string{"Field": `naming.ActionFieldInputName`},
			},
			"naming_conventions__action_output_name_format": {
				N: "naming.Action",
				F: map[string]string{"Field": `naming.ActionFieldOutputName`},
			},
			"naming_conventions__action_referenced_variable_format": {
				N: "naming.Action",
				F: map[string]string{"Field": `naming.ActionFieldReferencedVariable`},
			},
			"naming_conventions__action_step_env_format": {
				N: "naming.Action",
				F: map[string]string{"Field": `naming.ActionFieldStepEnv`},
			},
			"naming_conventions__workflow_env_format": {
				N: "naming.Workflow",
				F: map[string]string{"Field": `naming.WorkflowFieldEnv`},
			},
			"naming_conventions__workflow_job_env_format": {
				N: "naming.Workflow",
				F: map[string]string{"Field": `naming.WorkflowFieldJobEnv`},
			},
			"naming_conventions__workflow_job_step_env_format": {
				N: "naming.Workflow",
				F: map[string]string{"Field": `naming.WorkflowFieldJobStepEnv`},
			},
			"naming_conventions__workflow_referenced_variable_format": {
				N: "naming.Workflow",
				F: map[string]string{"Field": `naming.WorkflowFieldReferencedVariable`},
			},
			"naming_conventions__workflow_dispatch_input_name_format": {
				N: "naming.Workflow",
				F: map[string]string{"Field": `naming.WorkflowFieldDispatchInputName`},
			},
			"naming_conventions__workflow_call_input_name_format": {
				N: "naming.Workflow",
				F: map[string]string{"Field": `naming.WorkflowFieldCallInputName`},
			},
			"naming_conventions__workflow_job_name_format": {
				N: "naming.Workflow",
				F: map[string]string{"Field": `naming.WorkflowFieldJobName`},
			},
			//nolint:exhaustruct_v5
			"naming_conventions__workflow_single_job_only_name": {
				N: "naming.WorkflowSingleJobOnlyName",
			},
			"required_fields__action_requires": {
				N: "required.Action",
				F: map[string]string{"Field": `required.ActionFieldAction`},
			},
			"required_fields__action_input_requires": {
				N: "required.Action",
				F: map[string]string{"Field": `required.ActionFieldInput`},
			},
			"required_fields__action_output_requires": {
				N: "required.Action",
				F: map[string]string{"Field": `required.ActionFieldOutput`},
			},
			"required_fields__workflow_requires": {
				N: "required.Workflow",
				F: map[string]string{"Field": `required.WorkflowFieldWorkflow`},
			},
			"required_fields__workflow_dispatch_input_requires": {
				N: "required.Workflow",
				F: map[string]string{"Field": `required.WorkflowFieldDispatchInput`},
			},
			"required_fields__workflow_call_input_requires": {
				N: "required.Workflow",
				F: map[string]string{"Field": `required.WorkflowFieldCallInput`},
			},
			//nolint:exhaustruct_v5
			"required_fields__workflow_requires_uses_or_runs_on_required": {
				N: "required.WorkflowUsesOrRunsOn",
			},
			"security__action_run_no_env_dump": {
				N: "security.RunSecretLeaks",
				F: map[string]string{
					"Check":            `security.CheckEnvDump`,
					"FileTypeRequired": `"action"`,
				},
			},
			"security__action_run_no_xtrace_with_secrets": {
				N: "security.RunSecretLeaks",
				F: map[string]string{
					"Check":            `security.CheckXtrace`,
					"FileTypeRequired": `"action"`,
				},
			},
			"security__action_run_no_secrets_interpolation": {
				N: "security.RunSecretLeaks",
				F: map[string]string{
					"Check":            `security.CheckInterpolation`,
					"FileTypeRequired": `"action"`,
				},
			},
			"security__action_run_no_secret_transform": {
				N: "security.RunSecretLeaks",
				F: map[string]string{
					"Check":            `security.CheckTransform`,
					"FileTypeRequired": `"action"`,
				},
			},
			"security__action_run_no_unmasked_secret_output": {
				N: "security.RunSecretLeaks",
				F: map[string]string{
					"Check":            `security.CheckUnmaskedOutput`,
					"FileTypeRequired": `"action"`,
				},
			},
			"security__action_run_no_credentials_print": {
				N: "security.RunSecretLeaks",
				F: map[string]string{
					"Check":            `security.CheckCredentialsPrint`,
					"FileTypeRequired": `"action"`,
				},
			},
			"security__action_run_no_untrusted_input_interpolation": {
				N: "security.UntrustedInputInterpolation",
				F: map[string]string{
					"FileTypeRequired": `"action"`,
				},
			},
			"security__workflow_run_no_untrusted_input_interpolation": {
				N: "security.UntrustedInputInterpolation",
				F: map[string]string{
					"FileTypeRequired": `"workflow"`,
				},
			},
			"security__workflow_checkout_no_persisted_credentials": {
				N: "security.CheckoutPersistedCredentials",
				F: map[string]string{
					"FileTypeRequired": `"workflow"`,
				},
			},
			"security__action_checkout_no_persisted_credentials": {
				N: "security.CheckoutPersistedCredentials",
				F: map[string]string{
					"FileTypeRequired": `"action"`,
				},
			},
			//nolint:exhaustruct_v5
			"security__workflow_privileged_trigger_no_artifact_in_github_env": {
				N: "security.WorkflowArtifactInGithubEnv",
			},
			//nolint:exhaustruct_v5
			"security__workflow_untrusted_trigger_no_self_hosted_runner": {
				N: "security.WorkflowSelfHostedRunner",
			},
			//nolint:exhaustruct_v5
			"security__workflow_on_workflow_run_no_pr_code_run": {
				N: "security.WorkflowRunCodeRun",
			},
			//nolint:exhaustruct_v5
			"security__workflow_privileged_trigger_no_pr_code_run": {
				N: "security.WorkflowPullRequestCodeRun",
			},
			"security__workflow_run_no_env_dump": {
				N: "security.RunSecretLeaks",
				F: map[string]string{
					"Check":            `security.CheckEnvDump`,
					"FileTypeRequired": `"workflow"`,
				},
			},
			"security__workflow_run_no_xtrace_with_secrets": {
				N: "security.RunSecretLeaks",
				F: map[string]string{
					"Check":            `security.CheckXtrace`,
					"FileTypeRequired": `"workflow"`,
				},
			},
			"security__workflow_run_no_secrets_interpolation": {
				N: "security.RunSecretLeaks",
				F: map[string]string{
					"Check":            `security.CheckInterpolation`,
					"FileTypeRequired": `"workflow"`,
				},
			},
			"security__workflow_run_no_secret_transform": {
				N: "security.RunSecretLeaks",
				F: map[string]string{
					"Check":            `security.CheckTransform`,
					"FileTypeRequired": `"workflow"`,
				},
			},
			"security__workflow_run_no_unmasked_secret_output": {
				N: "security.RunSecretLeaks",
				F: map[string]string{
					"Check":            `security.CheckUnmaskedOutput`,
					"FileTypeRequired": `"workflow"`,
				},
			},
			"security__workflow_run_no_credentials_print": {
				N: "security.RunSecretLeaks",
				F: map[string]string{
					"Check":            `security.CheckCredentialsPrint`,
					"FileTypeRequired": `"workflow"`,
				},
			},
			//nolint:exhaustruct_v5
			"security__workflow_permissions_required": {
				N: "security.WorkflowPermissionsRequired",
			},
			//nolint:exhaustruct_v5
			"security__workflow_permissions_write_allowed": {
				N: "security.WorkflowPermissionsWriteAllowed",
			},
			//nolint:exhaustruct_v5
			"security__workflow_secrets_inherit_allowed_for": {
				N: "security.WorkflowSecretsInheritAllowedFor",
			},
		},
	}

	buf := &bytes.Buffer{}
	t := template.Must(template.New("gend_tpl").Parse(configRulesTemplate))

	err := t.Execute(buf, &tplObj)
	if err != nil {
		panic("error executing template: " + err.Error())
	}

	formatted, err := format.Source(buf.Bytes())
	if err != nil {
		panic("error formatting generated code: " + err.Error())
	}

	err = os.WriteFile(generatedConfigRulesFile, formatted, FileModeConfigRules)
	if err != nil {
		panic("error writing generated file: " + err.Error())
	}

	log.Print("Generated " + generatedConfigRulesFile)
}
