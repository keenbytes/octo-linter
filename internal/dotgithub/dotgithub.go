// Package dotgithub reads the contents of a .github directory, parsing all actions and workflows into structured data.
package dotgithub

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"octo-linter/internal/action"
	"octo-linter/internal/workflow"
)

// DotGithub represents contents of .github directory.
type DotGithub struct {
	Actions         map[string]*action.Action
	ExternalActions map[string]*action.Action
	Workflows       map[string]*workflow.Workflow
	Vars            map[string]bool
	Secrets         map[string]bool
}

// builtInSecret is the secret that GitHub gives to every workflow run, so it is never in the list of secrets of a
// repository.
const builtInSecret = "GITHUB_TOKEN" // #nosec G101 -- the name of a secret, and not its value

const (
	// NumExternalActionPathParts defines the number of segments in a 'uses' path split by '/'.
	NumExternalActionPathParts = 3
	// NumExternalActionPathPartsNoSubdir defines the number of segments in a 'uses' path split by '/' when the action
	// is not in a subdirectory.
	NumExternalActionPathPartsNoSubdir = 2
	// MaxExternalActionBodyBytes is the maximum number of bytes read from an external action response body.
	MaxExternalActionBodyBytes = 1 << 20 // 1 MiB
	// ExternalActionHTTPTimeout is the timeout for each HTTP request when downloading an external action.
	ExternalActionHTTPTimeout = 30 * time.Second
)

var (
	errExternalActionNotFound  = errors.New("external action was not found")
	errActionHTTPRequestDo     = errors.New("error doing http request for action yaml")
	errActionHTTPRequestCreate = errors.New("error creating http request for action yaml")
)

var (
	filenameRegex        = regexp.MustCompile(`\.y[a]{0,1}ml$`)
	regexpExternalAction = regexp.MustCompile(
		`^[a-zA-Z0-9\-\_]+\/[a-zA-Z0-9\-\_]+(\/[a-zA-Z0-9\-\_]+){0,1}@[a-zA-Z0-9\.\-\_]+$`,
	)
)

//nolint:exhaustruct_v5,gochecknoglobals
var httpClient = &http.Client{Timeout: ExternalActionHTTPTimeout}

func errCreatingHTTPRequestForAction(err error) error {
	return fmt.Errorf("%w: %s", errActionHTTPRequestCreate, err.Error())
}

func errDoingHTTPRequestForAction(err error) error {
	return fmt.Errorf("%w: %s", errActionHTTPRequestDo, err.Error())
}

// ReadDir scans the given directory and parses all GitHub Actions workflow and action YAML files into the struct.
func (d *DotGithub) ReadDir(
	ctx context.Context,
	path string,
	overridePaths map[string]string,
	overrideOutputs map[string][]*regexp.Regexp,
) error {
	d.Actions = make(map[string]*action.Action)
	d.Workflows = make(map[string]*workflow.Workflow)
	d.ExternalActions = make(map[string]*action.Action)

	err := d.getActionsFromDir(path, overridePaths, overrideOutputs)
	if err != nil {
		return fmt.Errorf("error getting actions from dir %s: %w", path, err)
	}

	err = d.getWorkflowsFromDir(path)
	if err != nil {
		return fmt.Errorf("error getting workflows from dir %s: %w", path, err)
	}

	err = d.processActions(ctx, overrideOutputs)
	if err != nil {
		return fmt.Errorf("error processing struct actions: %w", err)
	}

	err = d.processWorkflows(ctx, overrideOutputs)
	if err != nil {
		return fmt.Errorf("error processing struct workflows: %w", err)
	}

	return nil
}

// ReadVars reads a file with GitHub Actions variables, parsing each line into the struct as a variable.
func (d *DotGithub) ReadVars(path string) error {
	if path == "" {
		return nil
	}

	d.Vars = make(map[string]bool)

	slog.Debug(
		"reading file with list of possible variable names...",
		slog.String("path", path),
	)

	b, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return fmt.Errorf("error reading vars file %s: %w", path, err)
	}

	lines := strings.FieldsSeq(string(b))
	for variable := range lines {
		d.Vars[strings.ToUpper(variable)] = true
	}

	return nil
}

// ReadSecrets reads a file with GitHub Actions secrets, parsing each line into the struct as a secret.
func (d *DotGithub) ReadSecrets(path string) error {
	if path == "" {
		return nil
	}

	d.Secrets = make(map[string]bool)

	slog.Debug(
		"reading file with list of possible secret names...",
		slog.String("path", path),
	)

	b, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return fmt.Errorf("error reading secrets file %s: %w", path, err)
	}

	lines := strings.FieldsSeq(string(b))
	for secret := range lines {
		d.Secrets[strings.ToUpper(secret)] = true
	}

	return nil
}

// GetAction returns an Action by its name.
func (d *DotGithub) GetAction(name string) *action.Action {
	return d.Actions[name]
}

// GetExternalAction returns an Action that is defined outside the current repository, by name.
func (d *DotGithub) GetExternalAction(name string) *action.Action {
	return d.ExternalActions[name]
}

