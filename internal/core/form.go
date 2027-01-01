package core

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/kujirahand/kt-browser/internal/i18n"
)

const (
	maxFormFields    = 500  // 1ページで扱う欄の数の上限。超えた欄のあるフォームは送信しない
	maxSelectOptions = 1000 // 1つの select で扱う選択肢の数の上限。超えたフォームは送信しない
	maxFieldRunes    = 200  // 欄の名前や値を画面に出す文字数の上限。送信する値は切り詰めない
	maxLabelBytes    = 4096 // ボタンの表示名として読むバイト数の上限（ボタンは入れ子にできるので、文字の読み直しを抑える）
)

// Form は <form>。Fields には hidden など画面に出ない欄も、文書の順にすべて入る。
type Form struct {
	Action     *url.URL // 送信先（フラグメントなし）。使えない送信先なら nil
	method     formMethod
	multipart  bool // enctype が multipart/form-data
	Fields     []Field
	Incomplete bool // 欄や選択肢が多すぎるか HTML が崩れていて、一部を読み取れなかった。送信すると内容が欠ける
}

// Field はフォームの欄。Name と Value は送信するため生のまま持つので、画面に出すときは Text を使う。
type Field struct {
	Name     string
	Type     string // input の type の値か、"textarea" "select"
	Value    string
	Label    string // ボタンの表示名
	Checked  bool   // checkbox と radio だけ
	Disabled bool
	ReadOnly bool
	Multiple bool // select だけ
	Options  []Option

	// 送信ボタンの formaction・formmethod・formenctype。指定がなければフォームのものを使う。
	hasAction bool
	action    *url.URL
	hasMethod bool
	method    formMethod
	hasType   bool
	multipart bool
}

type formMethod int

const (
	methodGet formMethod = iota
	methodPost
	methodDialog // 開いている <dialog> を閉じるだけで、何も送信しない
)

// Option は select の選択肢。
type Option struct {
	Value, Label       string
	Selected, Disabled bool
}

// FieldRef は欄の位置。文書全体で数えるので、表示の範囲（本文のみ・ページ全体）が変わっても同じ欄を指す。
type FieldRef struct {
	Form, Field int
}

// FieldValue は利用者が欄に入れた値。欄の種類に応じて、どれか1つだけを使う。
type FieldValue struct {
	Text    string // テキストの欄
	Checked bool   // checkbox と radio
	Option  int    // select で選んだ選択肢の位置
	// File は file の欄で選んだファイルの場所。ページが用意した値や、ほかの欄に入れた文字を、ファイルの場所として
	// 使わないよう、Text とは分ける。
	File string
}

// FormValues は利用者が変えた欄の値。変えていない欄は含めない。
type FormValues map[FieldRef]FieldValue

// Set は欄の値を変える。radio を選ぶと、同じ名前の他の radio を外す。
func (v FormValues) Set(forms []Form, ref FieldRef, value FieldValue) {
	v[ref] = value
	fields := forms[ref.Form].Fields
	f := fields[ref.Field]
	if f.Type != "radio" || !value.Checked || f.Name == "" {
		return
	}
	for i, other := range fields {
		if i != ref.Field && other.Type == "radio" && other.Name == f.Name {
			v[FieldRef{ref.Form, i}] = FieldValue{}
		}
	}
}

// IsSubmit は送信ボタンなら true を返す。
func (f *Field) IsSubmit() bool { return f.Type == "submit" || f.Type == "image" }

// IsText は利用者が文字を入れる欄なら true を返す。"date" や未知の種類も、文字の欄として扱う。
func (f *Field) IsText() bool {
	switch f.Type {
	case "hidden", "submit", "image", "reset", "button", "file", "checkbox", "radio", "select":
		return false
	}
	return true
}

// IsChecked は、利用者の操作を反映した checkbox・radio の状態を返す。
func (f *Field) IsChecked(v FormValues, ref FieldRef) bool {
	if value, ok := v[ref]; ok {
		return value.Checked
	}
	return f.Checked
}

// CurrentText は、利用者の入力を反映した文字の欄の値を返す。
func (f *Field) CurrentText(v FormValues, ref FieldRef) string {
	if value, ok := v[ref]; ok {
		return value.Text
	}
	return f.Value
}

