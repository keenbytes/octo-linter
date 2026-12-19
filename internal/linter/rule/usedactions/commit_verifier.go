package usedactions

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	commitVerifierTimeout = 15 * time.Second
	// maxCompareRefs limits the number of branches and tags a commit is compared with, as each is a request to the
	// API.
	maxCompareRefs = 10
	// maxCompareTags is the number of the latest version tags a commit is compared with.
	maxCompareTags  = 5
	maxResponseSize = 16 << 20
)

var (
	errCommitCheck          = errors.New("cannot check the commit")
	errInvalidPktLine       = errors.New("invalid pkt-line in the list of refs")
	errUnexpectedHTTPStatus = errors.New("unexpected HTTP status")

	regexpReleaseBranch  = regexp.MustCompile(`^(releases?/.+|v[0-9]+(\.[0-9]+)*)$`)
	regexpVersionNumbers = regexp.MustCompile(`[0-9]+(\.[0-9]+)*`)
)

// commitVerifier checks whether a commit is on a branch or a tag of a repository on GitHub, and not only in one of
// its forks: GitHub serves the commits of all the forks of a repository from the repository itself.
type commitVerifier interface {
	commitInRepo(owner, repo, sha string) (bool, error)
}

// repoRefs contains the refs of a repository.
type repoRefs struct {
	// commits contains the commits that the branches and tags point to, including the commits of annotated tags.
	commits       map[string]struct{}
	defaultBranch string
	branches      []string
	tags          []string
}

type refsEntry struct {
	once sync.Once
	refs *repoRefs
	err  error
}

type commitEntry struct {
	once   sync.Once
	inRepo bool
	err    error
}

// githubCommitVerifier checks commits on GitHub, and caches the results, so that each commit and each repository is
// checked only once.
type githubCommitVerifier struct {
	client *http.Client
	gitURL string
	apiURL string
	token  string

	mutex   sync.Mutex
	refs    map[string]*refsEntry
	commits map[string]*commitEntry
}

//nolint:gochecknoglobals // shared by the rules, so that the results are cached for the whole run
var (
	defaultCommitVerifier     *githubCommitVerifier
	defaultCommitVerifierOnce sync.Once
)

// getDefaultCommitVerifier returns the verifier for github.com, which uses the token in GITHUB_TOKEN if it is set, as
// the API allows only 60 requests an hour without it.
func getDefaultCommitVerifier() *githubCommitVerifier {
	defaultCommitVerifierOnce.Do(func() {
		defaultCommitVerifier = newGithubCommitVerifier(
			"https://github.com",
			"https://api.github.com",
			os.Getenv("GITHUB_TOKEN"),
		)
	})

	return defaultCommitVerifier
}

func newGithubCommitVerifier(gitURL, apiURL, token string) *githubCommitVerifier {
	return &githubCommitVerifier{
		client:  &http.Client{Timeout: commitVerifierTimeout}, //nolint:exhaustruct_v5
		gitURL:  gitURL,
		apiURL:  apiURL,
		token:   token,
		mutex:   sync.Mutex{},
		refs:    map[string]*refsEntry{},
		commits: map[string]*commitEntry{},
	}
}

// commitInRepo returns whether the commit is a branch or a tag of the repository, or is in the history of its
// default branch or of one of its other branches.
func (v *githubCommitVerifier) commitInRepo(owner, repo, sha string) (bool, error) {
	key := strings.ToLower(owner + "/" + repo + "@" + sha)

	v.mutex.Lock()

	entry, found := v.commits[key]
	if !found {
		entry = &commitEntry{} //nolint:exhaustruct_v5
		v.commits[key] = entry
	}

	v.mutex.Unlock()

	entry.once.Do(func() {
		entry.inRepo, entry.err = v.checkCommit(owner, repo, sha)
	})

	return entry.inRepo, entry.err
}