// DownloadExternalAction downloads a GitHub Action from its “uses” path (e.g., "actions/checkout@v4").
func (d *DotGithub) DownloadExternalAction(
	ctx context.Context,
	path string,
	overrideOutputs map[string][]*regexp.Regexp,
) error {
	if d.ExternalActions[path] != nil {
		return nil
	}

	repoVersion := strings.Split(path, "@")
	if len(repoVersion) < 2 {
		return fmt.Errorf("invalid external action path format: %s", path)
	}

	ownerRepoDir := strings.SplitN(repoVersion[0], "/", NumExternalActionPathParts)
	if len(ownerRepoDir) < 2 {
		return fmt.Errorf("invalid owner/repo format in path: %s", path)
	}

	directory := ""
	if len(ownerRepoDir) > NumExternalActionPathPartsNoSubdir {
		directory = "/" + ownerRepoDir[2]
	}

	actionURLPrefix := fmt.Sprintf(
		"https://raw.githubusercontent.com/%s/%s/%s%s",
		ownerRepoDir[0],
		ownerRepoDir[1],
		repoVersion[1],
		directory,
	)

	resp, err := d.getActionHTTPResponse(ctx, actionURLPrefix)
	if err != nil {
		return fmt.Errorf("error getting response from http request to action: %w", err)
	}

	defer func() {
		err := resp.Body.Close()
		if err != nil {
			slog.Error(
				"error closing response body",
				slog.String("err", err.Error()),
			)
		}
	}()

	lr := &io.LimitedReader{R: resp.Body, N: MaxExternalActionBodyBytes}

	b, err := io.ReadAll(lr)
	if err != nil {
		return fmt.Errorf("error reading action body for %s: %w", path, err)
	}

	if lr.N == 0 {
		return fmt.Errorf(
			"action body for %s exceeds maximum size of %d bytes",
			path,
			MaxExternalActionBodyBytes,
		)
	}

	//nolint:exhaustruct_v5
	actionInstance := &action.Action{
		Path:    path,
		DirName: "",
		Raw:     b,
	}

	if len(overrideOutputs) > 0 {
		regExps, ok := overrideOutputs[path]
		if ok {
			actionInstance.DynamicOutputs = regExps
		}
	}

	err = actionInstance.Unmarshal(true)
	if err != nil {
		return fmt.Errorf("error unmarshaling external action: %w", err)
	}

	d.ExternalActions[path] = actionInstance

	return nil
}

// IsVarExist checks whether the variable has been loaded from the variables file. Names are compared ignoring
// case, as GitHub does.
func (d *DotGithub) IsVarExist(name string) bool {
	_, ok := d.Vars[strings.ToUpper(name)]

	return ok
}

// IsSecretExist checks whether the secret has been loaded from the secrets file, or is GITHUB_TOKEN, which GitHub
// gives to every workflow run. Names are compared ignoring case, as GitHub does.
func (d *DotGithub) IsSecretExist(name string) bool {
	name = strings.ToUpper(name)
	if name == builtInSecret {
		return true
	}

	_, ok := d.Secrets[name]

	return ok
}

func (d *DotGithub) getActionsFromDir(
	path string,
	overridePaths map[string]string,
	overrideOutputs map[string][]*regexp.Regexp,
) error {
	dirActions := filepath.Join(path, "actions")

	entries, err := os.ReadDir(dirActions)
	if err != nil {
		if !os.IsNotExist(err) {
			return fmt.Errorf("error reading actions directory: %w", err)
		}
	}

	for _, entry := range entries {
		dirAction := filepath.Join(dirActions, entry.Name())

		ymlAction, err := getActionYAMLFromPath(dirAction)
		if err != nil {
			return err
		}

		if ymlAction == "" {
			continue
		}

		//nolint:exhaustruct_v5
		actionInstance := &action.Action{
			Path:    ymlAction,
			DirName: entry.Name(),
		}

		if len(overrideOutputs) > 0 {
			regExps, ok := overrideOutputs[entry.Name()]
			if ok {
				actionInstance.DynamicOutputs = regExps
			}
		}

		d.Actions[entry.Name()] = actionInstance
	}

	if len(overridePaths) == 0 {
		return nil
	}

	if d.ExternalActions == nil {
		d.ExternalActions = map[string]*action.Action{}
	}

	for actionPath, localPath := range overridePaths {
		ymlAction, err := getActionYAMLFromPath(localPath)
		if err != nil {
			return err
		}

		if ymlAction == "" {
			continue
		}

		//nolint:exhaustruct_v5
		actionInstance := &action.Action{
			Path:    ymlAction,
			DirName: "",
		}

		if len(overrideOutputs) > 0 {
			regExps, ok := overrideOutputs[actionPath]
			if ok {
				actionInstance.DynamicOutputs = regExps
			}
		}

		d.ExternalActions[actionPath] = actionInstance

		if err := actionInstance.Unmarshal(false); err != nil {
			return fmt.Errorf("error unmarshaling overridden action %s: %w", actionPath, err)
		}
	}

	return nil
}

