package app

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/gdamore/tcell/v2"

	"github.com/kujirahand/kt-browser/internal/core"
	"github.com/kujirahand/kt-browser/internal/i18n"
)

// maxFieldRunes はフォームの欄を編集するときの最大文字数。textarea には長い文章が入っていることがあるので、
// URL の入力欄より長くする。
const maxFieldRunes = 65536

// field は画面に出ている番号 number の欄を返す。なければ状態欄にエラーを出す。
func (a *App) field(number int) (core.FieldRef, *core.Field, bool) {
	if a.page != nil {
		if ref, ok := a.page.Field(number); ok {
			return ref, &a.page.Forms[ref.Form].Fields[ref.Field], true
		}
	}
	a.setError(i18n.T("欄の番号 F%d はありません", number))
	return core.FieldRef{}, nil, false
}

// startFieldNumber は f キーで、欄の番号の入力を始める。
func (a *App) startFieldNumber() {
	if a.page == nil || a.page.MaxField() == 0 {
		a.setError(i18n.T("このページに入力できる欄はありません"))
		return
	}
	a.digits = "F"
	a.setStatus(i18n.T("欄の番号: %s_", a.digits))
}

// handleFieldNumberKey は f に続くキーを処理する。欄の番号は "F1" のように桁をそろえずに表示するので、
// 桁数では終わりが分からない。続きの番号がありえなければすぐに操作し、12個の欄がある画面の "1" のように
// 10〜12 とも取れるときは、次の数字か Enter を待つ。
func (a *App) handleFieldNumberKey(ev *tcell.EventKey) {
	d, isDigit := digitOf(ev)
	if !isDigit && (ev.Key() != tcell.KeyEnter || a.digits == "F") {
		a.cancelDigits()
		return
	}
	if isDigit {
		a.digits += string(d)
	}
	n, _ := strconv.Atoi(a.digits[1:]) // 欄の数より大きくなる前に操作するので、桁あふれしない
	if isDigit && n > 0 && n*10 <= a.page.MaxField() {
		a.setStatus(i18n.T("欄の番号: %s_（Enter で確定）", a.digits))
		return
	}
	a.setStatus("")
	a.activateField(n)
}

// activateField は欄をクリックしたとき（":F1" と入力したとき）の操作をする。
// 文字の欄は編集行を開き、checkbox・radio・select は値を切り替え、送信ボタンは送信する。
func (a *App) activateField(number int) {
	ref, f, ok := a.field(number)
	a.leaveInput() // 別の欄を編集中なら取り消す
	if !ok || !a.editable(number, f) {
		return
	}
	switch {
	case f.IsSubmit():
		a.submit(ref)
	case f.IsText():
		a.editField(number, ref, f)
	case f.Type == "checkbox":
		a.setField(number, ref, core.FieldValue{Checked: !f.IsChecked(a.formValues, ref)})
	case f.Type == "radio":
		a.setField(number, ref, core.FieldValue{Checked: true})
	case f.Type == "select" && f.Multiple:
		a.setError(i18n.T("複数選択の欄は変更できません（今の選択のまま送信できます）"))
	case f.Type == "select":
		next, ok := f.NextOption(a.formValues, ref)
		if !ok {
			a.setError(i18n.T("F%d には選べる項目がありません", number))
			return
		}
		a.setField(number, ref, core.FieldValue{Option: next})
	case f.Type == "file":
		a.editFile(number, ref, f)
	default: // reset と button
		a.setError(i18n.T("F%d のボタンには対応していません", number))
	}
}

func (a *App) editable(number int, f *core.Field) bool {
	switch {
	case f.Disabled:
		a.setError(i18n.T("F%d は無効な欄です", number))
		return false
	case f.ReadOnly && f.IsText():
		a.setError(i18n.T("F%d は読み取り専用です", number))
		return false
	}
	return true
}

// setField は欄の値を変えて描き直す。
func (a *App) setField(number int, ref core.FieldRef, value core.FieldValue) {
	if a.formValues == nil {
		a.formValues = core.FormValues{}
	}
	a.formValues.Set(a.page.Forms, ref, value)
	a.setStatus(i18n.T("F%d を変更しました", number))
	a.rerender()
}

func (a *App) editField(number int, ref core.FieldRef, f *core.Field) {
	value := []rune(f.CurrentText(a.formValues, ref))
	if len(value) > maxFieldRunes {
		a.setError(i18n.T("F%d は %d 文字を超えるため編集できません", number, maxFieldRunes))
		return
	}
	if f.Type == "textarea" {
		a.openEditor(number, ref, fmt.Sprintf("F%d %s", number, f.DisplayName()), string(value))
		return
	}
	a.enterInput(modeField)
	if a.mode != modeField {
		return
	}
	a.editing, a.editLabel = ref, fmt.Sprintf("F%d %s", number, f.DisplayName())
	a.input, a.cursor = value, len(value)
	a.setStatus(i18n.T("Enter で確定、Esc で取り消し"))
	if a.onStartPage() || a.onVisits() {
		a.setStatus(i18n.T("Enter で検索、Esc で取り消し"))
	}
}

func (a *App) commitField(text string) {
	ref := a.editing
	a.leaveInput()
	if f := &a.page.Forms[ref.Form].Fields[ref.Field]; f.Type == "file" {
		a.chooseFile(ref, f, text)
		return
	}
	if a.formValues == nil {
		a.formValues = core.FormValues{}
	}
	a.formValues.Set(a.page.Forms, ref, core.FieldValue{Text: text})
	a.setStatus("")
	a.rerender()
	// 起動画面と閲覧履歴の欄は検索ボックスだけなので、送信ボタンを押さなくても検索する。閲覧履歴は、空にすると絞り込みをやめる
	if a.onStartPage() && strings.TrimSpace(text) != "" || a.onVisits() {
		a.submit(core.FieldRef{Form: ref.Form, Field: -1})
	}
}

