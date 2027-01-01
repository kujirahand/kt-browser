package app

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

// newFormApp は https://h.test/ に src を返すアプリを作って開く。handler は送信への応答を返す（nil なら src を返す）。
func newFormApp(t *testing.T, src string, handler func(*http.Request) *http.Response) (*App, tcell.SimulationScreen, *[]string) {
	t.Helper()
	bodies := &[]string{}
	opened := false
	a, s, _ := newConfirmApp(t, 80, 24, func(r *http.Request) *http.Response {
		if !opened {
			opened = true
			return response54(200, "text/html; charset=utf-8", src, "")
		}
		body := ""
		if r.Body != nil {
			b, _ := io.ReadAll(r.Body)
			body = string(b)
		}
		*bodies = append(*bodies, r.Method+" "+r.URL.String()+" "+body)
		if handler != nil {
			return handler(r)
		}
		return response54(200, "text/html; charset=utf-8", src, "")
	})
	submitURL(a, "https://h.test/")
	if a.statusErr {
		t.Fatal(a.status)
	}
	return a, s, bodies
}

func command(a *App, text string) {
	a.enterCommandMode()
	a.input = []rune(text)
	a.cursor = len(a.input)
	a.submitInput()
}

func typeText(a *App, text string) {
	for _, r := range text {
		pressRune(a, r)
	}
}

func pressKey(a *App, k tcell.Key) { a.handleKey(tcell.NewEventKey(k, 0, tcell.ModNone)) }

func screenText(a *App, s tcell.SimulationScreen) string {
	a.draw()
	w, h := s.Size()
	var b strings.Builder
	for y := range h {
		b.WriteString(rowText(s, y, w) + "\n")
	}
	return b.String()
}

func TestFormGet(t *testing.T) {
	a, s, sent := newFormApp(t, `<form action=/s><input name=q><input type=checkbox name=c><button>Go</button></form>`, nil)
	command(a, "fill F1 日本 go")
	command(a, "F2")
	if text := screenText(a, s); !strings.Contains(text, "go F2[x] c F3[Go]") {
		t.Fatalf("screen = %s", text)
	}
	a.toggle() // 表示を切り替えても値が残る
	a.resize()
	command(a, "submit")
	if got := strings.Join(*sent, "\n"); got != "GET https://h.test/s?q=%E6%97%A5%E6%9C%AC+go&c=on " {
		t.Fatalf("sent = %q (%s)", got, a.status)
	}
	if text := screenText(a, s); !strings.Contains(text, "F1q: ____ F2[ ] c") {
		t.Errorf("前のページの値が残っている: %s", text)
	}
	a.back()
	if a.res.FinalURL != "https://h.test/" {
		t.Errorf("戻った先 = %s", a.res.FinalURL)
	}
}

func TestFormPasswordHidden(t *testing.T) {
	a, s, sent := newFormApp(t, `<form method=post action=/login><input name=u><input type=password name=p></form>`, nil)
	command(a, "fill F2 hunter2")
	if !a.statusErr || strings.Contains(a.status, "hunter2") {
		t.Fatalf("status = %q", a.status)
	}
	// 欄をクリックして編集する
	a.draw()
	x := strings.Index(rowText(s, 1, 80), "F2")
	a.handleMouse(tcell.NewEventMouse(x+1, 1, tcell.Button1, tcell.ModNone))
	a.handleMouse(tcell.NewEventMouse(x+1, 1, tcell.ButtonNone, tcell.ModNone)) // 離したときに操作する
	if a.mode != modeField {
		t.Fatalf("mode = %v", a.mode)
	}
	typeText(a, "hunter2")
	if text := screenText(a, s); strings.Contains(text, "hunter") || !strings.Contains(text, "F2 p: ●●●●●●●") {
		t.Fatalf("編集行 = %s", text)
	}
	pressKey(a, tcell.KeyEnter)
	if text := screenText(a, s); strings.Contains(text, "hunter") || !strings.Contains(text, "F2p: ●●●●●●●") {
		t.Fatalf("本文 = %s", text)
	}
	command(a, "submit")
	if got := strings.Join(*sent, "\n"); got != "POST https://h.test/login u=&p=hunter2" {
		t.Fatalf("sent = %q (%s)", got, a.status)
	}
	a.reload() // 送信を繰り返さず GET で開き直す
	if got := (*sent)[1]; got != "GET https://h.test/login " {
		t.Errorf("reload = %q", got)
	}
}