// chosen は select で選択中の、無効でない選択肢の位置を返す。
func (f *Field) chosen(v FormValues, ref FieldRef) []int {
	if value, ok := v[ref]; ok {
		return []int{value.Option}
	}
	var chosen []int
	for i, o := range f.Options {
		if o.Selected && !o.Disabled {
			chosen = append(chosen, i)
		}
	}
	return chosen
}

// NextOption は select で、今の選択の次にある無効でない選択肢の位置を返す。最後まで来たら先頭に戻る。
func (f *Field) NextOption(v FormValues, ref FieldRef) (int, bool) {
	current := -1
	if chosen := f.chosen(v, ref); len(chosen) > 0 {
		current = chosen[0]
	}
	n := len(f.Options)
	for i := 1; i <= n; i++ {
		if next := (current + i) % n; !f.Options[next].Disabled {
			return next, true
		}
	}
	return 0, false
}

// FindOption は値か表示名が text の、無効でない選択肢の位置を返す。値が一致するものを優先する。
func (f *Field) FindOption(text string) (int, bool) {
	for _, get := range []func(Option) string{func(o Option) string { return o.Value }, func(o Option) string { return o.Label }} {
		if i := slices.IndexFunc(f.Options, func(o Option) bool { return !o.Disabled && get(o) == text }); i >= 0 {
			return i, true
		}
	}
	return 0, false
}

// DisplayName は画面に出せる形にした欄の名前を返す。
func (f *Field) DisplayName() string {
	if name := displayField(f.Name); name != "" {
		return name
	}
	return displayField(f.Type)
}

// fieldLabel は欄の番号の表示を返す。番号であることは色で分かるので、リンク番号と同じく括弧は付けない。
func fieldLabel(number int) string {
	return fmt.Sprintf("F%d", number)
}

// Text は番号 number の欄を画面に出す文字列を返す。例: "F1q: ____"、"F2[x] agree"、"F3[送信]"。
func (f *Field) Text(number int, v FormValues, ref FieldRef) string {
	tag := fieldLabel(number)
	mark := func(on bool, yes, no string) string {
		if on {
			return yes
		}
		return no
	}
	switch f.Type {
	case "submit", "image", "reset", "button":
		label := displayField(f.Label)
		if label == "" {
			label = map[string]string{"reset": i18n.T("リセット"), "button": i18n.T("ボタン")}[f.Type]
		}
		if label == "" {
			label = i18n.T("送信")
		}
		return tag + "[" + label + "]"
	case "checkbox":
		return tag + mark(f.IsChecked(v, ref), "[x] ", "[ ] ") + f.DisplayName()
	case "radio":
		// 同じ名前の radio は値でしか見分けられないので、値も出す
		s := tag + mark(f.IsChecked(v, ref), "(●) ", "(○) ") + f.DisplayName()
		if value := displayField(f.Value); value != "" {
			s += "=" + value
		}
		return s
	case "file":
		name := displayField(filepath.Base(v[ref].File))
		if v[ref].File == "" {
			name = i18n.T("（ファイル未選択）")
		}
		return tag + f.DisplayName() + ": " + name
	}
	value := ""
	if f.Type == "select" {
		var labels []string
		for _, i := range f.chosen(v, ref) {
			labels = append(labels, f.Options[i].Label)
			if len(labels) >= maxFieldRunes {
				break
			}
		}
		value = displayField(strings.Join(labels, ","))
	} else {
		value = f.CurrentText(v, ref)
		if f.Type == "password" {
			// 長さは利用者にだけ見える手がかりなので、入力できたことが分かるよう文字数ぶん出す
			value = strings.Repeat("●", min(len([]rune(value)), maxFieldRunes))
		}
		value = displayField(value)
	}
	if value == "" {
		value = "____"
	}
	return tag + f.DisplayName() + ": " + value
}

// displayField は欄の名前や値を、1行の表示を崩さない形にする。textarea の改行は "↵" にし、長いものは切り詰める。
func displayField(s string) string {
	var b strings.Builder
	n := 0
	for _, r := range strings.ReplaceAll(strings.TrimSpace(s), "\r\n", "\n") {
		if n >= maxFieldRunes {
			b.WriteRune('…')
			break
		}
		switch {
		case r == '\n' || r == '\r':
			r = '↵'
		case unicode.IsSpace(r):
			r = ' '
		case unicode.IsControl(r):
			continue
		}
		b.WriteRune(r)
		n++
	}
	return b.String()
}

// ---- 送信 ----