func (d *DotGithub) getWorkflowsFromDir(path string) error {
	dirWorkflows := filepath.Join(path, "workflows")

	entries, err := os.ReadDir(dirWorkflows)
	if err != nil {
		return fmt.Errorf("error reading workflows directory %s: %w", dirWorkflows, err)
	}

	if len(entries) == 0 {
		return nil
	}

	for _, entry := range entries {
		m := filenameRegex.MatchString(entry.Name())
		if !m {
			continue
		}

		ymlWorkflow := filepath.Join(dirWorkflows, entry.Name())

		fileInfo, err := os.Stat(ymlWorkflow)
		if err != nil {
			return fmt.Errorf("error getting os.Stat on %s: %w", ymlWorkflow, err)
		}

		if !fileInfo.Mode().IsRegular() {
			continue
		}

		//nolint:exhaustruct_v5
		d.Workflows[entry.Name()] = &workflow.Workflow{
			Path: ymlWorkflow,
		}
	}

	return nil
}

func (d *DotGithub) processActions(
	ctx context.Context,
	overrideOutputs map[string][]*regexp.Regexp,
) error {
	if len(d.Actions) == 0 {
		return nil
	}

	// download all external actions used in actions' steps
	for _, action := range d.Actions {
		err := action.Unmarshal(false)
		if err != nil {
			return fmt.Errorf("error unmarshaling action: %w", err)
		}

		if action.Runs == nil || len(action.Runs.Steps) == 0 {
			continue
		}

		for stepIdx, step := range action.Runs.Steps {
			if step == nil {
				continue
			}

			if !regexpExternalAction.MatchString(step.Uses) {
				continue
			}

			err := d.DownloadExternalAction(ctx, step.Uses, overrideOutputs)
			if err != nil {
				slog.Error(
					"error downloading external action",
					slog.String("action", action.DirName),
					slog.Int("step", stepIdx),
					slog.String("uses", step.Uses),
					slog.String("err", err.Error()),
				)
			}
		}
	}

	return nil
}

func (d *DotGithub) processWorkflows(
	ctx context.Context,
	overrideOutputs map[string][]*regexp.Regexp,
) error {
	if len(d.Workflows) == 0 {
		return nil
	}

	// download all external actions used in actions' steps
	for _, workflow := range d.Workflows {
		err := workflow.Unmarshal(false)
		if err != nil {
			return fmt.Errorf("error unmarshaling workflow: %w", err)
		}

		if len(workflow.Jobs) == 0 {
			continue
		}

		for _, job := range workflow.Jobs {
			if job == nil {
				continue
			}

			if len(job.Steps) == 0 {
				continue
			}

			for stepIdx, step := range job.Steps {
				if !regexpExternalAction.MatchString(step.Uses) {
					continue
				}

				err := d.DownloadExternalAction(ctx, step.Uses, overrideOutputs)
				if err != nil {
					slog.Error(
						"error downloading external action",
						slog.String("workflow", workflow.FileName),
						slog.Int("step", stepIdx),
						slog.String("uses", step.Uses),
						slog.String("err", err.Error()),
					)
				}
			}
		}
	}

	return nil
}

func (d *DotGithub) getActionHTTPResponse(
	ctx context.Context,
	urlPrefix string,
) (*http.Response, error) {
	urlYML := urlPrefix + "/action.yml"
	slog.Debug(
		"downloading external action yaml",
		slog.String("url", urlYML),
	)

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		urlYML,
		strings.NewReader(""),
	)
	if err != nil {
		return nil, errCreatingHTTPRequestForAction(err)
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, errDoingHTTPRequestForAction(err)
	}

	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()

		urlYAML := urlPrefix + "/action.yaml"
		slog.Debug(
			"downloading external action yaml",
			slog.String("url", urlYAML),
		)

		req, err = http.NewRequestWithContext(
			ctx,
			http.MethodGet,
			urlYAML,
			strings.NewReader(""),
		)
		if err != nil {
			return nil, errCreatingHTTPRequestForAction(err)
		}

		resp, err = httpClient.Do(req)
		if err != nil {
			return nil, errDoingHTTPRequestForAction(err)
		}

		if resp.StatusCode != http.StatusOK {
			return nil, errExternalActionNotFound
		}
	}

	return resp, nil
}

func getActionYAMLFromPath(path string) (string, error) {
	// only directories
	fileInfo, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("error getting os.Stat on %s: %w", path, err)
	}

	if !fileInfo.IsDir() {
		return "", nil
	}

	// search for action.yml or action.yaml file
	pathYML := filepath.Join(path, "action.yml")
	_, err = os.Stat(pathYML)

	ymlNotFound := os.IsNotExist(err)
	if err != nil && !ymlNotFound {
		return "", fmt.Errorf("error getting os.Stat on %s: %w", pathYML, err)
	}

	if !ymlNotFound {
		return pathYML, nil
	}

	pathYAML := filepath.Join(path, "action.yaml")
	_, err = os.Stat(pathYAML)

	yamlNotFound := os.IsNotExist(err)
	if err != nil && !yamlNotFound {
		return "", fmt.Errorf("error getting os.Stat on %s: %w", pathYAML, err)
	}

	if !yamlNotFound {
		return pathYAML, nil
	}

	return "", nil
}
