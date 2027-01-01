package core

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestVisitsRoundTrip(t *testing.T) {
	now := time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)
	var list []Visit
	for i := range MaxVisits + 2 {
		list = AddVisit(list, Visit{Time: now, URL: fmt.Sprintf("https://h.test/%d?a=1&b", i), Title: "題名 \"<b>\""})
	}
	list = AddVisit(list, Visit{Time: now, URL: "https://h.test/5?a=1&b", Title: "新"})
	if len(list) != MaxVisits || list[0].URL != "https://h.test/2?a=1&b" || list[len(list)-1].Title != "新" {
		t.Fatalf("件数 = %d, 先頭 = %v, 末尾 = %v", len(list), list[0], list[len(list)-1])
	}
	body, err := FormatVisits(list)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseVisits(body)
	if err != nil || len(got) != len(list) || got[0].Title != list[0].Title || got[0].URL != list[0].URL || !got[0].Time.Equal(now) {
		t.Errorf("読み直した内容 = %v, %v", got[:1], err)
	}
	for _, bad := range []string{"# Netscape HTTP Cookie File\n", "{}\n", `{"time":"2027-01-01T00:00:00Z","url":"https://h.test/"}` + "\n{"} {
		if _, err := ParseVisits([]byte(bad)); err == nil {
			t.Errorf("%q を読んだ", bad)
		}
	}
}

func TestSearchVisits(t *testing.T) {
	list := []Visit{
		{URL: "https://go.test/doc", Title: "Go 言語"},
		{URL: "https://wiki.test/%E8%A8%80%E8%AA%9E", Title: "Wiki"},
		{URL: "https://h.test/100%", Title: "other"},
	}
	for query, want := range map[string]string{"": "other,Wiki,Go 言語", "言語": "Wiki,Go 言語", " GO　言語 ": "Go 言語", "GO.test": "Go 言語", "100%": "other", "none": ""} {
		var got []string
		for _, v := range SearchVisits(list, query) {
			got = append(got, v.Title)
		}
		if strings.Join(got, ",") != want {
			t.Errorf("%q = %v", query, got)
		}
	}
}

func TestRecordableURL(t *testing.T) {
	for raw, want := range map[string]bool{
		"https://h.test/":                                      true,
		"https://h.test/wiki/Help:Contents?x=1#y":              true,
		"https://h.test/wiki/Special:Search?search=go+1.27":    true,
		"https://h.test/?q=12:30+%E6%9D%B1%E4%BA%AC":           true,
		"https://h.test/?q=localhost:8080":                     true,
		"https://h.test/?mail=alice@example.com":               true,
		"https://h.test/?next=https%3A%2F%2Fa.test%2F%3Fp%3D1": true,
		"https://h.test/token/password?tokens=3&token=":        true,
		"https://h.test/?code=7203&key=a&assignment=2":         true,

		"https://bob@h.test/":                                        false,
		"https://bob:secret@h.test/":                                 false,
		"https://h.test/?u=https://bob:secret@b.test/":               false,
		"https://h.test/?q=bob%3A+my+secret+%40example.com":          false,
		"https://h.test/?bob%3A+my+secret+%40example.com":            false,
		"https://h.test/?a=1&access_token=abc":                       false,
		"https://h.test/?user%5Bpassword%5D=abc":                     false,
		"https://h.test/?X-Amz-Signature=abc":                        false,
		"https://h.test/a;jsessionid=abc":                            false,
		"https://h.test/#id_token=abc":                               false,
		"https://h.test/?next=https%3A%2F%2Fa.test%2F%3Ftoken%3Dabc": false,
		"https://h.test/?x=%zz":                                      false,
	} {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if got := RecordableURL(u); got != want {
			t.Errorf("%s = %v", raw, got)
		}
	}
}

func TestParseSaveHistory(t *testing.T) {
	for _, c := range []struct {
		src       string
		want, bad bool
	}{
		{"", true, false},
		{"[ui]\nsave_history = false # comment\n", false, false},
		{"[ui]\nsave_history = true\n", true, false},
		{"ui.save_history = false\n", false, false},
		{"[http]\nsave_history = false\n", true, false},
		{"[ui]\nsave_history = 0\n", false, true},
		{"[ui\nsave_history = false\n", false, true}, // 指定を読み取れない
		{"[ui\n", true, false},
	} {
		if got, err := ParseSaveHistory(c.src); got != c.want || (err != nil) != c.bad {
			t.Errorf("%q: %v, %v", c.src, got, err)
		}
	}
}
