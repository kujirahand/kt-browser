package core

import (
	"strings"
	"testing"
	"time"
)

func TestReview52LongHostWithColons(t *testing.T) {
	input := strings.Repeat("a", 100000) + strings.Repeat(":", 100000) + "@intranet"
	start := time.Now()
	ContainsDecodedCredentials(input)
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("credential detection took %v", elapsed)
	}
}