// FormRequest はフォームの送信内容。
type FormRequest struct {
	URL  string
	Post bool
	Body string // POST の本文（application/x-www-form-urlencoded）。Multipart なら空
	// Multipart は、Parts を multipart/form-data で送るなら true。ファイルは呼び出し側が読む。
	Multipart bool
	Parts     []FormPart
	// Confirm は、利用者が入れた文字に認証情報らしいものがあり、送信前に確認が必要なら true。
	Confirm bool
	// Insecure は、パスワードを暗号化せずに送ることになるので、送信前に確認が必要なら true。
	Insecure bool
}

// FormPart は送信する欄の1つ。
type FormPart struct {
	Name, Value string
	IsFile      bool
	File        string // IsFile のとき、選んだファイルの場所。選んでいなければ空
}

// BuildFormRequest は page から forms[ref.Form] を送信する内容を作る。
// ref.Field は押した送信ボタンの位置で、-1 ならブラウザーで Enter を押したときと同じく最初の送信ボタンを使う。
func BuildFormRequest(page *url.URL, forms []Form, values FormValues, ref FieldRef) (FormRequest, error) {
	form := &forms[ref.Form]
	if form.Incomplete {
		return FormRequest{}, i18n.Error("欄を正しく読み取れなかったフォームのため送信できません")
	}
	if ref.Field < 0 {
		ref.Field = slices.IndexFunc(form.Fields, func(f Field) bool { return f.IsSubmit() })
		if ref.Field >= 0 && form.Fields[ref.Field].Disabled {
			// 次の有効なボタンは「削除」かもしれないので、代わりに選ばない。ブラウザーも送信しない
			return FormRequest{}, i18n.Error("最初の送信ボタンが無効のため送信しません。送信ボタンを選んでください")
		}
	}
	action, method, multipart := form.Action, form.method, form.multipart
	if ref.Field >= 0 {
		if button := &form.Fields[ref.Field]; button.IsSubmit() {
			if button.hasAction {
				action = button.action
			}
			if button.hasMethod {
				method = button.method
			}
			if button.hasType {
				multipart = button.multipart
			}
		}
	}
	if method == methodDialog {
		return FormRequest{}, i18n.Error("画面の部品を閉じるだけのフォームのため送信しません")
	}
	post := method == methodPost
	if action == nil {
		return FormRequest{}, i18n.Error("フォームの送信先が正しくないため送信できません")
	}
	u := *action
	insecure := false
	for i := range form.Fields {
		f := &form.Fields[i]
		if f.Type == "file" && !f.Disabled && f.Name != "" && values[FieldRef{ref.Form, i}].File != "" {
			if !post || !multipart { // ブラウザーはファイル名だけを送るが、内容も送ったと誤解しやすい
				return FormRequest{}, i18n.Error("ファイルの内容を送れない形式のフォームのため送信しません。ファイルの選択を解除してください")
			}
			if page == nil || (page.Scheme == "https" && u.Scheme != "https") {
				return FormRequest{}, i18n.Error("ファイルが暗号化されない送信先（http）のため送信できません")
			}
		}
		if f.Type != "password" || f.Disabled || f.Name == "" {
			continue
		}
		if !post {
			// "/login?user=bob&pass=secret" のように、履歴やサーバーの記録に残ってしまう
			return FormRequest{}, i18n.Error("パスワードが URL に入るため、GET のフォームは送信できません")
		}
		if page == nil || (page.Scheme == "https" && u.Scheme != "https") {
			return FormRequest{}, i18n.Error("パスワードが暗号化されない送信先（http）のため送信できません")
		}
		insecure = u.Scheme != "https" && !isLoopback(u.Hostname())
	}

	parts, typed := form.encode(values, ref)
	req := FormRequest{Post: post, Insecure: insecure, Confirm: slices.ContainsFunc(typed, SuspiciousText)}
	if post {
		req.URL = u.String()
		if multipart {
			req.Multipart, req.Parts = true, parts
		} else {
			req.Body = urlEncode(parts)
		}
		return req, nil
	}
	// 送信先のパスはページが用意したもので、利用者に確認しても判断できないので、リンクと同じく拒否する
	u.RawQuery, u.ForceQuery = "", false
	if err := CheckURLCredentials(&u, false); err != nil {
		return FormRequest{}, err
	}
	u.RawQuery = urlEncode(parts)
	if err := CheckURLCredentials(&u, false); err != nil {
		req.Confirm = true
	}
	req.URL = u.String()
	return req, nil
}

