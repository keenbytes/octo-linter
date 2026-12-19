package dotgithub

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVarsAndSecrets(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	varsFile := filepath.Join(dir, "vars.txt")
	secretsFile := filepath.Join(dir, "secrets.txt")

	err := os.WriteFile(varsFile, []byte("ENVIRONMENT\nregion other_one\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	err = os.WriteFile(secretsFile, []byte("DEPLOY_TOKEN\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	//nolint:exhaustruct_v5
	dotGithub := &DotGithub{}

	err = dotGithub.ReadVars(varsFile)
	if err != nil {
		t.Fatal(err)
	}

	err = dotGithub.ReadSecrets(secretsFile)
	if err != nil {
		t.Fatal(err)
	}

	for name, want := range map[string]bool{
		"ENVIRONMENT": true,
		"environment": true,
		"REGION":      true,
		"OTHER_ONE":   true,
		"MISSING":     false,
	} {
		if got := dotGithub.IsVarExist(name); got != want {
			t.Errorf("IsVarExist(%s) = %v, want %v", name, got, want)
		}
	}

	for name, want := range map[string]bool{
		"DEPLOY_TOKEN": true,
		"deploy_token": true,
		"GITHUB_TOKEN": true,
		"github_token": true,
		"MISSING":      false,
	} {
		if got := dotGithub.IsSecretExist(name); got != want {
			t.Errorf("IsSecretExist(%s) = %v, want %v", name, got, want)
		}
	}
}