func (v *githubCommitVerifier) checkCommit(owner, repo, sha string) (bool, error) {
	refs, err := v.repoRefs(owner, repo)
	if err != nil {
		return false, err
	}

	// Actions are usually pinned to the commit of a release, which is the commit of a tag.
	if _, found := refs.commits[sha]; found {
		return true, nil
	}

	for _, ref := range refs.compareRefs() {
		onRef, err := v.commitOnRef(owner, repo, ref, sha)
		if err != nil {
			return false, err
		}

		if onRef {
			return true, nil
		}
	}

	return false, nil
}

func (v *githubCommitVerifier) repoRefs(owner, repo string) (*repoRefs, error) {
	key := strings.ToLower(owner + "/" + repo)

	v.mutex.Lock()

	entry, found := v.refs[key]
	if !found {
		entry = &refsEntry{} //nolint:exhaustruct_v5
		v.refs[key] = entry
	}

	v.mutex.Unlock()

	entry.once.Do(func() {
		entry.refs, entry.err = v.fetchRepoRefs(owner, repo)
	})

	return entry.refs, entry.err
}

// fetchRepoRefs gets the refs of the repository with the smart HTTP protocol of git, like 'git ls-remote', which
// does not use the API of GitHub and its rate limit.
func (v *githubCommitVerifier) fetchRepoRefs(owner, repo string) (*repoRefs, error) {
	body, status, err := v.get(
		fmt.Sprintf(
			"%s/%s/%s.git/info/refs?service=git-upload-pack",
			v.gitURL, url.PathEscape(owner), url.PathEscape(repo),
		),
		false,
	)
	if err != nil {
		return nil, err
	}

	if status != http.StatusOK {
		return nil, fmt.Errorf(
			"%w: %d for the refs of %s/%s",
			errUnexpectedHTTPStatus,
			status,
			owner,
			repo,
		)
	}

	return parseRefsAdvertisement(body)
}

// parseRefsAdvertisement parses the list of refs that a git server sends, which is made of pkt-lines: four
// hexadecimal digits with the length of the line, including them, and the line. The first ref has the capabilities
// of the server after a NUL character, including the default branch as 'symref=HEAD:refs/heads/<branch>'.
func parseRefsAdvertisement(body []byte) (*repoRefs, error) {
	refs := &repoRefs{
		commits:       map[string]struct{}{},
		defaultBranch: "",
		branches:      []string{},
		tags:          []string{},
	}

	reader := bufio.NewReader(bytes.NewReader(body))

	for {
		lengthHex := make(
			[]byte,
			4,
		) //nolint:mnd // the length of a pkt-line is 4 hexadecimal digits

		_, err := io.ReadFull(reader, lengthHex)
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return nil, fmt.Errorf("%w: %w", errInvalidPktLine, err)
		}

		length, err := strconv.ParseUint(string(lengthHex), 16, 16)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", errInvalidPktLine, err)
		}

		// 0000 is a flush packet, and lengths below 4 are special packets without data.
		if length < 4 { //nolint:mnd // see above
			continue
		}

		line := make([]byte, length-4) //nolint:mnd // see above

		_, err = io.ReadFull(reader, line)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", errInvalidPktLine, err)
		}

		refs.addRefLine(strings.TrimSuffix(string(line), "\n"))
	}

	sort.Strings(refs.branches)
	sort.Strings(refs.tags)

	return refs, nil
}

func (r *repoRefs) addRefLine(line string) {
	if strings.HasPrefix(line, "#") {
		return
	}

	refLine, capabilities, _ := strings.Cut(line, "\x00")

	for capability := range strings.FieldsSeq(capabilities) {
		if branch, isHead := strings.CutPrefix(capability, "symref=HEAD:refs/heads/"); isHead {
			r.defaultBranch = branch
		}
	}

	sha, ref, found := strings.Cut(refLine, " ")
	if !found || !regexpCommitSHA.MatchString(sha) {
		return
	}

	r.commits[sha] = struct{}{}

	if branch, isBranch := strings.CutPrefix(ref, "refs/heads/"); isBranch {
		r.branches = append(r.branches, branch)
	}

	if tag, isTag := strings.CutPrefix(
		ref,
		"refs/tags/",
	); isTag &&
		regexpVersionTag.MatchString(tag) {
		r.tags = append(r.tags, tag)
	}
}

