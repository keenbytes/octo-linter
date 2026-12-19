package glitch

import (
	"strings"
	"testing"
)

func TestGitHubAnnotation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		glitch Glitch
		want   string
	}{
		{
			name: "error with line",
			glitch: Glitch{
				Type:     DotGithubFileTypeWorkflow,
				Name:     "build",
				Path:     "/dot-github/workflows/build.yml",
				RuleName: "workflow_runners__not_latest",
				ErrText:  "job 'main' should not use 'latest' in 'runs-on' field",
				IsError:  true,
				Line:     12,
			},
			want: "::error file=.github/workflows/build.yml,line=12,title=octo-linter%3A workflow_runners__not_latest::" +
				"job 'main' should not use 'latest' in 'runs-on' field",
		},
		{
			name: "warning without line",
			glitch: Glitch{
				Type:     DotGithubFileTypeWorkflow,
				Name:     "build",
				Path:     "/dot-github/workflows/build.yml",
				RuleName: "filenames__workflow_filename_extensions_allowed",
				ErrText:  "file extension must be one of: yml",
				IsError:  false,
			},
			want: "::warning file=.github/workflows/build.yml,title=octo-linter%3A " +
				"filenames__workflow_filename_extensions_allowed::file extension must be one of: yml",
		},
		{
			name: "escaping",
			glitch: Glitch{
				Type:     DotGithubFileTypeAction,
				Name:     "setup",
				Path:     "/dot-github/actions/setup/action.yml",
				RuleName: "rule",
				ErrText:  "100% wrong:\nsecond line\r",
				IsError:  true,
				Line:     3,
			},
			want: "::error file=.github/actions/setup/action.yml,line=3,title=octo-linter%3A rule::" +
				"100%25 wrong:%0Asecond line%0D",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			file := strings.Replace(test.glitch.Path, "/dot-github", ".github", 1)

			got := test.glitch.GitHubAnnotation(file)
			if got != test.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, test.want)
			}
		})
	}

	t.Run("comma and colon in file", func(t *testing.T) {
		t.Parallel()

		finding := Glitch{
			Type:     DotGithubFileTypeWorkflow,
			Name:     "a",
			Path:     "",
			RuleName: "rule",
			ErrText:  "text",
			IsError:  false,
		}

		got := finding.GitHubAnnotation("a,b:c.yml")
		if !strings.HasPrefix(got, "::warning file=a%2Cb%3Ac.yml,") {
			t.Errorf("file property not escaped: %s", got)
		}
	})
}

func TestListToMarkdownLine(t *testing.T) {
	t.Parallel()

	//nolint:exhaustruct_v5 // the Markdown summary does not use the path of a finding
	glitches := []*Glitch{
		{
			Type:     DotGithubFileTypeWorkflow,
			Name:     "build",
			RuleName: "rule",
			ErrText:  "with line",
			IsError:  true,
			Line:     7,
		},
		{
			Type:     DotGithubFileTypeAction,
			Name:     "setup",
			RuleName: "rule",
			ErrText:  "without line",
			IsError:  false,
		},
	}

	got := ListToMarkdown(glitches, 0)

	for _, want := range []string{"|w/build:7|🔴 with line *(rule)*|", "|a/setup|🟠 without line *(rule)*|"} {
		if !strings.Contains(got, want) {
			t.Errorf("markdown does not contain %q:\n%s", want, got)
		}
	}
}
