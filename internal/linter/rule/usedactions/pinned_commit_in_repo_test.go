package usedactions

import (
	"errors"
	"strings"
	"sync"
	"testing"

	"octo-linter/internal/dotgithub"
	"octo-linter/internal/linter/ruletest"
)

var errFakeNetwork = errors.New("no network")

// fakeCommitVerifier returns err if it is set, or else the results set for 'owner/repo@sha', and false for anything
// else.
type fakeCommitVerifier struct {
	inRepo  map[string]bool
	err     error
	mutex   sync.Mutex
	checked []string
}

func (v *fakeCommitVerifier) commitInRepo(owner, repo, sha string) (bool, error) {
	v.mutex.Lock()
	v.checked = append(v.checked, owner+"/"+repo+"@"+sha)
	v.mutex.Unlock()

	if v.err != nil {
		return false, v.err
	}

	return v.inRepo[owner+"/"+repo+"@"+sha], nil
}

func TestPinnedCommitInRepoValidate(t *testing.T) {
	t.Parallel()

	rule := PinnedCommitInRepo{FileTypeRequired: "workflow", verifier: nil}

	for _, conf := range []any{true, false} {
		if err := rule.Validate(conf); err != nil {
			t.Errorf("PinnedCommitInRepo.Validate(%v) returned an error: %s", conf, err.Error())
		}
	}

	for _, conf := range []any{"true", 1, []any{}} {
		if rule.Validate(conf) == nil {
			t.Errorf("PinnedCommitInRepo.Validate(%v) should return an error", conf)
		}
	}
}

func TestPinnedCommitInRepo(t *testing.T) {
	t.Parallel()

	sha := "8ade135a41bc03ea155e62e844d188df1ea18608"

	tests := map[string]struct {
		file     string
		conf     any
		inRepo   map[string]bool
		checked  int
		expected []string
	}{
		"workflow": {
			file:    "usedactions-pinned.yml",
			conf:    true,
			inRepo:  map[string]bool{"golangci/golangci-lint-action@" + sha: true},
			checked: 2,
			expected: []string{
				"job 'reusable-pinned' uses 'some-org/workflows/.github/workflows/deploy.yml@" + sha + "', and " +
					"the commit is not on any branch or tag of 'some-org/workflows'; it may come from a fork of " +
					"the repository",
			},
		},
		"action": {
			file:    "usedactions-pinned",
			conf:    true,
			inRepo:  map[string]bool{},
			checked: 1,
			expected: []string{
				"step 'Setup pinned' uses 'some-org/setup@" + sha + "', and the commit is not on",
			},
		},
		"all commits in their repositories": {
			file: "usedactions-pinned.yml",
			conf: true,
			inRepo: map[string]bool{
				"golangci/golangci-lint-action@" + sha: true,
				"some-org/workflows@" + sha:            true,
			},
			checked:  2,
			expected: nil,
		},
		"disabled": {
			file:     "usedactions-pinned.yml",
			conf:     false,
			inRepo:   nil,
			checked:  0,
			expected: nil,
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fileTypeRequired := "workflow"
			if !strings.HasSuffix(test.file, ".yml") {
				fileTypeRequired = "action"
			}

			verifier := &fakeCommitVerifier{
				inRepo:  test.inRepo,
				err:     nil,
				mutex:   sync.Mutex{},
				checked: nil,
			}
			rule := PinnedCommitInRepo{FileTypeRequired: fileTypeRequired, verifier: verifier}
			d := ruletest.GetDotGithub()

			fn := func(f dotgithub.File, _ string) {
				compliant, ruleErrors, err := ruletest.Lint(2, rule, test.conf, f, d)
				if err != nil {
					t.Fatalf("PinnedCommitInRepo.Lint failed with an error: %s", err.Error())
				}

				if compliant != (len(test.expected) == 0) || len(ruleErrors) != len(test.expected) {
					t.Errorf(
						"PinnedCommitInRepo.Lint should send %d errors, sent:\n%s",
						len(test.expected),
						strings.Join(ruleErrors, "\n"),
					)
				}

				for index, expected := range test.expected {
					if index < len(ruleErrors) && !strings.Contains(ruleErrors[index], expected) {
						t.Errorf("error should contain %q, got %q", expected, ruleErrors[index])
					}
				}

				// Only commits of external actions are checked: not tags, branches, local actions or images.
				if len(verifier.checked) != test.checked {
					t.Errorf("should check %d commits, checked %v", test.checked, verifier.checked)
				}
			}

			if fileTypeRequired == "action" {
				ruletest.Action(d, test.file, fn)
			} else {
				ruletest.Workflow(d, test.file, fn)
			}
		})
	}
}

func TestPinnedCommitInRepoCannotCheck(t *testing.T) {
	t.Parallel()

	verifier := &fakeCommitVerifier{
		inRepo:  nil,
		err:     errFakeNetwork,
		mutex:   sync.Mutex{},
		checked: nil,
	}
	rule := PinnedCommitInRepo{FileTypeRequired: "workflow", verifier: verifier}
	d := ruletest.GetDotGithub()

	// A commit that cannot be checked, e.g. without network, is only logged, so the linter works offline.
	ruletest.Workflow(d, "usedactions-pinned.yml", func(f dotgithub.File, _ string) {
		compliant, ruleErrors, err := ruletest.Lint(2, rule, true, f, d)
		if err != nil || !compliant || len(ruleErrors) > 0 {
			t.Errorf(
				"PinnedCommitInRepo.Lint should not report commits it cannot check, got: %v %v %v",
				compliant, ruleErrors, err,
			)
		}

		if len(verifier.checked) != 2 {
			t.Errorf("should try to check 2 commits, checked %v", verifier.checked)
		}
	})
}
