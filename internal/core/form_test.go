package core

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/kujirahand/kt-browser/internal/testenv"
)

func formPage(t *testing.T, src string, values FormValues) *Page {
	t.Helper()
	page, err := RenderPage(strings.NewReader(src), mustURL(t, "https://h.test/dir/page?x=1#f"), RenderOptions{ContentOnly: true, Width: 80, Values: values})
	if err != nil {
		t.Fatal(err)
	}
	return page
}

func mustURL(t *testing.T, s string) *url.URL {
	t.Helper()
	u, err := url.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func pageText(p *Page) string {
	var lines []string
	for _, l := range p.Lines {
		lines = append(lines, l.Text)
	}
	return strings.Join(lines, "\n")
}

func build(t *testing.T, p *Page, values FormValues, ref FieldRef) (FormRequest, error) {
	t.Helper()
	return BuildFormRequest(mustURL(t, "https://h.test/dir/page?x=1#f"), p.Forms, values, ref)
}

func TestFormDisplay(t *testing.T) {
	const src = `<nav><form action=/nav><input name=n></form></nav>
<form action=/s><input type=hidden name=tok value=T>検索<input name=q><input type=password name=pw value=abc>
<input type=checkbox name=c checked><input type=checkbox name=d><input type=radio name=r value=1><input type=radio name=r value=2 checked>
<select name=s><option value=a>甲<option value=b selected>乙</select><textarea name=t>
1行目
2行目</textarea><input type=file name=up><button>探す</button><input type=submit></form><input name=outside>`
	got := pageText(formPage(t, src, nil))
	want := "検索 F1q: ____ F2pw: ●●● F3[x] c F4[ ] d F5(○) r=1 F6(●) r=2 F7s:\n乙 F8t: 1行目↵2行目 F9up: （ファイルの選択は未対応） F10[探す] F11[送信]"
	if strings.ReplaceAll(strings.ReplaceAll(got, "\n", ""), " ", "") != strings.ReplaceAll(strings.ReplaceAll(want, "\n", ""), " ", "") {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	// 本文のみの表示に出ない nav のフォームも、位置は同じように数える
	page := formPage(t, src, nil)
	if ref, ok := page.Field(1); !ok || ref != (FieldRef{1, 1}) {
		t.Errorf("Field(1) = %v, %v", ref, ok)
	}
	if forms := page.ShownForms(); len(forms) != 1 || forms[0] != 1 {
		t.Errorf("ShownForms = %v", forms)
	}
	// 範囲が欄の文字と一致する
	for _, l := range page.Lines {
		for _, sp := range l.Fields {
			if cell := cutColumns(l.Text, sp.Start, sp.End); sp.Start > 0 && !strings.HasPrefix(cell, fmt.Sprintf("F%d", sp.Index)) {
				t.Errorf("F%d の範囲 = %q", sp.Index, cell)
			}
		}
	}
}

func cutColumns(s string, from, to int) string {
	var b strings.Builder
	col := 0
	for _, r := range s {
		if col >= from && col < to {
			b.WriteRune(r)
		}
		col += RuneWidth(r)
	}
	return b.String()
}

func TestFormValues(t *testing.T) {
	const src = `<form><input name=q value=old><input type=radio name=r value=1 checked><input type=radio name=r value=2>
<select name=s><option value=a>A<option value=b disabled>B<option value=c>C</select></form>`
	page := formPage(t, src, nil)
	v := FormValues{}
	v.Set(page.Forms, FieldRef{0, 0}, FieldValue{Text: "new"})
	v.Set(page.Forms, FieldRef{0, 2}, FieldValue{Checked: true})
	sel := &page.Forms[0].Fields[3]
	next, ok := sel.NextOption(v, FieldRef{0, 3})
	if !ok || next != 2 {
		t.Fatalf("無効な選択肢を飛ばさない: %d, %v", next, ok)
	}
	v.Set(page.Forms, FieldRef{0, 3}, FieldValue{Option: next})
	if next, _ = sel.NextOption(v, FieldRef{0, 3}); next != 0 {
		t.Errorf("最後の次は先頭: %d", next)
	}
	got := strings.ReplaceAll(pageText(formPage(t, src, v)), "\n", " ")
	if want := "F1q: new F2(○) r=1 F3(●) r=2 F4s: C"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	req, err := build(t, page, v, FieldRef{0, -1})
	if err != nil || req.URL != "https://h.test/dir/page?q=new&r=2&s=c" {
		t.Errorf("req = %+v, %v", req, err)
	}
	if _, ok := sel.FindOption("B"); ok {
		t.Error("無効な選択肢を選べた")
	}
}

func TestBuildFormRequest(t *testing.T) {
	tests := []struct {
		name, src  string
		field      int
		url, body  string
		post, fail bool
	}{
		{"GETはactionのクエリを置き換える", `<form action="/s?old=1#x"><input name=q value="a b&c日"></form>`, -1, "https://h.test/s?q=a+b%26c%E6%97%A5", "", false, false},
		{"POSTはactionのクエリを残す", `<form action="/s?old=1" method=POST><input name=q value=a></form>`, -1, "https://h.test/s?old=1", "q=a", true, false},
		{"baseに従う", `<base href="https://b.test/x/"><form action=s></form>`, -1, "https://b.test/x/s", "", false, false},
		{"actionがなければbaseではなくページ", `<base href="https://b.test/x/"><form method=post></form>`, -1, "https://h.test/dir/page?x=1", "", true, false},
		{"無効な欄と名前のない欄は送らない", `<form><input name=a disabled value=1><input value=2><fieldset disabled><legend><input name=b value=3></legend><input name=c value=4></fieldset></form>`, -1, "https://h.test/dir/page?b=3", "", false, false},
		{"押したボタンだけを送る", `<form><button name=b value=1>x</button><button name=b value=2>y</button></form>`, 1, "https://h.test/dir/page?b=2", "", false, false},
		{"指定がなければ最初のボタン", `<form><button name=b value=1>x</button><button name=b value=2>y</button></form>`, -1, "https://h.test/dir/page?b=1", "", false, false},
		{"最初のボタンが無効なら別のボタンを選ばない", `<form method=post action=/save><button disabled>保存</button><button formaction=/delete>削除</button></form>`, -1, "", "", false, true},
		{"空白を含むmethodは無効", `<form method=" post "><input name=x value=1></form>`, -1, "https://h.test/dir/page?x=1", "", false, false},
		{"datalistの中の欄", `<form><datalist><input name=extra value=1></datalist><input name=q value=2></form>`, -1, "https://h.test/dir/page?q=2", "", false, false},
		{"選択肢の改行しない空白", `<form><select name=s><option> New&nbsp;York
 x</option></select></form>`, -1, "https://h.test/dir/page?s=New%C2%A0York+x", "", false, false},
		{"表の中のform属性の欄を数えない", `<table><form id=f action=/s><tr><td><input form=f name=a value=1></form><input name=b value=2></table>`, -1, "https://h.test/s?a=1", "", false, false},
		{"表の中のdatalistの欄を数えない", `<table><form action=/s><tr><td><datalist><input name=x></datalist><input name=a value=1></form><input name=b value=2></table>`, -1, "https://h.test/s?a=1", "", false, false},
		{"formactionとformmethod", `<form action=/a><input name=q value=1><button formaction=/b formmethod=post>x</button></form>`, 1, "https://h.test/b", "q=1", true, false},
		{"壊れたformactionで既定の送信先に送らない", `<form action=/a><button formaction="javascript:x">x</button></form>`, 0, "", "", false, true},
		{"画像ボタンは位置を送る", `<form><input type=image name=i value=v></form>`, 0, "https://h.test/dir/page?i.x=0&i.y=0", "", false, false},
		{"checkboxの既定値はon", `<form><input type=checkbox name=a checked><input type=checkbox name=b></form>`, -1, "https://h.test/dir/page?a=on", "", false, false},
		{"複数選択", `<form><select name=s multiple><option selected>a<option>b<option selected value=>c</select></form>`, -1, "https://h.test/dir/page?s=a&s=", "", false, false},
		{"無効なoptgroup", `<form><select name=s><optgroup disabled><option>a</optgroup><option>b</select></form>`, -1, "https://h.test/dir/page?s=b", "", false, false},
		{"改行はCRLF", "<form method=post><textarea name=t>\na\nb</textarea></form>", -1, "https://h.test/dir/page?x=1", "t=a%0D%0Ab", true, false},
		{"form属性", `<form id=f></form><input name=q value=1 form=f><form><input name=z value=2 form=f></form>`, -1, "https://h.test/dir/page?q=1&z=2", "", false, false},
		{"表の中で中身のなくなるform", `<table><form action=/s><tr><td><input name=q value=1></td></tr></form></table>`, -1, "https://h.test/s?q=1", "", false, false},
		{"tr直下のform", `<table><tr><form action=/s><td><input name=q value=1></td></form></tr></table>`, -1, "https://h.test/s?q=1", "", false, false},
		{"送信先の認証情報は使わない", `<form action="https://u:p@o.test/s"></form>`, -1, "https://o.test/s", "", false, false},
		{"認証情報らしい相対の送信先", `<form action="/bob:secret@o.test"></form>`, -1, "", "", false, true},
		{"javascriptの送信先", `<form action="javascript:alert(1)"></form>`, -1, "", "", false, true},
		{"GETのパスワード", `<form><input type=password name=p></form>`, -1, "", "", false, true},
		{"formmethod=getのパスワード", `<form method=post><input type=password name=p><button formmethod=get>x</button></form>`, 1, "", "", false, true},
		{"httpへのパスワード", `<form method=post action="http://h.test/"><input type=password name=p></form>`, -1, "", "", false, true},
		{"無効なパスワード欄は妨げない", `<form><input type=password name=p disabled></form>`, -1, "https://h.test/dir/page", "", false, false},
		{"欄が多すぎる", `<form>` + strings.Repeat("<input name=a>", maxFormFields+1) + `</form>`, -1, "", "", false, true},
		{"選択肢が多すぎる", `<form><select name=s>` + strings.Repeat("<option>a", maxSelectOptions+1) + `</select></form>`, -1, "", "", false, true},
		{"表の中で閉じたform", `<table><form action=/old></form><tr><td><input name=q value=1></table>`, -1, "https://h.test/old", "", false, false},
		{"表の中で閉じた後の欄", `<table><form action=/s><tr><td><input name=a value=1></form><td><input name=b value=2></table>`, -1, "https://h.test/s?a=1", "", false, false},
		{"表の中の2つのform", `<table><form action=/s><tr><td><input name=a value=1></form><form action=/t><td><input name=b value=2></form></table>`, -1, "https://h.test/s?a=1", "", false, false},
		{"dialogは送信しない", `<form method=dialog action=/s><button>x</button></form>`, 0, "", "", false, true},
		{"formmethod=dialog", `<form action=/s><button formmethod=dialog>x</button></form>`, 0, "", "", false, true},
		{"valueのない長い選択肢", `<form method=post><select name=s><option>` + strings.Repeat("a", 5000) + `</select></form>`, -1, "https://h.test/dir/page?x=1", "s=" + strings.Repeat("a", 5000), true, false},
		{"SVGの後の表のform", `<svg><datalist/></svg><table><form method=post action=/save><tr><td><input name=q value=1></form></table>`, -1, "https://h.test/save", "q=1", true, false},
		{"SVGの中に欄があり対応が分からない", `<table><form action=/s><tr><td><svg><input name=a></svg><input name=b></form></table>`, -1, "", "", false, true},
		{"template内の欄", `<form><template><input name=q></template></form>`, -1, "https://h.test/dir/page", "", false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			page := formPage(t, tt.src, nil)
			req, err := build(t, page, nil, FieldRef{0, tt.field})
			if (err != nil) != tt.fail {
				t.Fatalf("err = %v, req = %+v", err, req)
			}
			if err == nil && (strings.TrimSuffix(req.URL, "?") != tt.url || req.Body != tt.body || req.Post != tt.post || req.Confirm) {
				t.Errorf("got %+v", req)
			}
		})
	}
}

// 利用者が入れた文字は、アドレス欄と同じ基準で確認する。ページが用意した値と、パスワードの欄は対象にしない。
func TestFormConfirm(t *testing.T) {
	for text, want := range map[string]bool{
		"user:secret@example.com":         true,
		"bob: my secret @example.com":     true,
		"https://user:pass@example.com/":  true,
		"std::vector @ cppreference":      true,
		"alice@example.com":               false,
		"Help:Contents":                   false,
		"10:30 meeting":                   false,
		"https://example.com:8080/a?b=c1": false,
	} {
		for _, method := range []string{"get", "post"} {
			page := formPage(t, `<form method=`+method+`><input name=q></form>`, nil)
			req, err := build(t, page, FormValues{{0, 0}: {Text: text}}, FieldRef{0, -1})
			if err != nil || req.Confirm != want {
				t.Errorf("%s %q: %+v, %v", method, text, req, err)
			}
		}
	}
	page := formPage(t, `<form method=post><input type=hidden name=h value="a:b@c.test"><input type=password name=p></form>`, nil)
	if req, err := build(t, page, FormValues{{0, 1}: {Text: "x:y@z.test"}}, FieldRef{0, -1}); err != nil || req.Confirm {
		t.Errorf("%+v, %v", req, err)
	}
}

func TestFormInsecurePassword(t *testing.T) {
	for page, want := range map[string]bool{"http://router.test/": true, "http://192.168.0.1/": true, "http://localhost:8080/": false, "http://[::1]/": false, "https://h.test/": false} {
		u := mustURL(t, page)
		p, err := RenderPage(strings.NewReader(`<form method=post><input type=password name=p></form>`), u, RenderOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if req, err := BuildFormRequest(u, p.Forms, nil, FieldRef{0, -1}); err != nil || req.Insecure != want {
			t.Errorf("%s: %+v, %v", page, req, err)
		}
	}
}

// 長い base と多くのフォームを組み合わせても、送信先の保持量が際限なく増えない。
func TestFormResolveLimit(t *testing.T) {
	page := formPage(t, `<base href="https://h.test/`+strings.Repeat("a", 8000)+`/">`+strings.Repeat("<form action=x></form>", 5000), nil)
	total := 0
	for _, f := range page.Forms {
		if f.Action != nil {
			total += len(f.Action.String())
		}
	}
	if total == 0 || total > maxResolveBytes {
		t.Errorf("total = %d", total)
	}
	// base を使わないフォームは数えない
	page = formPage(t, `<base href="https://h.test/`+strings.Repeat("a", 8000)+`/">`+strings.Repeat("<form></form>", 1000)+`<form action="https://h.test/save"></form>`, nil)
	if last := page.Forms[len(page.Forms)-1]; last.Action == nil || last.Action.Path != "/save" {
		t.Errorf("最後のフォームの送信先 = %v", last.Action)
	}
}

// 画面に出ない欄を番号で操作できないようにする。
func TestHiddenFieldNumbers(t *testing.T) {
	page, err := RenderPage(strings.NewReader("<form><pre>"+strings.Repeat("x", 100)+"<input name=a>\n<input name=b></pre></form>"), nil, RenderOptions{Width: 40})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := page.Field(1); ok {
		t.Error("右端で切れた欄を操作できる")
	}
	if _, ok := page.Field(2); !ok {
		t.Error("見えている欄を操作できない")
	}
}

func TestFormPerformance(t *testing.T) {
	testenv.SkipTimingUnderRace(t)
	for name, src := range map[string]string{
		"欄の外の大量のinput": "<form>" + strings.Repeat("<div>", 400) + strings.Repeat("<input>", 50000),
		"大量のform":      strings.Repeat("<form><input name=a></form>", 150000),
		"表の中の大量のform":  "<table>" + strings.Repeat("<form><tr><td><input></form>", 50000) + "</table>",
		"大量のoption":    "<form><select name=s>" + strings.Repeat("<option>", 500000) + "</select></form>",
		"入れ子のbutton":   "<form>" + strings.Repeat("<button><table><tr><td>", 100) + strings.Repeat("x", 4<<20),
		"大きなtextarea":  "<form><textarea name=t>" + strings.Repeat("x", 4<<20) + "</textarea></form>",
	} {
		start := time.Now()
		formPage(t, src, nil)
		if d := time.Since(start); d > 5*time.Second {
			t.Errorf("%s: %v", name, d)
		}
	}
}

// 長い URL のページに送信先を省略したフォームが並んでも、URL を何度も組み立てない。
func TestFormDefaultActionPerformance(t *testing.T) {
	testenv.SkipTimingUnderRace(t)
	start := time.Now()
	_, err := RenderPage(strings.NewReader(strings.Repeat("<form></form>", 50000)), mustURL(t, "https://h.test/?q="+strings.Repeat("a", 64<<10)), RenderOptions{Width: 80})
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Errorf("%v", d)
	}
}

func FuzzForm(f *testing.F) {
	f.Add(`<table><form><tr><td><input name=q><select><option>a</table>`)
	f.Fuzz(func(t *testing.T, src string) {
		page, err := RenderPage(strings.NewReader(src), mustURL(t, "https://h.test/"), RenderOptions{ContentOnly: true, Width: 40})
		if err != nil {
			return
		}
		for i := range page.Forms {
			_, _ = BuildFormRequest(mustURL(t, "https://h.test/"), page.Forms, nil, FieldRef{i, -1})
		}
	})
}