func TestFormEditCancel(t *testing.T) {
	a, _, sent := newFormApp(t, "<form><textarea name=q>a\nb</textarea></form>", nil)
	command(a, "F1")
	typeText(a, "xyz")
	pressKey(a, tcell.KeyEscape)
	pressRune(a, 'y') // 変更があるので、破棄するか確認される
	if a.mode != modeView || a.formValues != nil {
		t.Fatalf("mode = %v, values = %v", a.mode, a.formValues)
	}
	command(a, "F1")
	typeText(a, "c")
	pressKey(a, tcell.KeyCtrlS)
	command(a, "submit")
	if len(*sent) != 1 || !strings.HasSuffix((*sent)[0], "q=a%0D%0Abc ") {
		t.Errorf("textarea の改行が失われた: %q", *sent)
	}
}

func TestFormPostHeaders(t *testing.T) {
	var headers []http.Header
	a, _, sent := newFormApp(t, `<form method=post action=/a><input name=q value=1></form>`, func(r *http.Request) *http.Response {
		headers = append(headers, r.Header.Clone())
		switch r.URL.Path {
		case "/a":
			return response54(307, "text/html", "", "/b") // 同じサイトへは送り直す
		case "/b":
			return response54(303, "text/html", "", "https://o.test/c")
		}
		return nil
	})
	command(a, "submit")
	want := "POST https://h.test/a q=1\nPOST https://h.test/b q=1\nGET https://o.test/c "
	if got := strings.Join(*sent, "\n"); got != want {
		t.Fatalf("sent = %q (%s)", got, a.status)
	}
	for i, h := range headers {
		post := i < 2
		if (h.Get("Origin") == "https://h.test") != post || (h.Get("Content-Type") == "application/x-www-form-urlencoded") != post || h.Get("Referer") != "" {
			t.Errorf("%d: %v", i, h)
		}
	}
}

func TestSameOrigin(t *testing.T) {
	for _, tt := range []struct {
		a, b string
		want bool
	}{
		{"https://i.test/", "https://\u0130.test/", false}, // 小文字にすると同じになる別のホスト
		{"https://日本.test/a", "https://日本.test/b", true},
		{"https://日本.test/", "https://日本.test:443/", true},
		{"https://h.test/", "https://h.test:8443/", false},
		{"https://H.test/", "https://h.test:443/", true},
		{"http://h.test/", "https://h.test/", false},
	} {
		if got := sameOrigin(parseURLOr(tt.a, nil), parseURLOr(tt.b, nil)); got != tt.want {
			t.Errorf("%s と %s: %v", tt.a, tt.b, got)
		}
	}
}

func TestFormPostDefaultPortRedirect(t *testing.T) {
	a, _, sent := newFormApp(t, `<form method=post action="https://h.test:443/start"><input name=u value=1></form>`, func(r *http.Request) *http.Response {
		if r.URL.Path == "/start" {
			return response54(308, "text/html", "", "https://h.test/next")
		}
		return nil
	})
	command(a, "submit")
	if len(*sent) != 2 || a.statusErr {
		t.Errorf("sent = %q, status = %q", *sent, a.status)
	}
}

// 307 と 308 でも、フォームの内容を別のサイトや暗号化されない接続へ渡さない。
func TestFormPostCrossOriginRedirect(t *testing.T) {
	for _, location := range []string{"https://o.test/", "https://\u0130.test/", "http://h.test/", "https://h.test:8443/"} {
		for _, code := range []int{307, 308} {
			a, _, sent := newFormApp(t, `<form method=post><input name=u value=1></form>`, func(*http.Request) *http.Response {
				return response54(code, "text/html", "", location)
			})
			command(a, "submit")
			if len(*sent) != 1 || !a.statusErr {
				t.Errorf("%d %s: sent = %q, status = %q", code, location, *sent, a.status)
			}
		}
	}
}

