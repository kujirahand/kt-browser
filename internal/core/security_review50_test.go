package core

import (
	"net/url"
	"strings"
	"testing"
)

func TestReview50SlashedSecret(t *testing.T) {
	base, _ := url.Parse("https://example.test/page")
	for _, input := range []string{"lookup user:my secret/part@intranet", "?q=user%3Amy%20secret%2Fpart%40intranet"} {
		if _, err := NormalizeInput(input, base); err == nil {
			t.Errorf("accepted %q", input)
		}
	}
	if !ContainsDecodedCredentials("user%3Amy%20secret%2Fpart%40intranet") {
		t.Error("encoded credentials accepted")
	}
}

func TestReview50CredentialFastPath(t *testing.T) {
	input := strings.Repeat("ordinary text ", 100000)
	if n := testing.AllocsPerRun(5, func() {
		if ContainsDecodedCredentials(input) {
			t.Fatal("false positive")
		}
	}); n != 0 {
		t.Fatalf("allocations = %v", n)
	}
}

func TestReview50VersionAndEmail(t *testing.T) {
	for _, input := range []string{"see https://example.test/docs:v2 alice@example.com", "see https://example.test/docs:12 alice@example.com"} {
		if got, err := NormalizeInput(input, nil); err != nil || got != SearchURL(input) {
			t.Errorf("NormalizeInput(%q) = %q, %v", input, got, err)
		}
	}
	for _, input := range []string{"open https://a.example/user:my secret@b.example", "open https://a.example/user:v2 secret@intranet"} {
		if got, err := NormalizeInput(input, nil); err == nil {
			t.Errorf("accepted %q as %q", input, got)
		}
	}
}