// compareRefs returns the branches and tags that a commit, which is not the commit of any of them, is compared with:
// the default branch, the branches of releases, e.g. 'releases/v1' or 'v1', and the latest version tags, at most
// maxCompareRefs of them. Popular actions have many branches, and comparing with all of them would take too many
// requests, while the commits of their releases are on the default branch or on a branch or a tag of a release.
func (r *repoRefs) compareRefs() []string {
	refs := []string{}
	if r.defaultBranch != "" {
		refs = append(refs, r.defaultBranch)
	}

	for _, branch := range r.branches {
		if branch != r.defaultBranch && regexpReleaseBranch.MatchString(branch) {
			refs = append(refs, branch)
		}
	}

	tags := slices.Clone(r.tags)
	slices.SortFunc(tags, compareVersions)
	slices.Reverse(tags)

	refs = append(refs, tags[:min(len(tags), maxCompareTags)]...)

	return refs[:min(len(refs), maxCompareRefs)]
}

// compareVersions compares version tags such as 'v1.2.3' by their numbers.
func compareVersions(a, b string) int {
	numbersA, numbersB := versionNumbers(a), versionNumbers(b)

	for index := range min(len(numbersA), len(numbersB)) {
		if numbersA[index] != numbersB[index] {
			return cmp.Compare(numbersA[index], numbersB[index])
		}
	}

	if len(numbersA) != len(numbersB) {
		return cmp.Compare(len(numbersA), len(numbersB))
	}

	return strings.Compare(a, b)
}

func versionNumbers(tag string) []int {
	numbers := []int{}

	for part := range strings.SplitSeq(regexpVersionNumbers.FindString(tag), ".") {
		number, err := strconv.Atoi(part)
		if err != nil {
			break
		}

		numbers = append(numbers, number)
	}

	return numbers
}

// commitOnRef returns whether the commit is in the history of the branch or the tag, using the API of GitHub to
// compare them: the status is 'behind' or 'identical' then. A commit from a fork is 'ahead' or 'diverged', or is not
// found.
func (v *githubCommitVerifier) commitOnRef(owner, repo, ref, sha string) (bool, error) {
	body, status, err := v.get(
		fmt.Sprintf(
			"%s/repos/%s/%s/compare/%s...%s",
			v.apiURL, url.PathEscape(owner), url.PathEscape(repo), url.PathEscape(ref), sha,
		),
		true,
	)
	if err != nil {
		return false, err
	}

	switch status {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusUnprocessableEntity:
		return false, nil
	default:
		return false, fmt.Errorf(
			"%w: %d when comparing with %s of %s/%s",
			errUnexpectedHTTPStatus,
			status,
			ref,
			owner,
			repo,
		)
	}

	var comparison struct {
		Status string `json:"status"`
	}

	err = json.Unmarshal(body, &comparison)
	if err != nil {
		return false, fmt.Errorf("%w: %w", errCommitCheck, err)
	}

	return comparison.Status == "behind" || comparison.Status == "identical", nil
}

func (v *githubCommitVerifier) get(requestURL string, api bool) ([]byte, int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), commitVerifierTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
	if err != nil {
		return nil, 0, fmt.Errorf("%w: %w", errCommitCheck, err)
	}

	if api {
		req.Header.Set("Accept", "application/vnd.github+json")

		if v.token != "" {
			req.Header.Set("Authorization", "Bearer "+v.token)
		}
	}

	resp, err := v.client.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("%w: %w", errCommitCheck, err)
	}

	defer func() {
		_ = resp.Body.Close()
	}()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseSize))
	if err != nil {
		return nil, 0, fmt.Errorf("%w: %w", errCommitCheck, err)
	}

	return body, resp.StatusCode, nil
}
