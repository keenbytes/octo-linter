package linter

import (
	"bytes"
	"testing"

	"octo-linter/internal/linter/glitch"
)

func TestAnnotationsFilePath(t *testing.T) {
	t.Parallel()

	annotations := &Annotations{Writer: nil, DotGithubPath: "/dot-github", PathPrefix: ".github"}

	tests := map[string]string{
		"/dot-github/workflows/build.yml":      ".github/workflows/build.yml",
		"/dot-github/actions/setup/action.yml": ".github/actions/setup/action.yml",
		"/elsewhere/workflows/build.yml":       "/elsewhere/workflows/build.yml",
	}

	for path, want := range tests {
		if got := annotations.FilePath(path); got != want {
			t.Errorf("FilePath(%s) = %s, want %s", path, got, want)
		}
	}

	relative := &Annotations{Writer: nil, DotGithubPath: ".github", PathPrefix: ".github"}
	if got := relative.FilePath(
		".github/workflows/build.yml",
	); got != ".github/workflows/build.yml" {
		t.Errorf("FilePath with relative path = %s", got)
	}

	nested := &Annotations{Writer: nil, DotGithubPath: "sub/.github", PathPrefix: "sub/.github"}
	if got := nested.FilePath(
		"sub/.github/workflows/build.yml",
	); got != "sub/.github/workflows/build.yml" {
		t.Errorf("FilePath with nested path = %s", got)
	}
}

func TestAnnotationsWriteSorted(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer

	annotations := &Annotations{Writer: &buf, DotGithubPath: "/d", PathPrefix: ".github"}

	//nolint:exhaustruct_v5 // annotations do not use the type and the name of a finding
	err := annotations.Write([]*glitch.Glitch{
		{Path: "/d/workflows/b.yml", RuleName: "r", ErrText: "b", IsError: true, Line: 1},
		nil,
		{Path: "/d/workflows/a.yml", RuleName: "r", ErrText: "a2", IsError: false, Line: 9},
		{Path: "/d/workflows/a.yml", RuleName: "r", ErrText: "a1", IsError: true, Line: 2},
	})
	if err != nil {
		t.Fatal(err)
	}

	want := "::error file=.github/workflows/a.yml,line=2,title=octo-linter%3A r::a1\n" +
		"::warning file=.github/workflows/a.yml,line=9,title=octo-linter%3A r::a2\n" +
		"::error file=.github/workflows/b.yml,line=1,title=octo-linter%3A r::b\n"

	if buf.String() != want {
		t.Errorf("got:\n%s\nwant:\n%s", buf.String(), want)
	}
}
