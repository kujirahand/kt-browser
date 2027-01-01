package app

import (
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gdamore/tcell/v2"

	"github.com/kujirahand/kt-browser/internal/core"
	"github.com/kujirahand/kt-browser/internal/i18n"
)

type startTransport struct{ sent []string }

func (s *startTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	s.sent = append(s.sent, r.URL.String())
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/html"}}, Request: r,
		Body: io.NopCloser(strings.NewReader(`<p>result</p>`))}, nil
}

// testDocs は、README は実物、起動画面はすべての部品を使った見本を返す。docs/FrontPage*.md の文章を直しても、
// 仕組みのテストに影響しないようにする。
func testDocs(t *testing.T) fstest.MapFS {
	t.Helper()
	docs := fstest.MapFS{}
	for _, name := range readmes {
		body, err := os.ReadFile("../../" + name)
		if err != nil {
			t.Fatal(err)
		}
		docs[name] = &fstest.MapFile{Data: body}
	}
	for _, name := range frontPages {
		docs[name] = &fstest.MapFile{Data: []byte("# KTB\n入力:\n{{$searchbox}}\n{{$bookmarks}}\n## 使い方\n{{$keys}}\n{{$readme}}\n")}
	}
	return docs
}

var frontPages = []string{"docs/FrontPage.md", "docs/FrontPage-ja.md"}

func newStartApp(t *testing.T, w, h int) (*App, tcell.SimulationScreen, *startTransport) {
	t.Helper()
	a, s := newTestApp(t, w, h)
	tr := &startTransport{}
	a.fetcher.Client.Transport = tr
	a.docs = testDocs(t)
	a.openApproved(startURL)
	a.draw()
	return a, s, tr
}

func typeKeys(a *App, text string) {
	for _, r := range text {
		a.handleKey(tcell.NewEventKey(tcell.KeyRune, r, 0))
	}
	a.handleKey(tcell.NewEventKey(tcell.KeyEnter, 0, 0))
}

func bodyText(a *App) string {
	var lines []string
	for _, l := range a.page.Lines {
		lines = append(lines, l.Text)
	}
	return strings.Join(lines, "\n")
}

func TestStartPage(t *testing.T) {
	a, s, tr := newStartApp(t, 80, 40)
	if a.mode != modeView || a.statusErr || a.status != "" || len(tr.sent) != 0 {
		t.Fatalf("mode = %v, status = %q, sent = %v", a.mode, a.status, tr.sent)
	}
	if got := rowText(s, 0, 80); strings.TrimSpace(got) != "kt-browser" {
		t.Errorf("上部バー = %q", got)
	}
	text := bodyText(a)
	search, usage, readme := strings.Index(text, "F1q: ____ F2[検索]"), strings.Index(text, "使い方"), strings.Index(text, "01README (日本語)")
	if search < 0 || usage < search || readme < usage {
		t.Errorf("検索ボックス・使い方・README の順に並んでいない:\n%s", text)
	}
	if len(a.page.Links) != 2 || a.page.Links[0].URL != startURL+"README-ja.md" || a.page.Links[1].URL != startURL+"README.md" {
		t.Errorf("links = %v", a.page.Links)
	}

	// 入力欄から開いた後、「戻る」で通信せずに起動画面へ戻れる
	a.enterURLMode()
	typeKeys(a, "https://h.test/")
	if len(tr.sent) != 1 || a.onStartPage() {
		t.Fatalf("sent = %v", tr.sent)
	}
	a.back()
	a.reload()
	if !a.onStartPage() || len(tr.sent) != 1 || a.statusErr {
		t.Errorf("url = %q, sent = %v, status = %q", a.res.FinalURL, tr.sent, a.status)
	}
	a.forward()
	if a.onStartPage() || len(tr.sent) != 1 {
		t.Errorf("url = %q, sent = %v", a.res.FinalURL, tr.sent)
	}
}

func TestStartPageSearchBox(t *testing.T) {
	a, _, tr := newStartApp(t, 80, 24)
	a.activateField(1)
	typeKeys(a, "")
	if a.mode != modeView || len(tr.sent) != 0 {
		t.Fatalf("空の検索を送信した: mode = %v, sent = %v", a.mode, tr.sent)
	}
	a.activateField(1)
	typeKeys(a, "go 言語")
	if len(tr.sent) != 1 || tr.sent[0] != core.SearchURL("go 言語") {
		t.Fatalf("sent = %v", tr.sent)
	}

	// 認証情報らしい入力は、アドレス欄と同じく確認する
	a, _, tr = newStartApp(t, 80, 24)
	a.activateField(1)
	typeKeys(a, "bob: my secret @example.com")
	if a.mode != modeConfirm || len(tr.sent) != 0 {
		t.Errorf("mode = %v, sent = %v", a.mode, tr.sent)
	}
}

