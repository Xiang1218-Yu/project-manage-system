package gitee

import "testing"

func TestParseRepositoryURL(t *testing.T) {
	owner, name, err := ParseRepositoryURL("https://gitee.com/acme/openfolio.git")
	if err != nil || owner != "acme" || name != "openfolio" {
		t.Fatalf("unexpected parse result: %q %q %v", owner, name, err)
	}
	if _, _, err := ParseRepositoryURL("https://github.com/acme/openfolio"); err == nil {
		t.Fatal("expected non-Gitee URL to fail")
	}
}

func TestDecodeReadme(t *testing.T) {
	out, err := DecodeReadme("IyBPcGVuZm9saW8=", "base64")
	if err != nil || out != "# Openfolio" {
		t.Fatalf("decode readme: %q err=%v", out, err)
	}
	if out, _ := DecodeReadme("plain", ""); out != "plain" {
		t.Fatalf("plain readme should pass through, got %q", out)
	}
}