// isLoopback は、通信が端末の外に出ないホストなら true を返す。
func isLoopback(host string) bool {
	ip := net.ParseIP(host)
	return strings.EqualFold(host, "localhost") || (ip != nil && ip.IsLoopback())
}

// encode は HTML の「成功するコントロール」の規則で送信する内容と、利用者が入れた文字（パスワードを除く）を返す。
func (form *Form) encode(values FormValues, ref FieldRef) (parts []FormPart, typed []string) {
	add := func(name, value string) {
		parts = append(parts, FormPart{Name: crlf(name), Value: crlf(value)})
	}
	for i := range form.Fields {
		f := &form.Fields[i]
		if f.Disabled {
			continue
		}
		at := FieldRef{ref.Form, i}
		if f.Type == "image" {
			if i == ref.Field { // 押した位置を送る決まり。端末では位置がないので左上とする
				prefix := ""
				if f.Name != "" {
					prefix = f.Name + "."
				}
				add(prefix+"x", "0")
				add(prefix+"y", "0")
			}
			continue
		}
		if f.Name == "" {
			continue
		}
		switch f.Type {
		case "reset", "button":
		case "file":
			file := values[at].File
			if file != "" {
				typed = append(typed, filepath.Base(file))
			}
			parts = append(parts, FormPart{Name: crlf(f.Name), IsFile: true, File: file})
		case "submit":
			if i == ref.Field {
				add(f.Name, f.Value)
			}
		case "checkbox", "radio":
			if f.IsChecked(values, at) {
				add(f.Name, f.Value)
			}
		case "select":
			for _, o := range f.chosen(values, at) {
				add(f.Name, f.Options[o].Value)
			}
		case "hidden":
			if strings.EqualFold(f.Name, "_charset_") { // 送信する文字コードを知らせる欄
				add(f.Name, "UTF-8")
				continue
			}
			add(f.Name, f.Value)
		default:
			text := f.CurrentText(values, at)
			if _, ok := values[at]; ok && f.Type != "password" {
				typed = append(typed, text)
			}
			add(f.Name, text)
		}
	}
	return parts, typed
}

// urlEncode は application/x-www-form-urlencoded の形にする。ファイルの欄は、選んでいないときだけここに来るので省く。
func urlEncode(parts []FormPart) string {
	var b strings.Builder
	for _, p := range parts {
		if p.IsFile {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('&')
		}
		b.WriteString(url.QueryEscape(p.Name))
		b.WriteByte('=')
		b.WriteString(url.QueryEscape(p.Value))
	}
	return b.String()
}

// SuspiciousText は、利用者が欄に入れた文字が認証情報らしいなら true を返す。アドレス欄の入力と同じ基準で判定する。
// ただし "https://user:password@host/" も、アドレス欄と違って閲覧先への認証には使われず、そのまま送られるので含める。
func SuspiciousText(s string) bool {
	return containsDecodedCredentials(s) || ambiguousScope(s)
}

// crlf は送信する文字列の改行を、HTML の決まりどおり CRLF に揃える。
func crlf(s string) string {
	if !strings.ContainsAny(s, "\r\n") {
		return s
	}
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	return strings.ReplaceAll(s, "\n", "\r\n")
}

// ---- HTML からの読み取り ----

// formCollector は文書全体のフォームと欄を集める。
type formCollector struct {
	page, base *url.URL
	baseLen    int
	forms      []Form
	index      map[*html.Node]int // form 要素から forms の添字
	ids        map[string]int     // form の id から forms の添字
	refs       map[*html.Node]FieldRef
	radios     map[radioGroup]int // 選択中の radio の位置
	count      int

	src          []byte
	loose        map[int]int // 表の直下で中身がなくなったフォームの添字と、これから結び付ける欄の数
	pageAction   *url.URL    // action を省略したフォームの送信先
	resolveBytes int         // 送信先の解決に使った base と action のバイト数の累計
}

type radioGroup struct {
	form int
	name string
}

// collectForms は doc のフォームと、欄の要素から FieldRef への対応を返す。
func collectForms(src []byte, doc *html.Node, page, base *url.URL) ([]Form, map[*html.Node]FieldRef) {
	c := &formCollector{src: src, page: page, base: base,
		index: map[*html.Node]int{}, ids: map[string]int{}, refs: map[*html.Node]FieldRef{}, radios: map[radioGroup]int{}}
	if base != nil && page != nil {
		c.baseLen = len(base.String())
	}
	if page != nil {
		c.pageAction = usableAction(*page)
	}
	c.addForms(doc, 0)
	if len(c.forms) > 0 {
		c.addFields(doc, 0, -1, false)
	}
	return c.forms, c.refs
}

