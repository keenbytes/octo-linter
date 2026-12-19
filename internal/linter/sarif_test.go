package linter

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"octo-linter/internal/linter/glitch"
)

func TestSarifWrite(t *testing.T) {
	t.Parallel()

	file := filepath.Join(t.TempDir(), "results.sarif")
	sarif := &Sarif{File: file, DotGithubPath: "/d", PathPrefix: ".github", ToolVersion: "1.2.3"}

	//nolint:exhaustruct_v5 // SARIF does not use the type and the name of a finding
	err := sarif.Write([]*glitch.Glitch{
		{
			Path:     "/d/workflows/b.yml",
			RuleName: "security__rule",
			ErrText:  "b",
			IsError:  true,
			Line:     4,
		},
		nil,
		{
			Path:     "/d/actions/a/action.yml",
			RuleName: "required_fields__action_requires",
			ErrText:  "a",
			IsError:  false,
		},
		{
			Path:     "/d/workflows/b.yml",
			RuleName: "security__rule",
			ErrText:  "b2",
			IsError:  false,
			Line:     2,
		},
		{Path: "/d/workflows/b.yml", RuleName: "unknown", ErrText: "c", IsError: true, Line: 9},
	})
	if err != nil {
		t.Fatal(err)
	}

	content, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}

	var log sarifLog

	err = json.Unmarshal(content, &log)
	if err != nil {
		t.Fatalf("the SARIF file is not valid JSON: %s", err.Error())
	}

	if log.Version != "2.1.0" || len(log.Runs) != 1 {
		t.Fatalf("unexpected SARIF log: version %s, %d runs", log.Version, len(log.Runs))
	}

	driver := log.Runs[0].Tool.Driver
	if driver.Name != "octo-linter" || driver.Version != "1.2.3" {
		t.Errorf("unexpected tool: %s %s", driver.Name, driver.Version)
	}

	wantRules := []string{"required_fields__action_requires", "security__rule", "unknown"}
	if len(driver.Rules) != len(wantRules) {
		t.Fatalf("got %d rules, want %d", len(driver.Rules), len(wantRules))
	}

	for i, rule := range driver.Rules {
		if rule.ID != wantRules[i] {
			t.Errorf("rule %d is %s, want %s", i, rule.ID, wantRules[i])
		}
	}

	if driver.Rules[1].HelpURI != "https://github.com/keenbytes/octo-linter/blob/main/docs/rules/security.md" ||
		driver.Rules[1].Properties.Tags[0] != "security" {
		t.Errorf("unexpected rule description: %+v", driver.Rules[1])
	}

	if driver.Rules[2].HelpURI != "" {
		t.Errorf(
			"a rule without documentation should have no help URI, got %s",
			driver.Rules[2].HelpURI,
		)
	}

	type want struct {
		uri, rule, level, text string
		line, ruleIndex        int
	}

	wantResults := []want{
		{".github/actions/a/action.yml", "required_fields__action_requires", "warning", "a", 1, 0},
		{".github/workflows/b.yml", "security__rule", "warning", "b2", 2, 1},
		{".github/workflows/b.yml", "security__rule", "error", "b", 4, 1},
		{".github/workflows/b.yml", "unknown", "error", "c", 9, 2},
	}

	results := log.Runs[0].Results
	if len(results) != len(wantResults) {
		t.Fatalf("got %d results, want %d", len(results), len(wantResults))
	}

	for i, result := range results {
		location := result.Locations[0].PhysicalLocation

		got := want{
			uri:       location.ArtifactLocation.URI,
			rule:      result.RuleID,
			level:     result.Level,
			text:      result.Message.Text,
			line:      location.Region.StartLine,
			ruleIndex: result.RuleIndex,
		}
		if got != wantResults[i] {
			t.Errorf("result %d is %+v, want %+v", i, got, wantResults[i])
		}
	}
}

func TestSarifWriteWithoutFindings(t *testing.T) {
	t.Parallel()

	file := filepath.Join(t.TempDir(), "results.sarif")
	sarif := &Sarif{File: file, DotGithubPath: "/d", PathPrefix: ".github", ToolVersion: ""}

	err := sarif.Write(nil)
	if err != nil {
		t.Fatal(err)
	}

	content, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}

	// Code scanning needs the lists, also when empty, to close the alerts that were fixed.
	var raw map[string]any

	err = json.Unmarshal(content, &raw)
	if err != nil {
		t.Fatal(err)
	}

	run := raw["runs"].([]any)[0].(map[string]any) //nolint:forcetypeassert // checked by the test

	if results, isList := run["results"].([]any); !isList || len(results) != 0 {
		t.Errorf("results should be an empty list, got %v", run["results"])
	}

	driver := run["tool"].(map[string]any)["driver"].(map[string]any) //nolint:forcetypeassert // checked by the test
	if rules, isList := driver["rules"].([]any); !isList || len(rules) != 0 {
		t.Errorf("rules should be an empty list, got %v", driver["rules"])
	}

	if _, hasVersion := driver["version"]; hasVersion {
		t.Error("an empty version should be left out")
	}
}

func TestSarifWriteError(t *testing.T) {
	t.Parallel()

	sarif := &Sarif{
		File:          filepath.Join(t.TempDir(), "missing", "results.sarif"),
		DotGithubPath: "/d",
		PathPrefix:    ".github",
		ToolVersion:   "",
	}

	if sarif.Write(nil) == nil {
		t.Error("writing to a missing directory should return an error")
	}
}
