package app

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSimplifiedPageStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		n := 1
		if r.URL.Path == "/deep" {
			n = 600
		}
		if r.URL.Query().Has("missing") {
			w.WriteHeader(http.StatusNotFound)
		}
		io.WriteString(w, "<p>text</p>"+strings.Repeat("<div>", n))
	}))
	defer srv.Close()
	a, _ := newTestApp(t, 80, 24)
	if !a.load(srv.URL+"/deep") || !strings.Contains(a.status, "簡易表示") {
		t.Errorf("status = %q, want 簡易表示の案内", a.status)
	}
	// 表示を切り替えても、HTTP エラーでも、リンクを使えない理由が分かること
	for range 2 {
		a.toggle()
		if !strings.Contains(a.status, "簡易表示（リンク不可）") {
			t.Errorf("toggle: status = %q", a.status)
		}
	}
	if !a.load(srv.URL+"/deep?missing") || !a.statusErr || !strings.Contains(a.status, "404") || !strings.Contains(a.status, "簡易表示（リンク不可）") {
		t.Errorf("404: status = %q", a.status)
	}
	if !a.load(srv.URL+"/") || a.status != "" {
		t.Errorf("status = %q, want 空", a.status)
	}
}