func (c *formCollector) addForms(n *html.Node, depth int) {
	if depth >= maxDepth || n.DataAtom == atom.Template {
		return
	}
	if n.Type == html.ElementNode && n.DataAtom == atom.Form && n.Namespace == "" {
		c.index[n] = len(c.forms)
		if id, _ := attr(n, "id"); id != "" {
			if _, ok := c.ids[id]; !ok {
				c.ids[id] = len(c.forms)
			}
		}
		action, _ := attr(n, "action")
		method, _ := attr(n, "method")
		enctype, _ := attr(n, "enctype")
		c.forms = append(c.forms, Form{Action: c.action(action), method: parseMethod(method), multipart: isMultipart(enctype)})
	}
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		c.addForms(child, depth+1)
	}
}

// parseMethod は method と formmethod を読む。正しくない値は、HTML の決まりで GET として扱う。
func parseMethod(s string) formMethod {
	switch strings.ToLower(s) {
	case "post":
		return methodPost
	case "dialog":
		return methodDialog
	}
	return methodGet
}

// isMultipart は enctype と formenctype を読む。text/plain は区切りがあいまいで読み取れないサーバーが多いので、
// 省略したときと同じ application/x-www-form-urlencoded とみなす。
func isMultipart(s string) bool { return strings.EqualFold(s, "multipart/form-data") }

// addFields は n の中の欄を集める。form は n を囲むフォーム（なければ -1）、disabled は無効な fieldset の中なら true。
func (c *formCollector) addFields(n *html.Node, depth, form int, disabled bool) {
	if depth >= maxDepth || n.DataAtom == atom.Template || n.DataAtom == atom.Datalist { // datalist の中の欄は送信されない
		return
	}
	if n.Type == html.ElementNode && n.Namespace == "" {
		switch n.DataAtom {
		case atom.Form:
			form = c.index[n]
		case atom.Input, atom.Textarea, atom.Select, atom.Button:
			c.addField(n, form, disabled)
			return
		}
	}
	var legend *html.Node
	fieldsetDisabled := false
	if n.DataAtom == atom.Fieldset {
		_, fieldsetDisabled = attr(n, "disabled")
	}
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		off := disabled || fieldsetDisabled
		if fieldsetDisabled && legend == nil && child.DataAtom == atom.Legend {
			legend, off = child, disabled // 最初の legend の中の欄は無効にならない
		}
		c.addFields(child, depth+1, form, off)
		// "<table><form><tr><td><input>" の form は、パーサーでは中身のない要素になる。古いページに多いので、
		// 同じ表の以降の欄を、</form> までにあった数だけそのフォームのものとみなす
		if i, ok := c.index[child]; ok && form < 0 && child.FirstChild == nil && isTableContext(n.DataAtom) {
			form = i
		}
	}
}

func (c *formCollector) addField(n *html.Node, form int, disabled bool) {
	id, explicit := attr(n, "form")
	if explicit {
		i, found := c.ids[id]
		if !found {
			return
		}
		form = i
	}
	if form < 0 {
		return
	}
	if left, ok := c.looseFields()[form]; ok && !explicit {
		if left == 0 {
			return
		}
		c.loose[form]--
	}
	target := &c.forms[form]
	if c.count >= maxFormFields {
		target.Incomplete = true
		return
	}
	c.count++
	f := c.readField(n, target)
	if disabled {
		f.Disabled = true
	}
	ref := FieldRef{form, len(target.Fields)}
	if f.Type == "radio" && f.Checked && f.Name != "" {
		// 同じ名前の radio が複数選ばれていたら、最後のものだけを残す
		group := radioGroup{form, f.Name}
		if i, ok := c.radios[group]; ok {
			target.Fields[i].Checked = false
		}
		c.radios[group] = ref.Field
	}
	target.Fields = append(target.Fields, f)
	c.refs[n] = ref
}