// fillField は ":fill F1 値" を実行する。値には秘密が含まれうるので、メッセージに出さない。
func (a *App) fillField(number int, text string) {
	ref, f, ok := a.field(number)
	if !ok || !a.editable(number, f) {
		return
	}
	switch {
	case f.Type == "password":
		// コマンドの入力欄は伏字にならない
		a.setError(i18n.T("パスワードは :F%d か、欄のクリックで入力してください", number))
	case f.IsText():
		a.setField(number, ref, core.FieldValue{Text: text})
	case f.Type == "select" && !f.Multiple:
		option, ok := f.FindOption(text)
		if !ok {
			a.setError(i18n.T("F%d にその項目はありません", number))
			return
		}
		a.setField(number, ref, core.FieldValue{Option: option})
	case f.Type == "file":
		a.chooseFile(ref, f, text)
	default:
		a.setError(i18n.T("F%d に値は入れられません（:F%d で操作できます）", number, number))
	}
}

// submitForm は画面に出ている n 番目のフォームを送信する。
func (a *App) submitForm(n int) {
	var forms []int
	if a.page != nil {
		forms = a.page.ShownForms()
	}
	switch {
	case len(forms) == 0:
		a.setError(i18n.T("送信できるフォームがありません"))
	case n > len(forms):
		a.setError(i18n.T("%d 番目のフォームはありません", n))
	default:
		a.submit(core.FieldRef{Form: forms[n-1], Field: -1})
	}
}

// submit はフォームを送信する。入力した文字に認証情報らしいものがあれば、アドレス欄と同じく先に確認する。
func (a *App) submit(ref core.FieldRef) {
	if a.onStartPage() { // 起動画面のフォームは検索ボックスだけ。アドレス欄と同じく、URL も入力できる
		box := core.FieldRef{Form: ref.Form}
		if err := a.openInput(a.page.Forms[box.Form].Fields[box.Field].CurrentText(a.formValues, box)); err != nil {
			a.setError(err.Error())
		}
		return
	}
	if a.onVisits() { // 送信しないので、確認もしない
		box := core.FieldRef{Form: ref.Form}
		a.openVisits(a.page.Forms[box.Form].Fields[box.Field].CurrentText(a.formValues, box))
		return
	}
	page := a.currentURL()
	req, err := core.BuildFormRequest(page, a.page.Forms, a.formValues, ref)
	if err != nil {
		a.setError(err.Error())
		return
	}
	target := core.Target{URL: req.URL, Confirm: req.Confirm}
	if !req.Post {
		a.visit(target)
		return
	}
	post := &postForm{body: req.Body, insecure: req.Insecure}
	if req.Multipart {
		if post.body, post.contentType, err = multipartBody(req.Parts); err != nil {
			a.setError(err.Error())
			return
		}
	}
	if page != nil {
		post.origin = (&url.URL{Scheme: page.Scheme, Host: page.Host}).String()
	}
	if req.Confirm || req.Insecure {
		a.confirm(target, post)
		return
	}
	a.sendPost(req.URL, post)
}

// sendPost はフォームを POST で送信する。送信中に溜まった操作は捨てる。応答が遅いときにもう一度クリックや Enter を
// 押していると、注文などが二重に送信されるため。
func (a *App) sendPost(target string, post *postForm) {
	a.leaveInput()
	a.saveSnap()
	a.leavePage()
	f := a.fetcher
	ok := a.loadWith(target, func(ctx context.Context) (*Result, error) {
		return f.fetchPost(ctx, target, post)
	}, loadOptions{post: true})
	if ok {
		a.clearSnaps() // 送信によって前のページの表示も変わりうるため、古い画面を残さない
		a.res.posted = true
		a.history.Visit(a.res.FinalURL)
		a.saveSnap()
	}
	a.discardInput()
}

// discardInput は溜まっているキーとマウスの操作を捨てる。
func (a *App) discardInput() {
	a.dropQueued()
	resized := false
	for a.screen.HasPendingEvent() {
		switch ev := a.screen.PollEvent().(type) {
		case *tcell.EventResize:
			resized = true
		case nil:
			return
		default:
			a.dropEvent(ev)
		}
	}
	if resized {
		a.screen.Sync()
		a.resize()
	}
}

// ---- 編集行 ----

// fieldPrompt は編集行の先頭に出す文字列を返す。入力する場所が残るよう、画面の半分までにする。
func (a *App) fieldPrompt(w int) string {
	var b strings.Builder
	used := 0
	for _, r := range a.editLabel {
		used += core.RuneWidth(r)
		if used > w/2-2 {
			break
		}
		b.WriteRune(r)
	}
	return b.String() + ": "
}

// shownInput は入力欄に描く文字を返す。パスワードは伏せ、値に入っている改行は見える文字にする。文字数は a.input と同じ。
func (a *App) shownInput() []rune {
	if a.mode != modeField || a.page == nil {
		return a.input
	}
	password := a.page.Forms[a.editing.Form].Fields[a.editing.Field].Type == "password"
	shown := make([]rune, len(a.input))
	for i, r := range a.input {
		switch {
		case password:
			r = '●'
		case r == '\n' || r == '\r':
			r = '↵'
		case r == '\t':
			r = ' '
		}
		shown[i] = r
	}
	return shown
}