func TestFormConfirmPost(t *testing.T) {
	const src = `<form method=post action=/lite/><input name=q></form>`
	a, s, sent := newFormApp(t, src, nil)
	command(a, "fill F1 bob: my secret @example.com")
	command(a, "submit")
	if a.mode != modeConfirm || len(*sent) != 0 {
		t.Fatalf("確認せずに送信した: %q", *sent)
	}
	if row := rowText(s, 1, 80); strings.Contains(row, "secret") {
		t.Errorf("確認に入力が出ている: %q", row)
	}
	pressRune(a, 'n')
	if len(*sent) != 0 || a.pendingPost != nil {
		t.Fatalf("取り消したのに送信した: %q", *sent)
	}
	command(a, "submit") // 取り消しても、入れた値は残る
	pressRune(a, 'y')
	if len(*sent) != 1 || !strings.HasPrefix((*sent)[0], "POST https://h.test/lite/ q=bob%3A+my") {
		t.Fatalf("sent = %q (%s)", *sent, a.status)
	}
	if len(a.approved) != 0 {
		t.Errorf("POST の承認が URL に残った: %v", a.approved)
	}
}

func TestFormConfirmInsecurePassword(t *testing.T) {
	const src = `<form method=post><input type=password name=p value=x></form>`
	a, s, sent := newConfirmApp(t, 80, 24, func(*http.Request) *http.Response { return response54(200, "text/html", src, "") })
	submitURL(a, "http://router.test/")
	command(a, "submit")
	if text := screenText(a, s); a.mode != modeConfirm || len(*sent) != 1 || !strings.Contains(text, "パスワードが暗号化されずに送られます") {
		t.Fatalf("sent = %d, screen = %s", len(*sent), text)
	}
	for w, want := range map[int]string{24: "平文で送信する？ (y/N)", 45: "パスワードを暗号化せずに"} { // 狭くても、暗号化されないことを示す
		s.SetSize(w, 24)
		if text := screenText(a, s); !strings.Contains(text, want) {
			t.Errorf("幅 %d: %s", w, text)
		}
	}
	s.SetSize(80, 24)
	pressKey(a, tcell.KeyEnter)
	if len(*sent) != 1 {
		t.Fatal("確認の既定が送信になっている")
	}
	command(a, "submit")
	pressRune(a, 'y')
	if len(*sent) != 2 || (*sent)[1].Method != "POST" {
		t.Fatalf("sent = %d", len(*sent))
	}
}

func TestFormConfirmGet(t *testing.T) {
	a, _, sent := newFormApp(t, `<form action=/s><input name=q></form>`, nil)
	command(a, "fill F1 user:secret@example.com")
	command(a, "submit")
	if a.mode != modeConfirm || len(*sent) != 0 {
		t.Fatalf("確認せずに送信した: %q", *sent)
	}
	pressRune(a, 'y')
	if len(*sent) != 1 || a.statusErr {
		t.Fatalf("sent = %q, status = %q", *sent, a.status)
	}
}

// 送信中に押された操作は、二重送信にならないよう捨てる。
func TestFormPostDiscardsQueuedInput(t *testing.T) {
	a, s, sent := newFormApp(t, `<form method=post><button>Buy</button></form>`, nil)
	s.InjectMouse(1, 1, tcell.ButtonNone, tcell.ModNone)
	s.InjectKey(tcell.KeyEnter, 0, tcell.ModNone)
	a.prevButtons = tcell.Button1
	command(a, "submit")
	if len(*sent) != 1 || s.HasPendingEvent() || a.prevButtons != 0 {
		t.Errorf("sent = %q, pending = %v, buttons = %v", *sent, s.HasPendingEvent(), a.prevButtons)
	}
}

func TestFormErrors(t *testing.T) {
	a, _, sent := newFormApp(t, `<form><input name=a disabled><input name=b readonly value=x><select name=c multiple><option>1</select><input type=file><input type=reset><input type=checkbox name=d></form>`, nil)
	for _, c := range []string{"F1", "F2", "F3", "F4", "F5", "F9", "fill F1 x", "fill F2 x", "fill F3 1", "fill F6 on", "submit 2"} {
		a.setStatus("")
		command(a, c)
		if !a.statusErr || a.mode != modeView {
			t.Errorf(":%s: mode = %v, status = %q", c, a.mode, a.status)
		}
	}
	if len(*sent) != 0 || a.formValues != nil {
		t.Errorf("sent = %q, values = %v", *sent, a.formValues)
	}
}

