package core

import (
	"strings"
	"testing"
	"time"

	"github.com/kujirahand/kt-browser/internal/testenv"
)

func TestVersionEmailLinearReview51(t *testing.T) {
	testenv.SkipTimingUnderRace(t)
	measure := func(n int) time.Duration {
		input := strings.Repeat("https://example.test/docs:v2 ", n) + strings.Repeat("a", n) + "@example.test"
		start := time.Now()
		for range 3 {
			containsDecodedCredentials(input)
		}
		return time.Since(start)
	}
	small := measure(4000)
	large := measure(16000)
	if large > 12*small+200*time.Millisecond {
		t.Fatalf("scaling: small %v, large %v", small, large)
	}
}
