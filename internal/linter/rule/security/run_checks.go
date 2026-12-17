package security

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

//nolint:gochecknoglobals
var (
	regexpXtraceOption = regexp.MustCompile(`^-[A-Za-z]*x[A-Za-z]*$`)

	// transformCommands change their input, so a secret passed through them is no longer masked.
	transformCommands = map[string]struct{}{
		"base64":  {},
		"base32":  {},
		"basenc":  {},
		"rev":     {},
		"xxd":     {},
		"od":      {},
		"hexdump": {},
		"cut":     {},
		"sed":     {},
		"awk":     {},
		"tr":      {},
		"jq":      {},
		"yq":      {},
		"fold":    {},
		"head":    {},
		"tail":    {},
		"openssl": {},
	}

	// passthroughCommands print (a part of) their input, so output piped into them still ends up in the log.
	passthroughCommands = map[string]struct{}{
		"cat": {}, "tee": {}, "sort": {}, "uniq": {}, "grep": {}, "less": {}, "more": {},
	}

	// printCommands print their arguments.
	printCommands = map[string]struct{}{"echo": {}, "printf": {}}

	shellsWithXtrace = map[string]struct{}{"bash": {}, "sh": {}, "zsh": {}, "dash": {}, "ksh": {}}

	githubFiles = []string{"GITHUB_OUTPUT", "GITHUB_ENV", "GITHUB_STATE"}

	// credentialsCommands print credentials to the standard output. Each one is a command name followed by
	// the words that must come after it, in order, with any options between them.
	credentialsCommands = [][]string{
		{"aws", "ecr", "get-login-password"},
		{"aws", "ecr-public", "get-login-password"},
		{"aws", "sts", "get-session-token"},
		{"aws", "sts", "assume-role"},
		{"aws", "sts", "assume-role-with-web-identity"},
		{"aws", "sts", "get-federation-token"},
		{"aws", "configure", "export-credentials"},
		{"gcloud", "auth", "print-access-token"},
		{"gcloud", "auth", "print-identity-token"},
		{"gcloud", "auth", "application-default", "print-access-token"},
		{"gh", "auth", "token"},
		{"az", "account", "get-access-token"},
		{"kubectl", "create", "token"},
		{"vault", "print", "token"},
	}
)

// checkEnvDump finds commands that print all environment variables in a step that has access to secrets.
func checkEnvDump(analysis *runAnalysis) []string {
	if !analysis.sensitive {
		return nil
	}

	messages := []string{}

	forEachPrintedCommand(analysis, func(command *shellCommand) {
		if isEnvDump(command) {
			messages = append(messages, fmt.Sprintf(
				"'%s' prints all environment variables in a step that uses secrets",
				analysis.display(command.text()),
			))
		}
	})

	return messages
}

func isEnvDump(command *shellCommand) bool {
	onlyOptions := func(allowAssignments bool) bool {
		for _, arg := range command.args {
			if strings.HasPrefix(arg, "-") || (allowAssignments && strings.Contains(arg, "=")) {
				continue
			}

			return false
		}

		return true
	}

	switch command.name {
	case "env":
		// 'env' with assignments only prints the environment; with a command, it runs the command.
		return onlyOptions(true)
	case "printenv", "export":
		return onlyOptions(false)
	case "declare", "typeset":
		for _, arg := range command.args {
			if strings.HasPrefix(arg, "-") && strings.ContainsAny(arg, "fF") {
				// Only functions are printed.
				return false
			}
		}

		return onlyOptions(false)
	case "set":
		return len(command.args) == 0
	}

	for _, arg := range command.args {
		if strings.HasPrefix(arg, "/proc/") && strings.HasSuffix(arg, "/environ") {
			return true
		}
	}

	return false
}

