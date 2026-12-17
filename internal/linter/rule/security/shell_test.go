package security

import (
	"reflect"
	"testing"
)

// commandSummary is a command reduced to the fields checked in tests.
type commandSummary struct {
	name     string
	args     []string
	captured bool
}

func summarise(pipelines []*shellPipeline) [][]commandSummary {
	summary := make([][]commandSummary, 0, len(pipelines))

	for _, pipeline := range pipelines {
		commands := []commandSummary{}

		for _, command := range pipeline.commands {
			args := command.args
			if args == nil {
				args = []string{}
			}

			commands = append(commands, commandSummary{command.name, args, command.captured})
		}

		summary = append(summary, commands)
	}

	return summary
}

//nolint:funlen
func TestParseShellScript(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		script   string
		expected [][]commandSummary
	}{
		{
			"separators and pipes",
			"env | sort; echo a && echo b || echo c",
			[][]commandSummary{
				{{"env", []string{}, false}, {"sort", []string{}, false}},
				{{"echo", []string{"a"}, false}},
				{{"echo", []string{"b"}, false}},
				{{"echo", []string{"c"}, false}},
			},
		},
		{
			"quotes keep separators",
			`echo "a | b; c" 'd && e'`,
			[][]commandSummary{{{"echo", []string{"a | b; c", "d && e"}, false}}},
		},
		{
			"comments",
			"# env\necho a # env\necho '#not a comment'",
			[][]commandSummary{
				{{"echo", []string{"a"}, false}},
				{{"echo", []string{"#not a comment"}, false}},
			},
		},
		{
			"line continuation",
			"aws ecr \\\n  get-login-password",
			[][]commandSummary{{{"aws", []string{"ecr", "get-login-password"}, false}}},
		},
		{
			"heredoc body is skipped",
			"cat <<EOF > file\nenv\nset -x\nEOF\necho done",
			[][]commandSummary{
				{{"cat", []string{}, false}},
				{{"echo", []string{"done"}, false}},
			},
		},
		{
			"heredoc with stripped tabs and quoted delimiter",
			"cat <<-'END'\n\tenv\n\tEND\necho done",
			[][]commandSummary{
				{{"cat", []string{}, false}},
				{{"echo", []string{"done"}, false}},
			},
		},
		{
			"here-string is not a heredoc",
			`base64 <<< "$TOKEN"` + "\nenv",
			[][]commandSummary{
				{{"base64", []string{}, false}},
				{{"env", []string{}, false}},
			},
		},
		{
			"command substitution is captured",
			`TOKEN=$(aws ecr get-login-password | tr -d '\n')`,
			[][]commandSummary{
				{
					{"aws", []string{"ecr", "get-login-password"}, true},
					{"tr", []string{"-d", "\\n"}, true},
				},
				{{"", []string{}, false}},
			},
		},
		{
			"backticks are captured",
			"X=`printenv`",
			[][]commandSummary{
				{{"printenv", []string{}, true}},
				{{"", []string{}, false}},
			},
		},
		{
			"keywords, sudo and assignments are skipped",
			"if sudo -E FOO=bar env; then echo a; fi",
			[][]commandSummary{
				{{"env", []string{}, false}},
				{{"echo", []string{"a"}, false}},
			},
		},
		{
			"redirections are not arguments",
			`echo "a=$A" >> "$GITHUB_OUTPUT" 2>&1`,
			[][]commandSummary{{{"echo", []string{"a=$A"}, false}}},
		},
		{
			"background and stderr duplication",
			"./server & sleep 1 &>/dev/null",
			[][]commandSummary{
				{{"server", []string{}, false}},
				{{"sleep", []string{"1"}, false}},
			},
		},
	}

	for _, test := range tests {
		got := summarise(parseShellScript(test.script))
		if !reflect.DeepEqual(got, test.expected) {
			t.Errorf("parseShellScript (%s):\n got: %v\nwant: %v", test.name, got, test.expected)
		}
	}
}

func TestShellCommandDetails(t *testing.T) {
	t.Parallel()

	pipelines := parseShellScript(
		"export TOKEN=$(./get.sh) OTHER=1\n" +
			"echo \"t=$TOKEN\" >> \"$GITHUB_OUTPUT\" 2>/dev/null\n" +
			"echo a >&2\n" +
			"cat <<EOF >> \"$GITHUB_ENV\"\nT=$TOKEN\nEOF\n",
	)

	const expectedPipelines = 5 // './get.sh' captured, 'export', 'echo' to GITHUB_OUTPUT, 'echo' to stderr, 'cat'
	if len(pipelines) != expectedPipelines {
		t.Fatalf(
			"expected %d pipelines, got %d: %v",
			expectedPipelines,
			len(pipelines),
			summarise(pipelines),
		)
	}

	exportCommand := pipelines[1].commands[0]
	if exportCommand.assignments["TOKEN"] != "$(./get.sh)" ||
		exportCommand.assignments["OTHER"] != "1" {
		t.Errorf("export assignments are wrong: %v", exportCommand.assignments)
	}

	echoOutput := pipelines[2].commands[0]
	if !reflect.DeepEqual(echoOutput.stdoutTargets, []string{"$GITHUB_OUTPUT"}) {
		t.Errorf("stdout targets should be only GITHUB_OUTPUT, got: %v", echoOutput.stdoutTargets)
	}

	if !echoOutput.stdoutRedirectedToFile() {
		t.Errorf("output redirected to GITHUB_OUTPUT should be treated as written to a file")
	}

	if pipelines[3].commands[0].stdoutRedirectedToFile() {
		t.Errorf("output redirected to stderr still ends up in the log")
	}

	if pipelines[4].commands[0].heredoc != "T=$TOKEN\n" {
		t.Errorf(
			"heredoc body should be attached to 'cat', got: %q",
			pipelines[4].commands[0].heredoc,
		)
	}
}