func TestStartPageLanguages(t *testing.T) {
	t.Cleanup(func() { i18n.Set("ja") })
	for lang, first := range map[string]string{"en": "README.md", "zh": "README.md", "ko": "README.md", "ja": "README-ja.md"} {
		i18n.Set(lang)
		for _, width := range []int{80, 20} {
			a, _, _ := newStartApp(t, width, 24)
			if len(a.page.Links) != 2 || a.page.Links[0].URL != startURL+first || len(a.page.ShownForms()) != 1 {
				t.Errorf("%s 幅 %d: links = %v\n%s", lang, width, a.page.Links, bodyText(a))
			}
		}
	}
}

// README は HTML に変換して表示し、ページ内のリンクと、もう一方の README へのリンクも通信せずに開ける。
func TestBuiltinReadme(t *testing.T) {
	for _, name := range readmes {
		a, s, tr := newStartApp(t, 80, 24)
		for i, l := range a.page.Links {
			if l.URL == startURL+name {
				a.follow(i + 1)
			}
		}
		a.draw()
		if got := rowText(s, 0, 80); !strings.HasPrefix(got, "kt-browser | "+name) || a.statusErr {
			t.Fatalf("%s: 上部バー = %q, status = %q", name, got, a.status)
		}
		text := bodyText(a)
		for _, raw := range []string{"```", "**", "| --- |", "](#", "](http", "](README", "<code>"} {
			if strings.Contains(text, raw) {
				t.Errorf("%s: 変換されていない %q がある", name, raw)
			}
		}
		inPage, other := 0, false
		for _, l := range a.page.Links {
			if page, frag, ok := strings.Cut(l.URL, "#"); ok && page == startURL+name {
				inPage++
				if _, found := a.page.Anchor(frag); !found {
					t.Errorf("%s: 見出し #%s がない", name, frag)
				}
			} else if strings.HasPrefix(l.URL, startURL) {
				a2, _, _ := newStartApp(t, 80, 24)
				a2.open(l.URL)
				other = !a2.statusErr
			}
		}
		if inPage == 0 || !other {
			t.Errorf("%s: ページ内リンク = %d, もう一方の README = %v", name, inPage, other)
		}
		a.back()
		if !a.onStartPage() || len(tr.sent) != 0 {
			t.Errorf("%s: 戻った先 = %s, sent = %v", name, a.res.FinalURL, tr.sent)
		}
	}
}

// 埋め込んだページを表示していても、相対 URL の入力をその基準で開かない。
func TestBuiltinPageIsNotInputBase(t *testing.T) {
	a, _, tr := newStartApp(t, 80, 24)
	a.enterURLMode()
	typeKeys(a, "/README.md")
	for _, u := range append(tr.sent, a.res.FinalURL) {
		if strings.Contains(u, "ktb.invalid/README") {
			t.Errorf("url = %s", u)
		}
	}
}

func TestCommandCandidates(t *testing.T) {
	a, s, tr := newStartApp(t, 80, 24)
	a.leaveInput()
	a.enterCommandMode()
	a.draw()
	for i, c := range []string{":help", ":open URL", ":find", ":back"} {
		if row := rowText(s, 14+i, 80); !strings.HasPrefix(row, " "+c) {
			t.Errorf("候補に %s がない: %q", c, row)
		}
	}
	for _, r := range "fi" {
		a.handleKey(tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone))
	}
	a.draw()
	if row := rowText(s, 21, 80); !strings.HasPrefix(row, " :fill") {
		t.Fatalf("絞り込んだ候補 = %q", row)
	}
	a.handleMouse(tcell.NewEventMouse(1, 21, tcell.Button1, 0))
	if a.mode != modeCommand || string(a.input) != "fill F" {
		t.Fatalf("mode = %v, input = %q", a.mode, string(a.input))
	}
	typeKeys(a, "1 go")
	if a.statusErr || !strings.Contains(bodyText(a), "F1q: go") || len(tr.sent) != 0 {
		t.Errorf("status = %q, sent = %v", a.status, tr.sent)
	}
}