// checkXtrace finds 'set -x' and shells with the '-x' option in a step that has access to secrets.
func checkXtrace(analysis *runAnalysis) []string {
	if !analysis.sensitive {
		return nil
	}

	messages := []string{}

	if hasXtraceOption(strings.Fields(analysis.shell)) {
		messages = append(messages, fmt.Sprintf(
			"shell '%s' prints every command with expanded variables in a step that uses secrets",
			analysis.shell,
		))
	}

	for _, pipeline := range analysis.pipelines {
		for _, command := range pipeline.commands {
			if isXtrace(command) {
				messages = append(messages, fmt.Sprintf(
					"'%s' prints every command with expanded variables in a step that uses secrets",
					analysis.display(command.text()),
				))
			}
		}
	}

	return messages
}

func isXtrace(command *shellCommand) bool {
	if command.name == "set" {
		for i, arg := range command.args {
			if regexpXtraceOption.MatchString(arg) {
				return true
			}

			if arg == "-o" && i+1 < len(command.args) && command.args[i+1] == "xtrace" {
				return true
			}
		}

		return false
	}

	return hasXtraceOption(append([]string{command.name}, command.args...))
}

// hasXtraceOption checks whether a shell command line, e.g. 'bash -ex {0}', turns on xtrace.
func hasXtraceOption(words []string) bool {
	if len(words) == 0 {
		return false
	}

	if _, isShell := shellsWithXtrace[strings.TrimPrefix(words[0], "/bin/")]; !isShell {
		return false
	}

	for i := 1; i < len(words); i++ {
		word := words[i]
		if !strings.HasPrefix(word, "-") || word == "--" {
			// Options end at the first argument, e.g. the script to run.
			return false
		}

		if regexpXtraceOption.MatchString(word) {
			return true
		}

		if word == "-o" && i+1 < len(words) && words[i+1] == "xtrace" {
			return true
		}
	}

	return false
}

// checkInterpolation finds secrets put straight into the script with '${{ }}', instead of an environment variable.
// It works for any shell.
func checkInterpolation(analysis *runAnalysis) []string {
	messages := []string{}

	for _, expression := range analysis.expressions {
		if analysis.isSecretExpression(expression) {
			messages = append(messages, fmt.Sprintf(
				"'${{ %s }}' puts a secret straight into the script; pass it in 'env' and use the variable instead",
				expression,
			))
		}
	}

	return messages
}

// checkTransform finds pipelines that change a secret, e.g. with 'base64', and print the result, which GitHub does
// not mask.
func checkTransform(analysis *runAnalysis) []string {
	messages := []string{}

	for _, pipeline := range analysis.pipelines {
		if pipeline.captured || !printsToLog(pipeline, 0) {
			continue
		}

		for index, command := range pipeline.commands {
			if !analysis.referencesSecret(command.refText()) {
				continue
			}

			if !printsToLog(pipeline, index) {
				break
			}

			if transformsSecret(analysis, pipeline, index) {
				messages = append(messages, fmt.Sprintf(
					"'%s' changes a secret and prints the result, which GitHub does not mask",
					analysis.display(pipelineText(pipeline)),
				))
			}

			break
		}
	}

	return messages
}

// transformsSecret checks whether the command at the index, which references a secret, or a command after it
// changes the secret.
func transformsSecret(analysis *runAnalysis, pipeline *shellPipeline, index int) bool {
	command := pipeline.commands[index]

	if _, isTransform := transformCommands[command.name]; isTransform {
		// The secret is passed straight to the command, e.g. 'base64 <<< "$TOKEN"'.
		return true
	}

	if _, isPrint := printCommands[command.name]; !isPrint {
		// The secret is used by the command, e.g. 'curl -H "Authorization: Bearer $TOKEN"', so what goes down
		// the pipeline is the command's output, not the secret.
		return false
	}

	if analysis.operatesOnSecretVar(command.refText()) {
		return true
	}

	for _, next := range pipeline.commands[index+1:] {
		if _, isTransform := transformCommands[next.name]; isTransform {
			return true
		}
	}

	return false
}

