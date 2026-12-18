package usedactions

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

const (
	shaTag      = "1111111111111111111111111111111111111111"
	shaTagPeel  = "2222222222222222222222222222222222222222"
	shaMain     = "3333333333333333333333333333333333333333"
	shaReleases = "4444444444444444444444444444444444444444"
	shaOld      = "5555555555555555555555555555555555555555"
	shaOldBr    = "6666666666666666666666666666666666666666"
	shaFork     = "7777777777777777777777777777777777777777"
	shaOnTag    = "8888888888888888888888888888888888888888"
)

func pktLine(line string) string {
	return fmt.Sprintf("%04x%s", len(line)+4, line)
}

func refsAdvertisement() string {
	return pktLine("# service=git-upload-pack\n") + "0000" +
		pktLine(
			shaMain+" HEAD\x00multi_ack thin-pack symref=HEAD:refs/heads/main agent=git/github\n",
		) +
		pktLine(shaMain+" refs/heads/main\n") +
		pktLine(shaReleases+" refs/heads/releases/v1\n") +
		pktLine(shaFork+" refs/heads/feature\n") +
		pktLine(shaTag+" refs/tags/v1.0.0\n") +
		pktLine(shaTag+" refs/tags/v1.1.0\n") +
		pktLine(shaTagPeel+" refs/tags/v1.1.0^{}\n") +
		"0000"
}

// fakeGithub serves the refs of owner/action and compares commits with its branches: shaOld is in the history of
// main, shaOldBr is in the history of releases/v1, and the others are not.
func fakeGithub(
	t *testing.T,
	apiRequests *atomic.Int32,
	authorization *atomic.Value,
) *httptest.Server {
	t.Helper()

	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/owner/action.git/info/refs":
			_, _ = w.Write([]byte(refsAdvertisement()))
		case strings.HasPrefix(r.URL.Path, "/repos/owner/action/compare/"):
			apiRequests.Add(1)
			authorization.Store(r.Header.Get("Authorization"))

			base, head, _ := strings.Cut(
				strings.TrimPrefix(r.URL.Path, "/repos/owner/action/compare/"),
				"...",
			)

			status := "diverged"
			if (base == "main" && head == shaOld) || (base == "releases/v1" && head == shaOldBr) ||
				(base == "v1.1.0" && head == shaOnTag) {
				status = "behind"
			}

			_, _ = fmt.Fprintf(w, `{"status": %q}`, status)
		case r.URL.Path == "/limited/action.git/info/refs":
			_, _ = w.Write(
				[]byte(pktLine(shaMain+" HEAD\x00symref=HEAD:refs/heads/main\n") + "0000"),
			)
		case strings.HasPrefix(r.URL.Path, "/repos/limited/action/compare/"):
			w.WriteHeader(http.StatusForbidden)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
}

func TestParseRefsAdvertisement(t *testing.T) {
	t.Parallel()

	refs, err := parseRefsAdvertisement([]byte(refsAdvertisement()))
	if err != nil {
		t.Fatalf("parseRefsAdvertisement failed: %s", err.Error())
	}

	if refs.defaultBranch != "main" {
		t.Errorf("default branch should be 'main', got %q", refs.defaultBranch)
	}

	if strings.Join(refs.branches, ",") != "feature,main,releases/v1" {
		t.Errorf("branches should be feature, main and releases/v1, got %v", refs.branches)
	}

	// The branch that is not a release branch is not compared, and the latest tag is compared first.
	if compareRefs := strings.Join(
		refs.compareRefs(),
		",",
	); compareRefs != "main,releases/v1,v1.1.0,v1.0.0" {
		t.Errorf(
			"refs to compare with should be main, releases/v1, v1.1.0 and v1.0.0, got %s",
			compareRefs,
		)
	}

	for _, sha := range []string{shaMain, shaReleases, shaTag, shaTagPeel} {
		if _, found := refs.commits[sha]; !found {
			t.Errorf("commit %s should be in the refs", sha)
		}
	}

	_, err = parseRefsAdvertisement([]byte("zzzz"))
	if err == nil {
		t.Error("parseRefsAdvertisement should fail on an invalid length")
	}

	_, err = parseRefsAdvertisement([]byte("00ffshort"))
	if err == nil {
		t.Error("parseRefsAdvertisement should fail on a truncated line")
	}
}

