package core

import (
	"reflect"
	"strings"
	"testing"
)

func TestBuildMultipartRequest(t *testing.T) {
	src := `<form method=post enctype="Multipart/Form-Data" action=/up><input name=q value="ab"><input type=file name=f value="/etc/passwd"><input type=file name=off disabled><input type=file>
<button name=b value=1>送信</button><button formenctype="application/x-www-form-urlencoded" name=b value=2>別</button></form>`
	page, err := RenderPage(strings.NewReader(src), mustURL(t, "https://h.test/"), RenderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	u := mustURL(t, "https://h.test/")
	file := FieldRef{0, 1}
	build := func(values FormValues, button int) (FormRequest, error) {
		return BuildFormRequest(u, page.Forms, values, FieldRef{0, button})
	}
	// 選んでいない欄は、ページが value で指定しても空のまま送る
	req, err := build(nil, -1)
	want := []FormPart{{Name: "q", Value: "ab"}, {Name: "f", IsFile: true}, {Name: "b", Value: "1"}}
	if err != nil || !req.Post || !req.Multipart || req.Body != "" || !reflect.DeepEqual(req.Parts, want) {
		t.Errorf("%+v, %v", req, err)
	}
	// ファイルの欄に文字が入っていても、場所としては使わない
	if req, err = build(FormValues{file: {Text: "/etc/passwd"}}, -1); err != nil || req.Parts[1].File != "" {
		t.Errorf("%+v, %v", req, err)
	}
	if req, err = build(FormValues{file: {File: "/tmp/a.txt"}}, -1); err != nil || req.Parts[1].File != "/tmp/a.txt" || req.Confirm {
		t.Errorf("%+v, %v", req, err)
	}
	if req, err = build(FormValues{file: {File: "/tmp/bob:secret@host"}}, -1); err != nil || !req.Confirm {
		t.Errorf("認証情報らしいファイル名: %+v, %v", req, err)
	}
	// ボタンが urlencoded を指定したら、内容を送れないので、選んだファイルがあれば断る
	if req, err = build(nil, 5); err != nil || req.Multipart || req.Body != "q=ab&b=2" {
		t.Errorf("formenctype: %+v, %v", req, err)
	}
	if req, err = build(FormValues{file: {File: "/tmp/a.txt"}}, 5); err == nil {
		t.Errorf("formenctype: %+v", req)
	}
}

func TestFileNeedsSafeForm(t *testing.T) {
	for src, ok := range map[string]bool{
		`<form method=post enctype=multipart/form-data><input type=file name=f></form>`:                        true,
		`<form method=post><input type=file name=f></form>`:                                                    false,
		`<form enctype=multipart/form-data><input type=file name=f></form>`:                                    false,
		`<form method=post enctype=multipart/form-data action=http://h.test/><input type=file name=f></form>`:  false,
		`<form method=post enctype=multipart/form-data action=https://x.test/><input type=file name=f></form>`: true,
	} {
		page, err := RenderPage(strings.NewReader(src), mustURL(t, "https://h.test/"), RenderOptions{})
		if err != nil {
			t.Fatal(err)
		}
		_, err = BuildFormRequest(mustURL(t, "https://h.test/"), page.Forms, FormValues{{0, 0}: {File: "/tmp/a"}}, FieldRef{0, -1})
		if (err == nil) != ok {
			t.Errorf("%s: %v", src, err)
		}
		if _, err = BuildFormRequest(mustURL(t, "https://h.test/"), page.Forms, nil, FieldRef{0, -1}); err != nil {
			t.Errorf("選ばない場合 %s: %v", src, err)
		}
	}
}
