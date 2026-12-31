package core

import "testing"

func TestParseMetaRefresh(t *testing.T) {
	tests := []struct {
		content    string
		wantDelay  float64
		wantTarget string
		wantOK     bool
	}{
		{"5; url=https://example.com/", 5, "https://example.com/", true},
		{"0;URL=/next", 0, "/next", true},
		{"0; URL='https://e.x/a'", 0, "https://e.x/a", true},
		{`3;url="https://e.x/b"`, 3, "https://e.x/b", true},
		{"  10 ,  Url = https://e.x/c  ", 10, "https://e.x/c", true},
		{"2; https://e.x/d", 2, "https://e.x/d", true},
		{"0; url='https://e.x/q", 0, "https://e.x/q", true},
		{"1; url=' https://e.x/sp '", 1, "https://e.x/sp", true},
		{"0;url=urls.example.com", 0, "urls.example.com", true},
		{"1; urls.example.com", 1, "urls.example.com", true},
		{"1.5", 1.5, "", true},
		{"0", 0, "", true},
		{"7;", 7, "", true},
		{"", 0, "", false},
		{"abc", 0, "", false},
		{"url=https://e.x/", 0, "", false},
		{"5abc", 0, "", false},
		{".", 0, "", false},
	}
	for _, tt := range tests {
		delay, target, ok := ParseMetaRefresh(tt.content)
		if delay != tt.wantDelay || target != tt.wantTarget || ok != tt.wantOK {
			t.Errorf("ParseMetaRefresh(%q) = (%v, %q, %v), want (%v, %q, %v)",
				tt.content, delay, target, ok, tt.wantDelay, tt.wantTarget, tt.wantOK)
		}
	}
}