// checkUnmaskedOutput finds secrets that GitHub does not mask written to GITHUB_OUTPUT, GITHUB_ENV or
// GITHUB_STATE without '::add-mask::'.
func checkUnmaskedOutput(analysis *runAnalysis) []string {
	messages := []string{}

	for _, pipeline := range analysis.pipelines {
		var referencesText strings.Builder

		for _, command := range pipeline.commands {
			referencesText.WriteString(command.refText() + "\n")

			githubFile := writtenGithubFile(command)
			if githubFile == "" {
				continue
			}

			secrets := analysis.referencedSecrets(referencesText.String())
			names := make([]string, 0, len(secrets))

			for name, kind := range secrets {
				if _, isMasked := analysis.maskedVars[strings.TrimPrefix(name, "$")]; kind == secretDerived &&
					!isMasked {
					names = append(names, name)
				}
			}

			sort.Strings(names)

			for _, name := range names {
				messages = append(messages, fmt.Sprintf(
					"'%s' writes '%s' to %s without '::add-mask::', and GitHub does not mask it",
					analysis.display(command.text()),
					name,
					githubFile,
				))
			}
		}
	}

	return messages
}

// writtenGithubFile returns the GitHub file, e.g. GITHUB_OUTPUT, that the command writes to.
func writtenGithubFile(command *shellCommand) string {
	targets := command.stdoutTargets
	if command.name == "tee" {
		targets = append(targets, command.args...)
	}

	for _, target := range targets {
		for _, githubFile := range githubFiles {
			if strings.Contains(target, githubFile) {
				return githubFile
			}
		}
	}

	return ""
}

// checkCredentialsPrint finds commands that print credentials, e.g. 'aws ecr get-login-password', when their output
// goes to the log instead of a variable or another command.
func checkCredentialsPrint(analysis *runAnalysis) []string {
	messages := []string{}

	forEachPrintedCommand(analysis, func(command *shellCommand) {
		credentialsCommand := matchCredentialsCommand(
			append([]string{command.name}, command.args...),
		)
		if credentialsCommand != "" {
			messages = append(messages, fmt.Sprintf(
				"'%s' prints credentials, which GitHub does not mask; assign them to a variable or pipe them to "+
					"the command that needs them",
				analysis.display(command.text()),
			))
		}
	})

	return messages
}

// matchCredentialsCommand returns the credentials command that the words run, or an empty string.
func matchCredentialsCommand(words []string) string {
	if len(words) == 0 {
		return ""
	}

	for _, credentialsCommand := range credentialsCommands {
		if words[0] != credentialsCommand[0] {
			continue
		}

		matched := 1

		for _, word := range words[1:] {
			if matched < len(credentialsCommand) && word == credentialsCommand[matched] {
				matched++
			}
		}

		if matched == len(credentialsCommand) {
			return strings.Join(credentialsCommand, " ")
		}
	}

	return ""
}

// forEachPrintedCommand calls the function for every command whose output ends up in the log.
func forEachPrintedCommand(analysis *runAnalysis, function func(command *shellCommand)) {
	for _, pipeline := range analysis.pipelines {
		if pipeline.captured {
			continue
		}

		for index, command := range pipeline.commands {
			if printsToLog(pipeline, index) {
				function(command)
			}
		}
	}
}

// printsToLog checks whether the output of the command at the index ends up in the log: the commands after it
// only pass it through, and the last one does not redirect it to a file.
func printsToLog(pipeline *shellPipeline, index int) bool {
	if pipeline.captured {
		return false
	}

	for _, next := range pipeline.commands[index+1:] {
		_, isPassthrough := passthroughCommands[next.name]
		_, isTransform := transformCommands[next.name]

		if !isPassthrough && !isTransform {
			return false
		}
	}

	return !pipeline.commands[len(pipeline.commands)-1].stdoutRedirectedToFile()
}

func pipelineText(pipeline *shellPipeline) string {
	texts := make([]string, 0, len(pipeline.commands))
	for _, command := range pipeline.commands {
		texts = append(texts, command.text())
	}

	return strings.Join(texts, " | ")
}
