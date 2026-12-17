package security

import (
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"
)

//nolint:gochecknoglobals
var (
	// regexpSensitiveName matches names of variables and inputs that hold secrets.
	regexpSensitiveName = regexp.MustCompile(
		`(?i)(TOKEN|SECRET|PASSWORD|PASSWD|PASSPHRASE|API[_-]?KEY|PRIVATE[_-]?KEY|CREDENTIAL)`,
	)
	regexpExpression       = regexp.MustCompile(`\$\{\{\s*(.*?)\s*\}\}`)
	regexpExpressionHolder = regexp.MustCompile(`__GHEXPR([0-9]+)__`)
	regexpSecretsContext   = regexp.MustCompile(`(?i)\bsecrets\s*[.\[]|\bgithub\.token\b`)
	regexpInputsContext    = regexp.MustCompile(
		`(?i)\binputs\.([A-Za-z0-9_-]+)|\binputs\[\s*'([^']+)'\s*\]`,
	)
	regexpRegisteredSecret = regexp.MustCompile(
		`(?i)^(secrets\.[A-Za-z0-9_]+|secrets\[\s*'[^']+'\s*\]|github\.token)$`,
	)
	regexpRegisteredInput = regexp.MustCompile(
		`(?i)^inputs\.([A-Za-z0-9_-]+)$|^inputs\[\s*'([^']+)'\s*\]$`,
	)
	regexpVariableReference  = regexp.MustCompile(`\$\{?([A-Za-z_][A-Za-z0-9_]*)`)
	regexpSecretVarOperation = regexp.MustCompile(
		`\$\{([A-Za-z_][A-Za-z0-9_]*)(:[^-=?+]|#|%|/|\^|,|@)`,
	)

	// shScriptShells are shells whose scripts are parsed. Scripts for other shells, e.g. pwsh or python,
	// are only checked for secrets put straight into them.
	shScriptShells = map[string]struct{}{
		"":     {},
		"bash": {},
		"sh":   {},
		"zsh":  {},
		"dash": {},
		"ksh":  {},
	}
)

// secretKind tells whether a value is a secret that GitHub masks in logs.
type secretKind int

const (
	secretNone secretKind = iota
	// secretRegistered is a secret as it is, e.g. '${{ secrets.TOKEN }}'. GitHub masks it in logs.
	secretRegistered
	// secretDerived is a value made from a secret or obtained at runtime, e.g. '${{ fromJSON(secrets.X).y }}' or
	// a token from a command. GitHub does not mask it.
	secretDerived
)

// runAnalysis is the result of analysing a 'run' step.
type runAnalysis struct {
	run   string
	shell string
	// isShScript is true when the script is for a sh-compatible shell and was parsed into pipelines.
	isShScript bool
	pipelines  []*shellPipeline
	// expressions are the '${{ }}' expressions in the script, by their placeholder number.
	expressions []string
	// secretVars are environment and script variables that hold secrets.
	secretVars map[string]secretKind
	// sensitiveInputs are names of inputs holding secrets.
	sensitiveInputs map[string]struct{}
	// maskedVars are variables passed to '::add-mask::' in the script.
	maskedVars map[string]struct{}
	// sensitive is true when the step has access to a secret.
	sensitive bool
}

// analyseRun analyses a 'run' step. env are the environment variables in the step's scope, from the outermost
// (workflow) to the innermost (step). inputs are names of the inputs of the action or workflow.
func analyseRun(run, shell string, env []map[string]string, inputs []string) *runAnalysis {
	analysis := &runAnalysis{
		run:             run,
		shell:           shell,
		isShScript:      isShScriptShell(shell),
		pipelines:       nil,
		expressions:     nil,
		secretVars:      map[string]secretKind{},
		sensitiveInputs: map[string]struct{}{},
		maskedVars:      map[string]struct{}{},
		sensitive:       false,
	}

	for _, input := range inputs {
		if regexpSensitiveName.MatchString(input) {
			analysis.sensitiveInputs[input] = struct{}{}
		}
	}

	for _, envMap := range env {
		for name, value := range envMap {
			kind := analysis.envValueKind(name, value)
			if kind == secretNone {
				delete(analysis.secretVars, name)
			} else {
				analysis.secretVars[name] = kind
			}
		}
	}

	script := regexpExpression.ReplaceAllStringFunc(run, func(expression string) string {
		content := regexpExpression.FindStringSubmatch(expression)[1]
		analysis.expressions = append(analysis.expressions, content)

		return fmt.Sprintf("__GHEXPR%d__", len(analysis.expressions)-1)
	})

	hasSecretExpression := false

	for _, expression := range analysis.expressions {
		if analysis.isSecretExpression(expression) {
			hasSecretExpression = true
		}
	}

	if analysis.isShScript {
		analysis.pipelines = parseShellScript(script)
		analysis.findScriptSecretVars()
		analysis.findMaskedVars(script)
	}

	analysis.sensitive = hasSecretExpression || len(analysis.secretVars) > 0

	return analysis
}

