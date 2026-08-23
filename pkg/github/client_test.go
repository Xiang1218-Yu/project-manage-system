package github

import "testing"

func TestParseRepositoryURL(t *testing.T) {
	owner, name, err := ParseRepositoryURL("https://github.com/acme/openfolio.git")
	if err != nil || owner != "acme" || name != "openfolio" {
		t.Fatalf("unexpected parse result: %q %q %v", owner, name, err)
	}
	if _, _, err := ParseRepositoryURL("https://gitlab.com/acme/openfolio"); err == nil {
		t.Fatal("expected non-GitHub URL to fail")
	}
}