func TestGithubCommitVerifier(t *testing.T) {
	t.Parallel()

	apiRequests := &atomic.Int32{}
	authorization := &atomic.Value{}
	server := fakeGithub(t, apiRequests, authorization)

	defer server.Close()

	verifier := newGithubCommitVerifier(server.URL, server.URL, "secret-token")

	tests := map[string]struct {
		owner, sha string
		inRepo     bool
		wantErr    bool
	}{
		"commit of a tag": {
			owner:   "owner",
			sha:     shaTag,
			inRepo:  true,
			wantErr: false,
		},
		"commit of an annotated tag": {
			owner:   "owner",
			sha:     shaTagPeel,
			inRepo:  true,
			wantErr: false,
		},
		"commit of a branch": {
			owner:   "owner",
			sha:     shaReleases,
			inRepo:  true,
			wantErr: false,
		},
		"commit in the default branch": {
			owner:   "owner",
			sha:     shaOld,
			inRepo:  true,
			wantErr: false,
		},
		"commit in another branch": {
			owner:   "owner",
			sha:     shaOldBr,
			inRepo:  true,
			wantErr: false,
		},
		"commit in the history of a tag": {
			owner:   "owner",
			sha:     shaOnTag,
			inRepo:  true,
			wantErr: false,
		},
		"commit from a fork": {
			owner:   "owner",
			sha:     "9999999999999999999999999999999999999999",
			inRepo:  false,
			wantErr: false,
		},
		"repository not found": {
			owner:   "missing",
			sha:     shaFork,
			wantErr: true,
			inRepo:  false,
		},
		"API returns an unexpected code": {
			owner:   "limited",
			sha:     shaFork,
			wantErr: true,
			inRepo:  false,
		},
	}

	for name, test := range tests {
		inRepo, err := verifier.commitInRepo(test.owner, "action", test.sha)
		if (err != nil) != test.wantErr {
			t.Errorf("%s: unexpected error: %v", name, err)
		}

		if inRepo != test.inRepo {
			t.Errorf("%s: commitInRepo should return %v", name, test.inRepo)
		}
	}

	if authorization.Load() != "Bearer secret-token" {
		t.Errorf("the API should get the token, got %v", authorization.Load())
	}

	// The results are cached: checking the commits again does not make any request to the API.
	requests := apiRequests.Load()

	_, _ = verifier.commitInRepo("owner", "action", "9999999999999999999999999999999999999999")
	_, _ = verifier.commitInRepo("OWNER", "Action", shaOldBr)

	if apiRequests.Load() != requests {
		t.Errorf("results should be cached, made %d more requests", apiRequests.Load()-requests)
	}
}

func TestPinnedCommit(t *testing.T) {
	t.Parallel()

	sha := "8ade135a41bc03ea155e62e844d188df1ea18608"

	for uses, expected := range map[string]string{
		"actions/checkout@" + sha:                  "actions/checkout@" + sha,
		"github/codeql-action/init@" + sha:         "github/codeql-action@" + sha,
		"org/repo/.github/workflows/x.yml@" + sha:  "org/repo@" + sha,
		"actions/checkout@v4":                      "",
		"actions/checkout@" + strings.ToUpper(sha): "",
		"./.github/actions/local":                  "",
		"docker://alpine@sha256:" + sha + sha[:24]: "",
		"checkout@" + sha:                          "",
	} {
		owner, repo, ref := pinnedCommit(uses)

		got := ""
		if ref != "" {
			got = owner + "/" + repo + "@" + ref
		}

		if got != expected {
			t.Errorf("pinnedCommit(%q) = %q, want %q", uses, got, expected)
		}
	}
}

func TestCompareRefsLimits(t *testing.T) {
	t.Parallel()

	refs := &repoRefs{
		commits:       map[string]struct{}{},
		defaultBranch: "main",
		branches: []string{
			"main",
			"v1",
			"v2",
			"release/a",
			"release/b",
			"release/c",
			"releases/d",
			"dev",
		},
		tags: []string{
			"v1.9.0",
			"v1.10.0",
			"v2.0.0",
			"v0.1",
			"v2.0.0-rc.1",
			"v1.10.1",
			"v3",
		},
	}

	got := refs.compareRefs()
	if len(got) != maxCompareRefs {
		t.Fatalf("should compare with %d refs, got %v", maxCompareRefs, got)
	}

	expected := "main,v1,v2,release/a,release/b,release/c,releases/d,v3,v2.0.0-rc.1,v2.0.0"
	if strings.Join(got, ",") != expected {
		t.Errorf("refs to compare with should be %s, got %s", expected, strings.Join(got, ","))
	}

	if compareVersions("v1.10.0", "v1.9.0") <= 0 || compareVersions("v1.0.0", "v1.0.0") != 0 {
		t.Error("compareVersions should compare the numbers of the versions")
	}
}