func isShScriptShell(shell string) bool {
	fields := strings.Fields(shell)
	if len(fields) == 0 {
		return true
	}

	_, isSh := shScriptShells[path.Base(fields[0])]

	return isSh
}

// isSecretExpression checks whether a '${{ }}' expression gives access to a secret.
func (a *runAnalysis) isSecretExpression(expression string) bool {
	if regexpSecretsContext.MatchString(expression) {
		return true
	}

	for _, match := range regexpInputsContext.FindAllStringSubmatch(expression, -1) {
		if a.isSensitiveInput(match[1] + match[2]) {
			return true
		}
	}

	return false
}

func (a *runAnalysis) isSensitiveInput(name string) bool {
	_, isSensitive := a.sensitiveInputs[name]

	return isSensitive
}

// expressionKind returns what a '${{ }}' expression gives access to.
func (a *runAnalysis) expressionKind(expression string) secretKind {
	if !a.isSecretExpression(expression) {
		return secretNone
	}

	if regexpRegisteredSecret.MatchString(expression) {
		return secretRegistered
	}

	input := regexpRegisteredInput.FindStringSubmatch(expression)
	if input != nil && a.isSensitiveInput(input[1]+input[2]) {
		// An input holding a secret is usually passed a secret as it is, which GitHub masks.
		return secretRegistered
	}

	return secretDerived
}

// envValueKind returns what an environment variable holds.
func (a *runAnalysis) envValueKind(name, value string) secretKind {
	value = strings.TrimSpace(value)

	expressions := regexpExpression.FindAllStringSubmatch(value, -1)
	if len(expressions) == 1 && expressions[0][0] == value {
		kind := a.expressionKind(expressions[0][1])
		if kind != secretNone {
			return kind
		}
	} else {
		for _, expression := range expressions {
			if a.isSecretExpression(expression[1]) {
				return secretDerived
			}
		}
	}

	if regexpSensitiveName.MatchString(name) {
		// The value does not come from a secret, e.g. it is a step output, so GitHub does not mask it.
		return secretDerived
	}

	return secretNone
}

// findScriptSecretVars finds variables assigned in the script that hold secrets.
func (a *runAnalysis) findScriptSecretVars() {
	for changed := true; changed; {
		changed = false

		for _, pipeline := range a.pipelines {
			for _, command := range pipeline.commands {
				for name, value := range command.assignments {
					if _, isSecret := a.secretVars[name]; isSecret {
						continue
					}

					if regexpSensitiveName.MatchString(name) || a.referencesSecret(value) ||
						matchCredentialsCommand(strings.Fields(value)) != "" {
						a.secretVars[name] = secretDerived
						changed = true
					}
				}
			}
		}
	}
}

// findMaskedVars finds variables passed to '::add-mask::'.
func (a *runAnalysis) findMaskedVars(script string) {
	for line := range strings.SplitSeq(script, "\n") {
		if !strings.Contains(line, "::add-mask::") {
			continue
		}

		for _, reference := range regexpVariableReference.FindAllStringSubmatch(line, -1) {
			a.maskedVars[reference[1]] = struct{}{}
		}
	}
}

// referencedSecrets returns the secret variables and the secret expressions referenced in the text, with their kind.
func (a *runAnalysis) referencedSecrets(text string) map[string]secretKind {
	secrets := map[string]secretKind{}

	for _, reference := range regexpVariableReference.FindAllStringSubmatch(text, -1) {
		if kind, isSecret := a.secretVars[reference[1]]; isSecret {
			secrets["$"+reference[1]] = kind
		}
	}

	for _, holder := range regexpExpressionHolder.FindAllStringSubmatch(text, -1) {
		expression := a.expression(holder[1])
		if kind := a.expressionKind(expression); kind != secretNone {
			secrets["${{ "+expression+" }}"] = kind
		}
	}

	return secrets
}

func (a *runAnalysis) referencesSecret(text string) bool {
	return len(a.referencedSecrets(text)) > 0
}

// operatesOnSecretVar checks whether the text uses a parameter expansion that changes a secret variable,
// e.g. '${TOKEN:0:4}'. Expansions with a default value, e.g. '${TOKEN:-}', do not change it.
func (a *runAnalysis) operatesOnSecretVar(text string) bool {
	for _, match := range regexpSecretVarOperation.FindAllStringSubmatch(text, -1) {
		if _, isSecret := a.secretVars[match[1]]; isSecret {
			return true
		}
	}

	return false
}

func (a *runAnalysis) expression(holderNumber string) string {
	index, err := strconv.Atoi(holderNumber)
	if err != nil || index < 0 || index >= len(a.expressions) {
		return ""
	}

	return a.expressions[index]
}

// display returns a command as text for a message, with the '${{ }}' expressions put back.
func (a *runAnalysis) display(text string) string {
	const maxLength = 80

	text = regexpExpressionHolder.ReplaceAllStringFunc(text, func(holder string) string {
		return "${{ " + a.expression(regexpExpressionHolder.FindStringSubmatch(holder)[1]) + " }}"
	})

	if len(text) > maxLength {
		text = text[:maxLength-3] + "..."
	}

	return text
}