// looseFields は、表の直下で中身がなくなったフォームごとに、<form> から </form> までにある欄の数を返す。
// 木からは </form> の位置が分からないので、元の HTML を読み直して数える。
// 「<table><form></form><tr><td><input>」の、フォームが閉じた後の欄を送信しないため。
func (c *formCollector) looseFields() map[int]int {
	if c.loose != nil {
		return c.loose
	}
	c.loose = map[int]int{}
	counts, ok := countFormFields(c.src)
	for n, i := range c.index {
		if n.FirstChild == nil && n.Parent != nil && isTableContext(n.Parent.DataAtom) {
			if ok && len(counts) == len(c.forms) {
				c.loose[i] = counts[i]
			} else { // どの欄がフォームの中か分からないので、欠けた内容を送るより、送信しない
				c.loose[i] = 0
				c.forms[i].Incomplete = true
			}
		}
	}
	return c.loose
}

// countFormFields は HTML に現れるフォームの順に、中にある欄の数を返す。SVG や MathML の中では要素の扱いが変わり、
// 閉じ忘れると終わりの位置も分からないので、その中にフォームや欄が現れたら false を返す。
func countFormFields(src []byte) ([]int, bool) {
	var counts []int
	open := false
	foreign := 0                   // 開いている svg と math の数
	skipped := map[atom.Atom]int{} // 開いている template と datalist の数。中の欄は addFields も集めない
	z := html.NewTokenizer(bytes.NewReader(src))
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			return counts, errors.Is(z.Err(), io.EOF)
		}
		if tt != html.StartTagToken && tt != html.EndTagToken && tt != html.SelfClosingTagToken {
			continue
		}
		name, more := z.TagName()
		start := tt != html.EndTagToken
		switch a := atom.Lookup(name); {
		case a == atom.Svg || a == atom.Math:
			if tt == html.StartTagToken {
				foreign++
			} else if !start {
				foreign = max(foreign-1, 0)
			}
		case foreign > 0:
			if a == atom.Form || a == atom.Input || a == atom.Textarea || a == atom.Select || a == atom.Button {
				return nil, false
			}
		case (a == atom.Template || a == atom.Datalist) && start:
			skipped[a]++
		case a == atom.Template || a == atom.Datalist:
			skipped[a] = max(skipped[a]-1, 0)
		case skipped[atom.Template] > 0 || (skipped[atom.Datalist] > 0 && a != atom.Form):
		case a == atom.Form && start:
			if !open { // form の中の form は無視される
				open = true
				counts = append(counts, 0)
			}
		case a == atom.Form:
			open = false
		case open && start && (a == atom.Input || a == atom.Textarea || a == atom.Select || a == atom.Button):
			explicit := false // form 属性でフォームを指定した欄は、位置によらず結び付くので数えない
			for more && !explicit {
				var key []byte
				key, _, more = z.TagAttr()
				explicit = string(key) == "form"
			}
			if !explicit {
				counts[len(counts)-1]++
			}
		}
	}
}

func (c *formCollector) readField(n *html.Node, form *Form) Field {
	var f Field
	f.Name, _ = attr(n, "name")
	_, f.Disabled = attr(n, "disabled")
	_, f.ReadOnly = attr(n, "readonly")
	switch n.DataAtom {
	case atom.Textarea:
		f.Type = "textarea"
		f.Value = nodeText(n, -1) // 先頭の改行は HTML パーサーが除いている
		return f
	case atom.Select:
		f.Type = "select"
		_, f.Multiple = attr(n, "multiple")
		if !readOptions(n, &f) {
			form.Incomplete = true
		}
		return f
	}

	value, hasValue := attr(n, "value")
	f.Value = value
	kind, _ := attr(n, "type")
	f.Type = strings.ToLower(kind)
	if n.DataAtom == atom.Button {
		if f.Type != "reset" && f.Type != "button" {
			f.Type = "submit"
		}
		f.Label = nodeText(n, maxLabelBytes)
	} else {
		switch f.Type {
		case "":
			f.Type = "text"
		case "submit", "reset", "button":
			f.Label = value
		case "image":
			f.Label, _ = attr(n, "alt")
		case "file":
			f.Value = "" // ページは、送信するファイルを決められない
		case "checkbox", "radio":
			_, f.Checked = attr(n, "checked")
			if !hasValue {
				f.Value = "on"
			}
		}
	}
	if f.IsSubmit() {
		if action, ok := attr(n, "formaction"); ok {
			f.hasAction, f.action = true, c.action(action)
		}
		if method, ok := attr(n, "formmethod"); ok {
			f.hasMethod, f.method = true, parseMethod(method)
		}
		if enctype, ok := attr(n, "formenctype"); ok {
			f.hasType, f.multipart = true, isMultipart(enctype)
		}
	}
	return f
}