// f に続けて番号を押すと、欄をクリックしたのと同じ操作になる。
func TestFieldNumberKey(t *testing.T) {
	key := func(a *App, keys string) {
		for _, r := range keys {
			if r == '\n' {
				a.handleKey(tcell.NewEventKey(tcell.KeyEnter, 0, 0))
			} else {
				a.handleKey(tcell.NewEventKey(tcell.KeyRune, r, 0))
			}
		}
	}
	for _, tt := range []struct {
		name   string
		fields int
		keys   string
		label  string // 編集中になる欄。空なら編集しない
		status string // 編集しないときの状態欄の一部
	}{
		{"1桁で決まる", 3, "f2", "F2 n2", ""},
		{"大文字と全角の数字", 3, "F３", "F3 n3", ""},
		{"2桁目を待つ", 12, "f1", "", "F1_（Enter で確定）"},
		{"Enterで確定", 12, "f1\n", "F1 n1", ""},
		{"2桁", 12, "f12", "F12 n12", ""},
		{"続きの番号がなければ待たない", 12, "f2", "F2 n2", ""},
		{"ない番号", 3, "f7", "", "F7 はありません"},
		{"0", 3, "f0", "", "F0 はありません"},
		{"番号の前のEnterは取り消し", 3, "f\n", "", "欄の番号の入力を取り消しました"},
		{"ほかのキーは取り消し", 3, "fq", "", "欄の番号の入力を取り消しました"},
		{"欄のないページ", 0, "f", "", "欄はありません"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var b strings.Builder
			b.WriteString("<p>x</p><form>")
			for i := 1; i <= tt.fields; i++ {
				fmt.Fprintf(&b, "<p><input name=n%d></p>", i)
			}
			a, _ := newTestApp(t, 80, 24)
			a.res = htmlResult("https://h.test/", b.String()+"</form>")
			a.rerender()
			key(a, tt.keys)
			if a.quit {
				t.Fatal("終了した")
			}
			if tt.label != "" {
				if a.mode != modeField || a.editLabel != tt.label || a.digits != "" {
					t.Errorf("mode = %v, label = %q, digits = %q", a.mode, a.editLabel, a.digits)
				}
			} else if a.mode != modeView || !strings.Contains(a.status, tt.status) {
				t.Errorf("mode = %v, status = %q", a.mode, a.status)
			}
		})
	}

	// 表示量の上限などで後半の欄が画面に出なかったときは、表示されている最大の番号だけで続きを待つかを決める
	t.Run("画面に出なかった欄は数えない", func(t *testing.T) {
		a, _ := newTestApp(t, 80, 24)
		var b strings.Builder
		b.WriteString("<form>")
		for i := 1; i <= 12; i++ {
			fmt.Fprintf(&b, "<p><input name=n%d></p>", i)
		}
		a.res = htmlResult("https://h.test/", b.String()+"</form>")
		a.rerender()
		for i := 5; i < len(a.page.Fields); i++ {
			a.page.Fields[i].Form = -1
		}
		key(a, "f1")
		if a.mode != modeField || a.editLabel != "F1 n1" {
			t.Errorf("mode = %v, label = %q, status = %q", a.mode, a.editLabel, a.status)
		}

		for i := range a.page.Fields {
			a.page.Fields[i].Form = -1
		}
		a.leaveInput()
		key(a, "f")
		if a.digits != "" || !strings.Contains(a.status, "欄はありません") {
			t.Errorf("digits = %q, status = %q", a.digits, a.status)
		}
	})
}

// 欄の番号はリンク番号と同じ色で出し、値が番号と同じ文字で始まっても、値には色を付けない。
func TestFieldLabelStyle(t *testing.T) {
	a, s := newTestApp(t, 20, 6)
	a.res = htmlResult("https://h.test/", `<form><input name=q value="aaaaaaaaaaaa F1x"></form>`)
	a.rerender()
	a.draw()
	if first, second := rowText(s, 1, 20), rowText(s, 2, 20); !strings.HasPrefix(first, "F1q: a") || !strings.HasPrefix(second, "F1x") {
		t.Fatalf("rows = %q, %q", first, second)
	}
	for _, tt := range []struct {
		x, y int
		want tcell.Style
	}{{0, 1, styleLinkLabel}, {1, 1, styleLinkLabel}, {2, 1, styleField}, {0, 2, styleField}} {
		if _, _, style, _ := s.GetContent(tt.x, tt.y); style != tt.want {
			t.Errorf("(%d, %d) のスタイルが違う", tt.x, tt.y)
		}
	}
}
