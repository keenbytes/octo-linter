package linter

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"octo-linter/internal/linter/glitch"
)

const (
	// FileModeOutputSarif sets the mode for the generated SARIF file. It is readable by others, as it is read by other
	// tools, often as another user, e.g. when octo-linter runs as root in a container.
	FileModeOutputSarif = 0o644

	sarifSchema  = "https://json.schemastore.org/sarif-2.1.0.json"
	sarifVersion = "2.1.0"
	toolURI      = "https://github.com/keenbytes/octo-linter"
	rulesDocsURI = toolURI + "/blob/main/docs/rules/"
)

// ruleDocs maps the first part of rule names, before '__', to the files with their documentation in docs/rules.
//
//nolint:gochecknoglobals
var ruleDocs = map[string]string{
	"dependencies":                       "dependencies.md",
	"filenames":                          "filenames.md",
	"naming_conventions":                 "naming_conventions.md",
	"referenced_variables_in_actions":    "referenced_variables.md",
	"referenced_variables_in_workflows":  "referenced_variables.md",
	"required_fields":                    "required_fields.md",
	"security":                           "security.md",
	"used_actions_in_action_steps":       "used_actions.md",
	"used_actions_in_workflow_job_steps": "used_actions.md",
	"workflow_runners":                   "workflow_runners.md",
}

// Sarif writes findings to a file in the SARIF 2.1.0 format, e.g. for GitHub code scanning.
type Sarif struct {
	// File is the path of the SARIF file to write.
	File string
	// DotGithubPath is the path of the linted directory, as given to the linter. Paths of files are made
	// relative to it.
	DotGithubPath string
	// PathPrefix is the path of the linted directory in the repository, usually '.github'. Code scanning needs
	// paths relative to the root of the repository.
	PathPrefix string
	// ToolVersion is the version of octo-linter.
	ToolVersion string
}

type sarifLog struct {
	Schema  string     `json:"$schema"`
	Version string     `json:"version"`
	Runs    []sarifRun `json:"runs"`
}

type sarifRun struct {
	Tool    sarifTool     `json:"tool"`
	Results []sarifResult `json:"results"`
}

type sarifTool struct {
	Driver sarifDriver `json:"driver"`
}

type sarifDriver struct {
	Name           string      `json:"name"`
	Version        string      `json:"version,omitempty"`
	InformationURI string      `json:"informationUri"`
	Rules          []sarifRule `json:"rules"`
}

type sarifRule struct {
	ID         string              `json:"id"`
	Name       string              `json:"name"`
	HelpURI    string              `json:"helpUri,omitempty"`
	Properties sarifRuleProperties `json:"properties"`
}

type sarifRuleProperties struct {
	Tags []string `json:"tags"`
}

type sarifResult struct {
	RuleID    string          `json:"ruleId"`
	RuleIndex int             `json:"ruleIndex"`
	Level     string          `json:"level"`
	Message   sarifMessage    `json:"message"`
	Locations []sarifLocation `json:"locations"`
}

type sarifMessage struct {
	Text string `json:"text"`
}

type sarifLocation struct {
	PhysicalLocation sarifPhysicalLocation `json:"physicalLocation"`
}

type sarifPhysicalLocation struct {
	ArtifactLocation sarifArtifactLocation `json:"artifactLocation"`
	Region           sarifRegion           `json:"region"`
}

type sarifArtifactLocation struct {
	URI string `json:"uri"`
}

type sarifRegion struct {
	StartLine int `json:"startLine"`
}

// Write writes the findings to the file. The file is written also without findings, so that code scanning
// closes the alerts that were fixed.
func (s *Sarif) Write(glitches []*glitch.Glitch) error {
	content, err := json.MarshalIndent(s.log(glitches), "", "  ")
	if err != nil {
		return fmt.Errorf("error encoding SARIF output: %w", err)
	}

	err = os.WriteFile(
		s.File,
		append(content, '\n'),
		FileModeOutputSarif,
	) // #nosec G306 -- readable by others, see FileModeOutputSarif
	if err != nil {
		return fmt.Errorf("error writing SARIF output: %w", err)
	}

	return nil
}

// log returns the SARIF log with the findings, sorted by file and line, and with the rules that reported them.
func (s *Sarif) log(glitches []*glitch.Glitch) sarifLog {
	sorted := sortedGlitches(glitches)

	ruleIDs := []string{}

	for _, finding := range sorted {
		if !slices.Contains(ruleIDs, finding.RuleName) {
			ruleIDs = append(ruleIDs, finding.RuleName)
		}
	}

	slices.Sort(ruleIDs)

	rules := make([]sarifRule, 0, len(ruleIDs))
	for _, ruleID := range ruleIDs {
		rules = append(rules, newSarifRule(ruleID))
	}

	results := make([]sarifResult, 0, len(sorted))

	for _, finding := range sorted {
		level := "warning"
		if finding.IsError {
			level = "error"
		}

		// Code scanning shows a finding on a line, so a finding about the whole file is shown on the first line.
		line := max(finding.Line, 1)

		results = append(results, sarifResult{
			RuleID:    finding.RuleName,
			RuleIndex: slices.Index(ruleIDs, finding.RuleName),
			Level:     level,
			Message:   sarifMessage{Text: finding.ErrText},
			Locations: []sarifLocation{{
				PhysicalLocation: sarifPhysicalLocation{
					ArtifactLocation: sarifArtifactLocation{
						URI: repositoryFilePath(s.DotGithubPath, s.PathPrefix, finding.Path),
					},
					Region: sarifRegion{StartLine: line},
				},
			}},
		})
	}

	return sarifLog{
		Schema:  sarifSchema,
		Version: sarifVersion,
		Runs: []sarifRun{{
			Tool: sarifTool{Driver: sarifDriver{
				Name:           "octo-linter",
				Version:        s.ToolVersion,
				InformationURI: toolURI,
				Rules:          rules,
			}},
			Results: results,
		}},
	}
}

// newSarifRule returns the description of a rule, with a link to the documentation of its group, and the group
// as a tag, e.g. 'security'.
func newSarifRule(ruleID string) sarifRule {
	group, _, _ := strings.Cut(ruleID, "__")

	helpURI := ""
	if docs, hasDocs := ruleDocs[group]; hasDocs {
		helpURI = rulesDocsURI + docs
	}

	return sarifRule{
		ID:         ruleID,
		Name:       ruleID,
		HelpURI:    helpURI,
		Properties: sarifRuleProperties{Tags: []string{group}},
	}
}

// sortedGlitches returns the findings without nils, sorted by file, line, rule and message.
func sortedGlitches(glitches []*glitch.Glitch) []*glitch.Glitch {
	sorted := slices.Clone(glitches)
	sorted = slices.DeleteFunc(sorted, func(g *glitch.Glitch) bool { return g == nil })

	slices.SortStableFunc(sorted, func(first, second *glitch.Glitch) int {
		return cmp.Or(
			cmp.Compare(first.Path, second.Path),
			cmp.Compare(first.Line, second.Line),
			cmp.Compare(first.RuleName, second.RuleName),
			cmp.Compare(first.ErrText, second.ErrText),
		)
	})

	return sorted
}

// repositoryFilePath returns the path of a file in the repository: its path relative to the linted directory,
// dotGithubPath, under the path of that directory in the repository, prefix. A file outside the linted directory
// keeps its path.
func repositoryFilePath(dotGithubPath, prefix, path string) string {
	relative, err := filepath.Rel(dotGithubPath, path)
	if err != nil || relative == ".." ||
		strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return filepath.ToSlash(path)
	}

	return filepath.ToSlash(filepath.Join(prefix, relative))
}
