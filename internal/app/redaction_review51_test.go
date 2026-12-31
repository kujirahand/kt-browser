package app

import (
	"strings"
	"testing"

	"github.com/kujirahand/kt-browser/internal/core"
)

func TestReview51RedactionScreenCells(t *testing.T) {
	for _, raw := range []string{"<title>https://user:my secret@example.test/</title>", "user%EF%BC%9Asecret%EF%BC%A0example.test"} {
		a, screen := newTestApp(t, 240, 24)
		a.res = &Result{FinalURL: "https://example.test/"}
		a.page = &core.Page{Title: raw}
		for _, status := range []string{"loading: " + displayURL(raw), "error: " + redactURLPasswords(raw)} {
			a.setStatus(status)
			a.draw()
			for _, y := range []int{0, 23} {
				row := rowText(screen, y, 240)
				if strings.Contains(row, "secret") || !strings.Contains(row, "****") {
					t.Errorf("row %d: %q", y, row)
				}
			}
		}
	}
}