// readOptions は select の選択肢を読む。多すぎて読み捨てたら false を返す。
func readOptions(sel *html.Node, f *Field) bool {
	complete := true
	selected := -1
	var walk func(n *html.Node, depth int, disabled bool)
	walk = func(n *html.Node, depth int, disabled bool) {
		if depth >= maxDepth || !complete {
			return
		}
		for c := n.FirstChild; c != nil && complete; c = c.NextSibling {
			_, off := attr(c, "disabled")
			if c.DataAtom != atom.Option {
				walk(c, depth+1, disabled || (off && c.DataAtom == atom.Optgroup))
				continue
			}
			if len(f.Options) >= maxSelectOptions {
				complete = false
				return
			}
			o := Option{Label: collapseSpaces(nodeText(c, -1)), Disabled: disabled || off}
			var ok bool
			if o.Value, ok = attr(c, "value"); !ok {
				o.Value = o.Label
			}
			_, o.Selected = attr(c, "selected")
			if o.Selected && !f.Multiple {
				if selected >= 0 { // 1つだけ選べる select では、最後の selected が選ばれる
					f.Options[selected].Selected = false
				}
				selected = len(f.Options)
			}
			f.Options = append(f.Options, o)
		}
	}
	walk(sel, 0, false)
	if size, _ := attr(sel, "size"); !f.Multiple && selected < 0 && (size == "" || size == "0" || size == "1") {
		// 何も選ばれていなければ、最初の無効でない選択肢が選ばれる。一覧で表示する select（size が2以上）では選ばれない
		if i := slices.IndexFunc(f.Options, func(o Option) bool { return !o.Disabled }); i >= 0 {
			f.Options[i].Selected = true
		}
	}
	return complete
}

// collapseSpaces は HTML の空白だけをまとめる。送信する値になるので、"New&nbsp;York" の改行しない空白は残す。
func collapseSpaces(s string) string {
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune(" \t\n\r\f", r) }), " ")
}

// nodeText は n の中の文字をつなげて返す。画像は alt を使う。limit が0以上なら、そのバイト数に達したところで打ち切る。
func nodeText(n *html.Node, limit int) string {
	var b strings.Builder
	var walk func(n *html.Node, depth int)
	walk = func(n *html.Node, depth int) {
		if depth >= maxDepth {
			return
		}
		for c := n.FirstChild; c != nil && (limit < 0 || b.Len() < limit); c = c.NextSibling {
			switch {
			case c.Type == html.TextNode:
				text := c.Data
				if limit >= 0 && b.Len()+len(text) > limit {
					text = strings.ToValidUTF8(text[:limit-b.Len()], "")
				}
				b.WriteString(text)
			case c.DataAtom == atom.Img:
				alt, _ := attr(c, "alt")
				b.WriteString(alt)
			default:
				walk(c, depth+1)
			}
		}
	}
	walk(n, 0)
	return b.String()
}

// action は送信先を絶対 URL にする。省略か空ならページ自身の URL とする（<base> には従わない）。
// リンクと同じく、ページが指定した認証情報は使わず、認証情報らしいものを含む相対 URL は拒否する。
func (c *formCollector) action(raw string) *url.URL {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return c.pageAction // 長い URL のページにフォームが大量に並んでも、1度だけ調べる
	}
	if len(raw) > maxURLBytes || c.page == nil {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil
	}
	// "x" だけの action が大量に並ぶと、長い base の写しがその数だけ作られるので、リンクと同じ上限を設ける
	c.resolveBytes += len(raw)
	if !u.IsAbs() {
		c.resolveBytes += c.baseLen
	}
	if c.resolveBytes > maxResolveBytes {
		return nil
	}
	if !u.IsAbs() {
		u.User = nil
		u = c.base.ResolveReference(u)
		if CheckURLCredentials(u, false) != nil {
			return nil
		}
	}
	return usableAction(*u)
}

// usableAction は認証情報とフラグメントを除いた送信先を返す。http・https として使えなければ nil を返す。
func usableAction(u url.URL) *url.URL {
	u.User, u.Fragment, u.RawFragment = nil, "", ""
	if ValidateURL(&u) != nil || !IsNavigableScheme(u.Scheme) || len(u.String()) > maxURLBytes {
		return nil
	}
	return &u
}
