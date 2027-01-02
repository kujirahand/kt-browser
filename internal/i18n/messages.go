package i18n

// messages は日本語の原文から、英語・中国語（簡体字）・韓国語の訳を引く表。
// 原文は i18n.T などの引数と同じでなければならない（messages_test.go で確かめる）。
var messages = map[string][3]string{
	// 画面
	"[←]戻る": {
		"[←]Back",
		"[←]后退",
		"[←]뒤로",
	},
	"[i]URL": {
		"[i]URL",
		"[i]网址",
		"[i]URL",
	},
	"[a]カーソル": {
		"[a]Cursor",
		"[a]光标",
		"[a]커서",
	},
	"[a]カーソルON": {
		"[a]Cursor ON",
		"[a]光标开",
		"[a]커서ON",
	},
	"[:]コマンド": {
		"[:]Cmd",
		"[:]命令",
		"[:]명령",
	},
	"[q]終了": {
		"[q]Quit",
		"[q]退出",
		"[q]종료",
	},
	"[ページ全体]": {
		"[Full page]",
		"[整个页面]",
		"[페이지 전체]",
	},
	"[本文のみ]": {
		"[Main only]",
		"[仅正文]",
		"[본문만]",
	},
	"自動更新はしていません": {
		"Auto refresh is off",
		"未开启自动刷新",
		"자동 새로 고침을 하고 있지 않습니다",
	},
	"自動更新はしていません。:watch 30 のように間隔を秒数で指定してください": {
		"Auto refresh is off. Give the interval in seconds, as in :watch 30",
		"未开启自动刷新。请用秒数指定间隔，例如 :watch 30",
		"자동 새로 고침을 하고 있지 않습니다. :watch 30 처럼 간격을 초 단위로 지정하세요",
	},
	"%d 秒ごとに自動更新しています（Esc か :watch off で停止）": {
		"Refreshing every %d seconds (Esc or :watch off to stop)",
		"正在每 %d 秒自动刷新（按 Esc 或输入 :watch off 停止）",
		"%d초마다 자동으로 새로 고치고 있습니다 (Esc 또는 :watch off 로 중지)",
	},
	"%d 秒ごとに自動更新します（Esc か :watch off で停止）": {
		"Will refresh every %d seconds (Esc or :watch off to stop)",
		"将每 %d 秒自动刷新（按 Esc 或输入 :watch off 停止）",
		"%d초마다 자동으로 새로 고칩니다 (Esc 또는 :watch off 로 중지)",
	},
	"KTB に組み込まれたページは自動更新できません": {
		"Pages built into KTB cannot be refreshed automatically",
		"KTB 内置页面无法自动刷新",
		"KTB 에 내장된 페이지는 자동으로 새로 고칠 수 없습니다",
	},
	"送信を確認した URL は自動更新できません": {
		"A URL you had to confirm cannot be refreshed automatically",
		"需要确认发送的网址无法自动刷新",
		"전송을 확인한 URL은 자동으로 새로 고칠 수 없습니다",
	},
	"自動更新をやめました": {
		"Auto refresh stopped",
		"已停止自动刷新",
		"자동 새로 고침을 중지했습니다",
	},
	"別のページに移されたため、自動更新をやめました": {
		"Auto refresh stopped because the site redirected to another page",
		"因被重定向到其他页面，已停止自动刷新",
		"다른 페이지로 이동되어 자동 새로 고침을 중지했습니다",
	},
	"自動更新しました（%s）": {
		"Refreshed (%s)",
		"已自动刷新（%s）",
		"자동으로 새로 고쳤습니다 (%s)",
	},
	"[自動更新 待機中]": {
		"[Refresh paused]",
		"[自动刷新 等待中]",
		"[자동 새로 고침 대기 중]",
	},
	"[自動更新 %d秒]": {
		"[Refresh %ds]",
		"[自动刷新 %d秒]",
		"[자동 새로 고침 %d초]",
	},
	"表示中のページを30秒ごとに自動更新（off で停止）": {
		"Refresh the current page every 30 seconds (off to stop)",
		"每 30 秒自动刷新当前页面（off 停止）",
		"현재 페이지를 30초마다 자동으로 새로 고침 (off 로 중지)",
	},
	":watch には %d から %d までの秒数か off を指定してください（例: :watch 30）": {
		"Give :watch a number of seconds from %d to %d, or off (e.g. :watch 30)",
		"请为 :watch 指定 %d 到 %d 的秒数或 off（例: :watch 30）",
		":watch 에는 %d 부터 %d 까지의 초 또는 off 를 지정하세요 (예: :watch 30)",
	},
	"入れ子が深いため Markdown に変換できません。:save-text で保存してください": {
		"This page is nested too deeply to convert to Markdown. Use :save-text instead",
		"页面嵌套过深，无法转换为 Markdown。请使用 :save-text 保存",
		"중첩이 너무 깊어 Markdown 으로 변환할 수 없습니다. :save-text 로 저장하세요",
	},
	"ページが大きすぎるため Markdown に変換できません。:save-text で保存してください": {
		"This page is too large to convert to Markdown. Use :save-text instead",
		"页面过大，无法转换为 Markdown。请使用 :save-text 保存",
		"페이지가 너무 커서 Markdown 으로 변환할 수 없습니다. :save-text 로 저장하세요",
	},
	"保存できません: %s": {
		"Cannot save: %s",
		"无法保存: %s",
		"저장할 수 없습니다: %s",
	},
	"表示中のページを Markdown で保存（ファイル名を指定できる）": {
		"Save the current page as Markdown (a file name can be given)",
		"将当前页面保存为 Markdown（可指定文件名）",
		"현재 페이지를 Markdown 으로 저장 (파일 이름 지정 가능)",
	},
	"表示中のページをテキストで保存（ファイル名を指定できる）": {
		"Save the current page as text (a file name can be given)",
		"将当前页面保存为文本（可指定文件名）",
		"현재 페이지를 텍스트로 저장 (파일 이름 지정 가능)",
	},
	"（ファイル未選択）": {
		"(no file selected)",
		"（未选择文件）",
		"(선택한 파일 없음)",
	},
	"ファイルの内容を送れない形式のフォームのため送信しません。ファイルの選択を解除してください": {
		"Not submitted: this form cannot send the contents of a file. Clear the file field first",
		"此表单的格式无法发送文件内容，因此未提交。请取消选择文件",
		"파일 내용을 보낼 수 없는 형식의 양식이므로 제출하지 않습니다. 파일 선택을 해제하세요",
	},
	"ファイルが暗号化されない送信先（http）のため送信できません": {
		"Cannot submit: the file would be sent unencrypted (http)",
		"目标地址（http）不会加密文件，无法提交",
		"파일이 암호화되지 않는 전송 대상(http)이므로 제출할 수 없습니다",
	},
	"通常のファイルではありません": {
		"Not a regular file",
		"不是普通文件",
		"일반 파일이 아닙니다",
	},
	"送信するファイルの合計が 100 MB を超えています": {
		"The files to send exceed 100 MB in total",
		"要发送的文件总计超过 100 MB",
		"보낼 파일의 합계가 100 MB 를 초과합니다",
	},
	"ファイルのパスを入力（空にすると選択を解除）、Enter で確定": {
		"Type the path of a file (empty to clear), then press Enter",
		"输入文件路径（留空则取消选择），按 Enter 确定",
		"파일 경로를 입력 (비우면 선택 해제), Enter 로 확정",
	},
	"ファイルを読み取れません: %s": {
		"Cannot read the file: %s",
		"无法读取文件: %s",
		"파일을 읽을 수 없습니다: %s",
	},
	"ファイルを読み取れないため送信を中止しました: %s": {
		"Not submitted because a file cannot be read: %s",
		"无法读取文件，已中止提交: %s",
		"파일을 읽을 수 없어 제출을 중지했습니다: %s",
	},
	"%s のファイルの選択を解除しました": {
		"Cleared the file for %s",
		"已取消选择 %s 的文件",
		"%s 의 파일 선택을 해제했습니다",
	},
	"%s のファイルを選びました（まだ送信していません）": {
		"File selected for %s (not sent yet)",
		"已为 %s 选择文件（尚未发送）",
		"%s 의 파일을 선택했습니다 (아직 전송하지 않음)",
	},
	"[画像OFF]": {
		"[Images OFF]",
		"[图片关]",
		"[이미지 끔]",
	},
	"URLか検索語句を入力してください": {
		"Enter a URL or search words",
		"请输入网址或搜索词",
		"URL이나 검색어를 입력하세요",
	},
	"読み込み中（Esc で中止）: %s": {
		"Loading (Esc to cancel): %s",
		"加载中（按 Esc 中止）：%s",
		"불러오는 중 (Esc로 중지): %s",
	},
	"読み込みを中止しました": {
		"Loading canceled",
		"已中止加载",
		"불러오기를 중지했습니다",
	},
	"待つのを中止しました（送信はサーバーに届いている場合があります）": {
		"Stopped waiting (the server may have received the form)",
		"已停止等待（表单可能已送达服务器）",
		"기다리기를 중지했습니다 (서버에 전송되었을 수 있습니다)",
	},
	"読み込み失敗: %s": {
		"Could not load: %s",
		"加载失败: %s",
		"불러오지 못했습니다: %s",
	},
	"表示に失敗しました: %v": {
		"Could not display the page: %v",
		"无法显示页面: %v",
		"페이지를 표시할 수 없습니다: %v",
	},
	"入れ子が深いため簡易表示（リンク不可）": {
		"Deeply nested page: simplified view (no links)",
		"嵌套过深，使用简易显示（链接不可用）",
		"중첩이 깊어 간이 표시 (링크 사용 불가)",
	},
	"%s・簡易表示（リンク不可）": {
		"%s - simplified view (no links)",
		"%s・简易显示（链接不可用）",
		"%s · 간이 표시 (링크 사용 불가)",
	},
	"簡易表示（リンク不可）・本文のみ": {
		"Simplified view (no links), main content only",
		"简易显示（链接不可用）・仅正文",
		"간이 표시 (링크 사용 불가) · 본문만",
	},
	"簡易表示（リンク不可）・ページ全体": {
		"Simplified view (no links), full page",
		"简易显示（链接不可用）・整个页面",
		"간이 표시 (링크 사용 불가) · 페이지 전체",
	},
	"本文のみ表示に切り替えました": {
		"Showing the main content only",
		"已切换为仅显示正文",
		"본문만 표시합니다",
	},
	"ページ全体の表示に切り替えました": {
		"Showing the full page",
		"已切换为显示整个页面",
		"페이지 전체를 표시합니다",
	},
	"戻れるページがありません": {
		"There is no previous page",
		"没有上一页",
		"이전 페이지가 없습니다",
	},
	"進めるページがありません": {
		"There is no next page",
		"没有下一页",
		"다음 페이지가 없습니다",
	},
	"再読込するページがありません": {
		"There is no page to reload",
		"没有可刷新的页面",
		"새로고침할 페이지가 없습니다",
	},
	"リンク先（#%s）がこのページに見つかりません": {
		"The link target (#%s) was not found on this page",
		"在此页面中找不到链接目标（#%s）",
		"링크 대상(#%s)을 이 페이지에서 찾을 수 없습니다",
	},
	"リンク番号 %02d はありません": {
		"There is no link %02d",
		"没有编号为 %02d 的链接",
		"%02d번 링크가 없습니다",
	},
	"リンク番号: %s_": {
		"Link number: %s_",
		"链接编号: %s_",
		"링크 번호: %s_",
	},
	"リンク番号の入力を取り消しました": {
		"Link number canceled",
		"已取消输入链接编号",
		"링크 번호 입력을 취소했습니다",
	},
	"URL入力を取り消しました": {
		"URL entry canceled",
		"已取消输入网址",
		"URL 입력을 취소했습니다",
	},
	"コマンドを取り消しました": {
		"Command canceled",
		"已取消命令",
		"명령을 취소했습니다",
	},
	"欄の編集を取り消しました": {
		"Field edit canceled",
		"已取消编辑栏位",
		"입력란 편집을 취소했습니다",
	},
	"入力は %d 文字までです": {
		"Input is limited to %d characters",
		"最多输入 %d 个字符",
		"최대 %d자까지 입력할 수 있습니다",
	},
	"入力が上限を超えました。入力を消してから入力し直してください": {
		"The input was too long. Clear it and type it again",
		"输入超出上限。请清除后重新输入",
		"입력이 상한을 넘었습니다. 지운 뒤 다시 입력하세요",
	},
	"%v。入力し直してください": {
		"%v. Please type it again",
		"%v。请重新输入",
		"%v. 다시 입력하세요",
	},
	"幅": {
		"width",
		"宽度",
		"너비",
	},
	"高さ": {
		"height",
		"高度",
		"높이",
	},
	"画面の%sが足りないため入力を取り消しました": {
		"Input canceled: not enough screen %s",
		"屏幕%s不足，已取消输入",
		"화면 %s가 부족하여 입력을 취소했습니다",
	},
	"画面の%sが足りないため入力欄を表示できません": {
		"Cannot show the input line: not enough screen %s",
		"屏幕%s不足，无法显示输入栏",
		"화면 %s가 부족하여 입력란을 표시할 수 없습니다",
	},
	"この端末は画像の表示に対応していません": {
		"This terminal cannot display images",
		"此终端无法显示图片",
		"이 터미널에서는 이미지를 표시할 수 없습니다",
	},
	"画像をONにしました": {
		"Images turned ON",
		"已开启图片",
		"이미지를 켰습니다",
	},
	"このページに番号を付けられる画像はありません": {
		"There are no images to number on this page",
		"此页面没有可编号的图片",
		"이 페이지에는 번호를 붙일 이미지가 없습니다",
	},
	"画像の番号を入力（%s などで拡大、Esc 終了）": {
		"Type an image number to enlarge it (such as %s, Esc to finish)",
		"输入图片编号（如 %s）放大，Esc 结束",
		"이미지 번호를 입력하세요 (%s 등으로 확대, Esc 종료)",
	},
	"画像の番号を消しました": {
		"Image numbers hidden",
		"已隐藏图片编号",
		"이미지 번호를 숨겼습니다",
	},
	"画像の番号: %s_": {
		"Image number: %s_",
		"图片编号：%s_",
		"이미지 번호: %s_",
	},
	"画像の番号の入力を取り消しました": {
		"Image number canceled",
		"已取消输入图片编号",
		"이미지 번호 입력을 취소했습니다",
	},
	"画像 m%d はありません": {
		"There is no image m%d",
		"没有图片 m%d",
		"이미지 m%d이(가) 없습니다",
	},
	"画像 m%d": {
		"Image m%d",
		"图片 m%d",
		"이미지 m%d",
	},
	"読み込み中": {
		"Loading",
		"加载中",
		"불러오는 중",
	},
	"画像を読み込み中": {
		"Loading the image",
		"正在加载图片",
		"이미지를 불러오는 중",
	},
	"この画像は表示できません": {
		"This image cannot be shown",
		"无法显示此图片",
		"이 이미지는 표시할 수 없습니다",
	},
	"[d]ダウンロード": {
		"[d]Download",
		"[d]下载",
		"[d]다운로드",
	},
	"画像に番号 m1 などを付け、選んだ画像を拡大・保存": {
		"Number the images (m1, ...) to enlarge or save one",
		"为图片编号（m1 等），放大或保存所选图片",
		"이미지에 m1 등의 번호를 붙여 선택한 이미지를 확대·저장",
	},
	"画像 m1 の拡大（:image-show で番号を付けている間）": {
		"Enlarge image m1 (while numbered with :image-show)",
		"放大图片 m1（用 :image-show 编号期间）",
		"이미지 m1 확대 (:image-show로 번호를 붙인 동안)",
	},
	"画像をOFFにしました": {
		"Images turned OFF",
		"已关闭图片",
		"이미지를 껐습니다",
	},
	"保存したキャッシュをすべて消去": {
		"Clear all saved cache entries",
		"清除所有已保存的缓存",
		"저장된 캐시를 모두 지우기",
	},
	"キャッシュを消去しました": {
		"Cleared the cache",
		"已清除缓存",
		"캐시를 지웠습니다",
	},
	"キャッシュの消去に失敗しました: %v": {
		"Could not clear the cache: %v",
		"无法清除缓存: %v",
		"캐시를 지우지 못했습니다: %v",
	},

	// 送信の確認
	"画面の%sが足りず確認できないため送信しません": {
		"Not sent: not enough screen %s to ask for confirmation",
		"屏幕%s不足，无法确认，因此未发送",
		"화면 %s가 부족하여 확인할 수 없으므로 보내지 않습니다",
	},
	"送信を取り消しました": {
		"Canceled. Nothing was sent",
		"已取消发送",
		"전송을 취소했습니다",
	},
	"検索サービス": {
		"the search service",
		"搜索服务",
		"검색 서비스",
	},
	"接続先": {
		"the site",
		"目标网站",
		"접속할 사이트",
	},
	" %s ": {
		"%s",
		" %s ",
		"%s",
	},
	"認証情報を含む可能性があります。%sへ送信しますか？ (y/N)": {
		"This may contain login information. Send it to %s? (y/N)",
		"可能包含登录信息。要发送到%s吗？ (y/N)",
		"로그인 정보가 포함되어 있을 수 있습니다. %s(으)로 보낼까요? (y/N)",
	},
	"認証情報の可能性あり。送信しますか？ (y/N)": {
		"May contain login info. Send? (y/N)",
		"可能包含登录信息。发送吗？ (y/N)",
		"로그인 정보일 수 있습니다. 보낼까요? (y/N)",
	},
	"送信する？ (y/N)": {
		"Send? (y/N)",
		"发送？ (y/N)",
		"보낼까요? (y/N)",
	},
	"パスワードが暗号化されずに送られます。%sへ送信しますか？ (y/N)": {
		"The password will be sent unencrypted. Send it to %s? (y/N)",
		"密码将不加密发送。要发送到%s吗？ (y/N)",
		"비밀번호가 암호화되지 않고 전송됩니다. %s(으)로 보낼까요? (y/N)",
	},
	"パスワードを暗号化せずに送信しますか？ (y/N)": {
		"Send the password unencrypted? (y/N)",
		"不加密就发送密码吗？ (y/N)",
		"비밀번호를 암호화하지 않고 보낼까요? (y/N)",
	},
	"平文で送信する？ (y/N)": {
		"Send in the clear? (y/N)",
		"明文发送？ (y/N)",
		"암호화 없이 전송? (y/N)",
	},

	// ページの中の表示
	"[画像]": {
		"[Image]",
		"[图片]",
		"[이미지]",
	},
	"[背景画像]": {
		"[Background image]",
		"[背景图片]",
		"[배경 이미지]",
	},
	"[背景画像: %s]": {
		"[Background image: %s]",
		"[背景图片: %s]",
		"[배경 이미지: %s]",
	},
	"[画像: %s]": {
		"[Image: %s]",
		"[图片: %s]",
		"[이미지: %s]",
	},
	"列%d": {
		"Column %d",
		"列%d",
		"열%d",
	},
	"送信": {
		"Submit",
		"提交",
		"전송",
	},
	"リセット": {
		"Reset",
		"重置",
		"초기화",
	},
	"ボタン": {
		"Button",
		"按钮",
		"버튼",
	},

	// フォーム
	"欄の番号 F%d はありません": {
		"There is no field F%d",
		"没有编号为 F%d 的栏位",
		"F%d 입력란이 없습니다",
	},
	"F%d は無効な欄です": {
		"F%d is disabled",
		"F%d 是已禁用的栏位",
		"F%d: 사용할 수 없는 입력란입니다",
	},
	"F%d は読み取り専用です": {
		"F%d is read-only",
		"F%d 是只读栏位",
		"F%d: 읽기 전용입니다",
	},
	"F%d を変更しました": {
		"Changed F%d",
		"已更改 F%d",
		"F%d: 변경했습니다",
	},
	"F%d には選べる項目がありません": {
		"F%d has no items to select",
		"F%d 没有可选的项目",
		"F%d: 선택할 수 있는 항목이 없습니다",
	},
	"F%d にその項目はありません": {
		"F%d has no such item",
		"F%d 中没有该项目",
		"F%d: 해당 항목이 없습니다",
	},
	"F%d のボタンには対応していません": {
		"The button F%d is not supported",
		"不支持 F%d 的按钮",
		"F%d: 지원하지 않는 버튼입니다",
	},
	"F%d は %d 文字を超えるため編集できません": {
		"F%d cannot be edited because it is longer than %d characters",
		"F%d 超过 %d 个字符，无法编辑",
		"F%d: %d자를 넘어 편집할 수 없습니다",
	},
	"F%d に値は入れられません（:F%d で操作できます）": {
		"F%d cannot be filled with a value (use :F%d)",
		"无法向 F%d 填入值（请使用 :F%d）",
		"F%d: 값을 넣을 수 없습니다 (:F%d 명령을 사용하세요)",
	},
	"パスワードは :F%d か、欄のクリックで入力してください": {
		"Use :F%d or click the field to enter a password",
		"请使用 :F%d 或点击栏位来输入密码",
		"비밀번호는 :F%d 명령이나 입력란 클릭으로 입력하세요",
	},
	"複数選択の欄は変更できません（今の選択のまま送信できます）": {
		"Multiple-selection fields cannot be changed (you can submit the current selection)",
		"无法更改多选栏位（可以按当前选择提交）",
		"다중 선택 입력란은 변경할 수 없습니다 (현재 선택 그대로 전송할 수 있습니다)",
	},
	"Enter で確定、Esc で取り消し": {
		"Enter to accept, Esc to cancel",
		"按 Enter 确定，按 Esc 取消",
		"Enter로 확정, Esc로 취소",
	},
	"[Ctrl+S]確定": {
		"[Ctrl+S]Accept",
		"[Ctrl+S]确定",
		"[Ctrl+S]확정",
	},
	"[Esc]取り消し": {
		"[Esc]Cancel",
		"[Esc]取消",
		"[Esc]취소",
	},
	"[Ctrl+K]切り取り": {
		"[Ctrl+K]Cut",
		"[Ctrl+K]剪切",
		"[Ctrl+K]잘라내기",
	},
	"[Ctrl+T]viモード": {
		"[Ctrl+T]vi mode",
		"[Ctrl+T]vi 模式",
		"[Ctrl+T]vi 모드",
	},
	"[Ctrl+T]nanoモード": {
		"[Ctrl+T]nano mode",
		"[Ctrl+T]nano 模式",
		"[Ctrl+T]nano 모드",
	},
	"[Ctrl+U]貼り付け": {
		"[Ctrl+U]Paste",
		"[Ctrl+U]粘贴",
		"[Ctrl+U]붙여넣기",
	},
	"[Ctrl+Z]元に戻す": {
		"[Ctrl+Z]Undo",
		"[Ctrl+Z]撤销",
		"[Ctrl+Z]실행 취소",
	},
	"変更を破棄しますか？ (y/N)": {
		"Discard your changes? (y/N)",
		"要放弃更改吗？(y/N)",
		"변경 내용을 버릴까요? (y/N)",
	},
	"変更を確定しますか？ (y/n、Esc で編集に戻る)": {
		"Accept your changes? (y/n, Esc to keep editing)",
		"要确定更改吗？(y/n，按 Esc 继续编辑)",
		"변경 내용을 확정할까요? (y/n, Esc로 계속 편집)",
	},
	"確定？ (y/n)": {
		"Accept? (y/n)",
		"确定？(y/n)",
		"확정? (y/n)",
	},
	"-- 挿入 --": {
		"-- INSERT --",
		"-- 插入 --",
		"-- 삽입 --",
	},
	"-- ノーマル --": {
		"-- NORMAL --",
		"-- 普通 --",
		"-- 일반 --",
	},
	"[Esc]ノーマルモード": {
		"[Esc]Normal mode",
		"[Esc]普通模式",
		"[Esc]일반 모드",
	},
	"[i]挿入": {
		"[i]Insert",
		"[i]插入",
		"[i]삽입",
	},
	"[u]元に戻す": {
		"[u]Undo",
		"[u]撤销",
		"[u]실행 취소",
	},
	"[:q]取り消し": {
		"[:q]Cancel",
		"[:q]取消",
		"[:q]취소",
	},
	"%s には対応していません": {
		"%s is not supported",
		"不支持 %s",
		"%s: 지원하지 않습니다",
	},
	"editor の値は \"nano\" か \"vim\" を書いてください": {
		"Write \"nano\" or \"vim\" for editor",
		"请为 editor 填写 \"nano\" 或 \"vim\"",
		"editor 값은 \"nano\" 또는 \"vim\"으로 쓰세요",
	},
	"破棄？ (y/N)": {
		"Discard? (y/N)",
		"放弃？(y/N)",
		"버림? (y/N)",
	},
	"画面を広げてください": {
		"Enlarge the window",
		"请放大窗口",
		"화면을 넓혀 주세요",
	},
	"送信できるフォームがありません": {
		"There is no form to submit",
		"没有可提交的表单",
		"전송할 수 있는 폼이 없습니다",
	},
	"%d 番目のフォームはありません": {
		"There is no form number %d",
		"没有第 %d 个表单",
		"%d번째 폼이 없습니다",
	},
	"欄を正しく読み取れなかったフォームのため送信できません": {
		"This form cannot be submitted because its fields could not be read correctly",
		"未能正确读取此表单的栏位，因此无法提交",
		"입력란을 제대로 읽지 못한 폼이므로 전송할 수 없습니다",
	},
	"最初の送信ボタンが無効のため送信しません。送信ボタンを選んでください": {
		"Not submitted: the first submit button is disabled. Choose a submit button",
		"第一个提交按钮已禁用，因此未提交。请选择提交按钮",
		"첫 번째 전송 버튼을 사용할 수 없어 전송하지 않습니다. 전송 버튼을 선택하세요",
	},
	"画面の部品を閉じるだけのフォームのため送信しません": {
		"Not submitted: this form only closes a dialog",
		"此表单仅用于关闭对话框，因此未提交",
		"대화 상자를 닫기만 하는 폼이므로 전송하지 않습니다",
	},
	"フォームの送信先が正しくないため送信できません": {
		"This form cannot be submitted because its destination is invalid",
		"表单的提交目标不正确，无法提交",
		"폼의 전송 대상이 올바르지 않아 전송할 수 없습니다",
	},
	"パスワードが URL に入るため、GET のフォームは送信できません": {
		"This GET form cannot be submitted because it would put the password in the URL",
		"此 GET 表单会将密码放入网址，因此无法提交",
		"비밀번호가 URL에 들어가므로 GET 폼은 전송할 수 없습니다",
	},
	"パスワードが暗号化されない送信先（http）のため送信できません": {
		"This form cannot be submitted because the password would go to an unencrypted destination (http)",
		"密码将发送到未加密的目标（http），因此无法提交",
		"비밀번호가 암호화되지 않는 대상(http)이므로 전송할 수 없습니다",
	},
	"フォームの内容を別のサイトへ転送する応答のため中止しました": {
		"Stopped: the response would forward the form contents to another site",
		"响应会将表单内容转发到其他网站，因此已中止",
		"폼 내용을 다른 사이트로 넘기는 응답이므로 중단했습니다",
	},

	// コマンド
	"コマンドが空です": {
		"The command is empty",
		"命令为空",
		"명령이 비어 있습니다",
	},
	"不明なコマンドです": {
		"Unknown command",
		"未知命令",
		"알 수 없는 명령입니다",
	},
	":%s に引数は指定できません": {
		":%s does not take arguments",
		":%s 不能带参数",
		":%s에는 인수를 붙일 수 없습니다",
	},
	":%s には URL か検索語句を指定してください": {
		"Specify a URL or search terms for :%s",
		"请为 :%s 指定网址或搜索词",
		":%s에는 URL이나 검색어를 지정하세요",
	},
	":fill には欄の番号と値を指定してください（例: :fill F1 python）": {
		"Specify a field number and a value for :fill (example: :fill F1 python)",
		"请为 :fill 指定栏位编号和值（例: :fill F1 python）",
		":fill에는 입력란 번호와 값을 지정하세요 (예: :fill F1 python)",
	},
	":submit にはフォームの番号を指定してください（例: :submit 2）": {
		"Specify a form number for :submit (example: :submit 2)",
		"请为 :submit 指定表单编号（例: :submit 2）",
		":submit에는 폼 번호를 지정하세요 (예: :submit 2)",
	},
	":F%d に引数は指定できません。値を入れるには :fill F%d 値 を使ってください": {
		":F%d does not take arguments. To set a value, use :fill F%d value",
		":F%d 不能带参数。要填入值，请使用 :fill F%d 值",
		":F%d에는 인수를 붙일 수 없습니다. 값을 넣으려면 :fill F%d 값 을 사용하세요",
	},
	"リンク番号が不正です: %s": {
		"Invalid link number: %s",
		"链接编号不正确: %s",
		"링크 번호가 올바르지 않습니다: %s",
	},

	// URL
	"無効なURLです": {
		"The URL is invalid",
		"网址无效",
		"잘못된 URL입니다",
	},
	"URLが不正です": {
		"The URL is not valid",
		"网址不正确",
		"URL이 올바르지 않습니다",
	},
	"最終URLが不正です": {
		"The final URL is not valid",
		"最终网址不正确",
		"최종 URL이 올바르지 않습니다",
	},
	"対応していないスキームです": {
		"This URL scheme is not supported",
		"不支持此网址协议",
		"지원하지 않는 URL 스킴입니다",
	},
	"未対応のスキームです（http/https のみ対応）": {
		"Unsupported URL scheme (only http and https are supported)",
		"不支持的网址协议（仅支持 http/https）",
		"지원하지 않는 URL 스킴입니다 (http/https만 지원)",
	},
	"認証情報を含むURLは使用できません": {
		"URLs containing login information cannot be used",
		"不能使用包含登录信息的网址",
		"로그인 정보가 포함된 URL은 사용할 수 없습니다",
	},
	"認証情報を含むホスト名は使用できません": {
		"Host names containing login information cannot be used",
		"不能使用包含登录信息的主机名",
		"로그인 정보가 포함된 호스트 이름은 사용할 수 없습니다",
	},
	"認証情報を含むパスは使用できません": {
		"URL paths containing login information cannot be used",
		"不能使用包含登录信息的路径",
		"로그인 정보가 포함된 경로는 사용할 수 없습니다",
	},
	"認証情報を含むパス・クエリは使用できません": {
		"URL paths or queries containing login information cannot be used",
		"不能使用包含登录信息的路径或查询",
		"로그인 정보가 포함된 경로나 쿼리는 사용할 수 없습니다",
	},
	"認証情報を含むパス・フラグメントは使用できません": {
		"URL paths or fragments containing login information cannot be used",
		"不能使用包含登录信息的路径或片段",
		"로그인 정보가 포함된 경로나 프래그먼트는 사용할 수 없습니다",
	},
	"認証情報を含むクエリは使用できません": {
		"URL queries containing login information cannot be used",
		"不能使用包含登录信息的查询",
		"로그인 정보가 포함된 쿼리는 사용할 수 없습니다",
	},
	"認証情報を含むフラグメントは使用できません": {
		"URL fragments containing login information cannot be used",
		"不能使用包含登录信息的片段",
		"로그인 정보가 포함된 프래그먼트는 사용할 수 없습니다",
	},
	"認証情報を含むリダイレクト先は使用できません": {
		"Redirects to URLs containing login information cannot be followed",
		"不能重定向到包含登录信息的网址",
		"로그인 정보가 포함된 URL로는 리디렉션할 수 없습니다",
	},

	// 通信
	"通信に失敗しました": {
		"Communication failed",
		"通信失败",
		"통신에 실패했습니다",
	},
	"リダイレクト先のURLが不正です": {
		"The redirect URL is not valid",
		"重定向的网址不正确",
		"리디렉션 URL이 올바르지 않습니다",
	},
	"meta refresh の追従に失敗しました: %w": {
		"Could not follow the meta refresh: %w",
		"无法跟随 meta refresh: %w",
		"meta refresh를 따라갈 수 없습니다: %w",
	},
	"本文の読み込みに失敗しました: %w": {
		"Could not read the response body: %w",
		"无法读取响应正文: %w",
		"응답 본문을 읽지 못했습니다: %w",
	},
	"未対応の Content-Type です（HTML/テキスト/JSON/フィードのみ対応）": {
		"Unsupported Content-Type (only HTML, text, JSON and feeds are supported)",
		"不支持的 Content-Type（仅支持 HTML/文本/JSON/订阅源）",
		"지원하지 않는 Content-Type입니다 (HTML/텍스트/JSON/피드만 지원)",
	},
	"フィード": {
		"Feed",
		"订阅源",
		"피드",
	},
	"サイトを開く": {
		"Open the site",
		"打开网站",
		"사이트 열기",
	},
	"記事はありません。": {
		"There are no articles.",
		"没有文章。",
		"글이 없습니다.",
	},
	"（題名なし）": {
		"(untitled)",
		"（无标题）",
		"(제목 없음)",
	},
	"記事が多いため、先頭の %d 件だけを表示しています。": {
		"There are many articles; only the first %d are shown.",
		"文章较多，仅显示前 %d 篇。",
		"글이 많아 처음 %d개만 표시합니다.",
	},
	"ページが大きすぎます": {
		"The page is too large",
		"页面太大",
		"페이지가 너무 큽니다",
	},
	"%w（%d バイト、上限 %d バイト）": {
		"%w (%d bytes, limit %d bytes)",
		"%w（%d 字节，上限 %d 字节）",
		"%w (%d바이트, 상한 %d바이트)",
	},
	"%w（上限 %d バイト）": {
		"%w (limit %d bytes)",
		"%w（上限 %d 字节）",
		"%w (상한 %d바이트)",
	},
	"画像が小さすぎます": {
		"The image is too small",
		"图片太小",
		"이미지가 너무 작습니다",
	},
	"画像を復号できません: %v": {
		"Cannot decode the image: %v",
		"无法解码图片: %v",
		"이미지를 디코딩할 수 없습니다: %v",
	},

	// Cookie
	"Cookie を保存できません（終了するまでは使えます）: %v": {
		"Cannot save cookies (they work until you quit): %v",
		"无法保存 Cookie（退出前仍可使用）: %v",
		"쿠키를 저장할 수 없습니다 (종료할 때까지는 사용할 수 있습니다): %v",
	},
	"保存先のリンクをたどれません": {
		"Cannot follow the link to the save file",
		"无法解析保存位置的链接",
		"저장 위치의 링크를 따라갈 수 없습니다",
	},
	"設定ファイルの形式が正しくありません": {
		"The configuration file is not in the correct format",
		"设置文件的格式不正确",
		"설정 파일의 형식이 올바르지 않습니다",
	},
	"設定ファイルの [bookmark] を読み取れません": {
		"Cannot read [bookmark] in the configuration file",
		"无法读取设置文件中的 [bookmark]",
		"설정 파일의 [bookmark]를 읽을 수 없습니다",
	},
	"すでにブックマークにあります": {
		"Already bookmarked",
		"已在书签中",
		"이미 북마크에 있습니다",
	},
	"ブックマークにありません": {
		"Not in the bookmarks",
		"不在书签中",
		"북마크에 없습니다",
	},
	"ブックマークが多すぎるため追加できません": {
		"Too many bookmarks to add another",
		"书签过多，无法添加",
		"북마크가 너무 많아 추가할 수 없습니다",
	},
	"ページを開いていません": {
		"No page is open",
		"没有打开的页面",
		"열린 페이지가 없습니다",
	},
	"このページはブックマークに追加できません": {
		"This page cannot be bookmarked",
		"无法将此页面加入书签",
		"이 페이지는 북마크에 추가할 수 없습니다",
	},
	"認証情報を含む可能性がある URL や長すぎる URL は、ブックマークに追加できません": {
		"Cannot bookmark a URL that is too long or may contain login information",
		"无法将可能包含登录信息或过长的网址加入书签",
		"로그인 정보가 포함되었을 수 있거나 너무 긴 URL은 북마크에 추가할 수 없습니다",
	},
	"ブックマークに追加しました": {
		"Bookmark added",
		"已添加书签",
		"북마크에 추가했습니다",
	},
	"ブックマークから削除しました": {
		"Bookmark removed",
		"已删除书签",
		"북마크에서 삭제했습니다",
	},
	"ブックマークを保存できません: %v": {
		"Cannot save bookmarks: %v",
		"无法保存书签：%v",
		"북마크를 저장할 수 없습니다: %v",
	},
	"ブックマークを読み込めません: %v": {
		"Cannot read bookmarks: %v",
		"无法读取书签：%v",
		"북마크를 읽을 수 없습니다: %v",
	},
	"ブックマーク": {
		"Bookmarks",
		"书签",
		"북마크",
	},
	"ブックマークはありません。ページを開いて :bookmark と入力すると追加できます。": {
		"No bookmarks. Open a page and type :bookmark to add it.",
		"没有书签。打开页面后输入 :bookmark 即可添加。",
		"북마크가 없습니다. 페이지를 열고 :bookmark 를 입력하면 추가됩니다.",
	},
	":unbookmark 1 と入力すると、リンク 01 のブックマークを削除します。": {
		"Type :unbookmark 1 to remove the bookmark of link 01.",
		"输入 :unbookmark 1 可删除链接 01 的书签。",
		":unbookmark 1 을 입력하면 링크 01의 북마크를 삭제합니다.",
	},
	"すべてのブックマーク": {
		"All bookmarks",
		"所有书签",
		"모든 북마크",
	},
	"閲覧履歴のファイルの形式が正しくありません": {
		"The history file is not in the expected format",
		"浏览历史文件的格式不正确",
		"방문 기록 파일의 형식이 올바르지 않습니다",
	},
	"save_history の値は true か false を書いてください": {
		"Write true or false for save_history",
		"请为 save_history 填写 true 或 false",
		"save_history 값은 true 또는 false로 쓰세요",
	},
	"閲覧履歴を保存できません: %v": {
		"Cannot save the history: %v",
		"无法保存浏览历史：%v",
		"방문 기록을 저장할 수 없습니다: %v",
	},
	"閲覧履歴を消去できません: %v": {
		"Cannot clear the history: %v",
		"无法清除浏览历史：%v",
		"방문 기록을 지울 수 없습니다: %v",
	},
	"閲覧履歴を消去しました": {
		"Cleared the history",
		"已清除浏览历史",
		"방문 기록을 지웠습니다",
	},
	"閲覧履歴": {
		"History",
		"浏览历史",
		"방문 기록",
	},
	"設定を読み込めないため、閲覧履歴をファイルに保存していません: %v": {
		"The history is not being saved to a file because the settings cannot be read: %v",
		"无法读取设置，因此未将浏览历史保存到文件：%v",
		"설정을 읽을 수 없어 방문 기록을 파일에 저장하지 않습니다: %v",
	},
	"この閲覧履歴は、終了すると消えます。": {
		"This history is gone when you quit.",
		"退出后此浏览历史将消失。",
		"이 방문 기록은 종료하면 사라집니다.",
	},
	"閲覧履歴を読み込めません: %v": {
		"Cannot read the history: %v",
		"无法读取浏览历史：%v",
		"방문 기록을 읽을 수 없습니다: %v",
	},
	"一致する閲覧履歴はありません。": {
		"No matching history.",
		"没有匹配的浏览历史。",
		"일치하는 방문 기록이 없습니다.",
	},
	"閲覧履歴はありません。": {
		"No history.",
		"没有浏览历史。",
		"방문 기록이 없습니다.",
	},
	"新しい %d 件だけを表示しています（全 %d 件）。:history 語句 で絞り込めます。": {
		"Showing only the newest %d of %d. Type :history TEXT to narrow them down.",
		"仅显示最新的 %d 条（共 %d 条）。输入 :history 关键词 可筛选。",
		"최신 %d건만 표시합니다(전체 %d건). :history 검색어 로 좁힐 수 있습니다.",
	},
	":clear-history と入力すると、閲覧履歴をすべて消去します。": {
		"Type :clear-history to clear all history.",
		"输入 :clear-history 可清除所有浏览历史。",
		":clear-history 를 입력하면 방문 기록을 모두 지웁니다.",
	},
	"閲覧履歴の一覧（題名と URL から絞り込む）": {
		"List the history (matching a title or URL)",
		"浏览历史列表（按标题和网址筛选）",
		"방문 기록 목록(제목과 URL로 좁히기)",
	},
	"保存した閲覧履歴をすべて消去": {
		"Clear all saved history",
		"清除所有已保存的浏览历史",
		"저장된 방문 기록을 모두 지우기",
	},
	"続きから表示（g で先頭へ）": {
		"Showing where you left off (g: top)",
		"已回到上次阅读的位置（按 g 回到开头）",
		"지난번에 읽던 위치입니다(g: 맨 앞)",
	},
	"テーマは %s から選んでください": {
		"Choose a theme from %s",
		"请从 %s 中选择主题",
		"테마는 %s 중에서 고르세요",
	},
	"テーマ: %s（保存できないため、終了するまで有効です）: %v": {
		"Theme: %s (not saved; it lasts until you quit): %v",
		"主题：%s（无法保存，仅在退出前有效）: %v",
		"테마: %s (저장할 수 없어 종료할 때까지만 유지됩니다): %v",
	},
	"テーマ: %s": {
		"Theme: %s",
		"主题：%s",
		"테마: %s",
	},
	"次の（指定した）配色に切り替え": {
		"Switch to the next (named) color theme",
		"切换到下一个（指定的）配色",
		"다음(지정한) 배색으로 전환",
	},
	":theme には配色の名前を1つ指定してください（例: :theme sepia）": {
		"Give :theme one theme name (e.g. :theme sepia)",
		"请为 :theme 指定一个配色名称（例如 :theme sepia）",
		":theme 에는 배색 이름을 하나 지정하세요(예: :theme sepia)",
	},
	"一致する候補はありません": {
		"No matches",
		"没有匹配的候选项",
		"일치하는 후보가 없습니다",
	},
	"コマンドの補完 / 前の候補": {
		"Complete a command / previous candidate",
		"补全命令 / 上一个候选项",
		"명령 자동 완성 / 이전 후보",
	},
	"画像の表示を ON / OFF にする": {
		"Turn images on / off",
		"打开 / 关闭图片显示",
		"이미지 표시를 켜기 / 끄기",
	},
	"表示中のページを（メモを付けて）ブックマークに追加": {
		"Bookmark the current page (with a note)",
		"将当前页面加入书签（可附备注）",
		"현재 페이지를 (메모와 함께) 북마크에 추가",
	},
	":image には on か off を指定してください（例: :image off）": {
		"Give :image on or off (e.g. :image off)",
		"请为 :image 指定 on 或 off（例如 :image off）",
		":image 에는 on 또는 off 를 지정하세요(예: :image off)",
	},
	"選べる配色の一覧": {
		"List the color themes",
		"可选配色列表",
		"선택할 수 있는 배색 목록",
	},
	"配色の一覧": {
		"Color themes",
		"配色列表",
		"배색 목록",
	},
	"%s（使用中）": {
		"%s (in use)",
		"%s（使用中）",
		"%s (사용 중)",
	},
	"名前": {
		"Name",
		"名称",
		"이름",
	},
	"配色": {
		"Colors",
		"配色",
		"배색",
	},
	":theme sepia のように入力すると、その配色に切り替えます。:theme だけなら、次の配色にします。": {
		"Type :theme with a name, such as :theme sepia, to switch to it. :theme alone switches to the next one.",
		"输入 :theme sepia 这样的命令可切换到该配色。只输入 :theme 则切换到下一个配色。",
		":theme sepia 처럼 입력하면 그 배색으로 전환합니다. :theme 만 입력하면 다음 배색으로 전환합니다.",
	},
	"選んだ配色は、設定ファイルの [color] の theme に保存し、次の起動でも使います。": {
		"The theme you choose is saved as theme under [color] in the configuration file and used the next time you start KTB.",
		"所选配色会保存到配置文件 [color] 的 theme 中，下次启动时继续使用。",
		"선택한 배색은 설정 파일의 [color] 에 있는 theme 에 저장되어 다음에 시작할 때도 사용됩니다.",
	},
	"本文の文字と背景を端末の色のままにする": {
		"Keeps the terminal's own text and background colors",
		"正文的文字和背景保持终端的颜色",
		"본문의 글자와 배경을 터미널 색 그대로 둠",
	},
	"白い背景": {
		"White background",
		"白色背景",
		"흰 배경",
	},
	"暗い背景": {
		"Dark background",
		"深色背景",
		"어두운 배경",
	},
	"明暗の差を抑えた、暗い灰色の背景": {
		"Dark gray background with reduced contrast",
		"降低明暗对比的深灰色背景",
		"명암 차이를 줄인 어두운 회색 배경",
	},
	"紙のような、セピア調の背景": {
		"Paper-like sepia background",
		"纸张般的棕褐色背景",
		"종이 같은 세피아 톤 배경",
	},
	"見出しがありません": {
		"No headings",
		"没有标题",
		"제목이 없습니다",
	},
	"次の見出しはありません": {
		"No next heading",
		"没有下一个标题",
		"다음 제목이 없습니다",
	},
	"前の見出しはありません": {
		"No previous heading",
		"没有上一个标题",
		"이전 제목이 없습니다",
	},
	"見出し %d/%d: %s": {
		"Heading %d/%d: %s",
		"标题 %d/%d：%s",
		"제목 %d/%d: %s",
	},
	"目次（j / k 選択、Enter 移動、Esc 閉じる）": {
		"Contents (j / k select, Enter go, Esc close)",
		"目录（j / k 选择，Enter 跳转，Esc 关闭）",
		"목차(j / k 선택, Enter 이동, Esc 닫기)",
	},
	"目次を閉じました": {
		"Closed the table of contents",
		"已关闭目录",
		"목차를 닫았습니다",
	},
	"目次（見出しの一覧）": {
		"Table of contents (list of headings)",
		"目录（标题列表）",
		"목차(제목 목록)",
	},
	"前 / 次の見出しへ移動": {
		"Go to the previous / next heading",
		"跳转到上一个 / 下一个标题",
		"이전 / 다음 제목으로 이동",
	},
	"HTML・JSON・XML のページではないため、ソースを表示できません": {
		"Cannot show the source because this is not an HTML, JSON or XML page",
		"当前页面不是 HTML、JSON 或 XML，无法显示源代码",
		"HTML, JSON, XML 페이지가 아니어서 소스를 표시할 수 없습니다",
	},
	"ソース: %s": {
		"Source: %s",
		"源代码：%s",
		"소스: %s",
	},
	"検索 %d/%d（n 次 / N 前）": {
		"Match %d/%d (n next / N previous)",
		"搜索 %d/%d（n 下一个 / N 上一个）",
		"검색 %d/%d (n 다음 / N 이전)",
	},
	"[Esc]閉じる": {
		"[Esc]Close",
		"[Esc]关闭",
		"[Esc]닫기",
	},
	"[/]検索": {
		"[/]Find",
		"[/]搜索",
		"[/]검색",
	},
	"[g / G]先頭 / 末尾": {
		"[g / G]Top / Bottom",
		"[g / G]开头 / 末尾",
		"[g / G]처음 / 끝",
	},
	"[:番号]行へ移動": {
		"[:N]Go to line",
		"[:行号]跳转",
		"[:번호]줄로 이동",
	},
	"表示中のページのソース（HTML・JSON・XML）を表示": {
		"Show the source of the current page (HTML, JSON or XML)",
		"显示当前页面的源代码（HTML、JSON、XML）",
		"현재 페이지의 소스(HTML, JSON, XML)를 표시",
	},
	"ブックマークの一覧": {
		"List bookmarks",
		"书签列表",
		"북마크 목록",
	},
	"表示中のページ（リンク 01）のブックマークを削除": {
		"Remove the bookmark of the current page (link 01)",
		"删除当前页面（链接 01）的书签",
		"현재 페이지(링크 01)의 북마크를 삭제",
	},
	":unbookmark にはリンク番号を指定してください（例: :unbookmark 1）": {
		"Specify a link number for :unbookmark (example: :unbookmark 1)",
		"请为 :unbookmark 指定链接编号（例如 :unbookmark 1）",
		":unbookmark에는 링크 번호를 지정하세요 (예: :unbookmark 1)",
	},
	"Cookie の保存ファイルの形式が正しくありません": {
		"The cookie file is not in the correct format",
		"Cookie 保存文件的格式不正确",
		"쿠키 저장 파일의 형식이 올바르지 않습니다",
	},
	"KTB が書き込むファイルです。ログイン情報を含むので、他人に渡さないでください。": {
		"This file is written by KTB. It contains login information, so do not share it.",
		"此文件由 KTB 写入。其中包含登录信息，请勿交给他人。",
		"KTB가 기록하는 파일입니다. 로그인 정보가 들어 있으니 다른 사람에게 주지 마세요.",
	},

	// 起動
	"使い方: %s [オプション] [URL または検索語句 | -]": {
		"Usage: %s [options] [URL or search terms | -]",
		"用法: %s [选项] [网址或搜索词 | -]",
		"사용법: %s [옵션] [URL 또는 검색어 | -]",
	},
	"オプション:": {
		"Options:",
		"选项:",
		"옵션:",
	},
	"バージョンを表示する": {
		"Show the version",
		"显示版本",
		"버전을 표시합니다",
	},
	"このヘルプを表示する": {
		"Show this help",
		"显示此帮助",
		"이 도움말을 표시합니다",
	},
	"画像を取得・表示しない（起動後に Ctrl+G で切り替えられる）": {
		"Do not fetch or display images (toggle with Ctrl+G while running)",
		"不获取也不显示图片（启动后可用 Ctrl+G 切换）",
		"이미지를 가져오거나 표시하지 않습니다 (실행 중 Ctrl+G로 전환)",
	},
	"前回終了したときに開いていたページを開く": {
		"Open the page that was open when KTB last quit",
		"打开上次退出时所在的页面",
		"지난번 종료할 때 열려 있던 페이지를 엽니다",
	},
	"--continue は、URL・検索語句・標準入力（-）と同時に指定できません": {
		"--continue cannot be combined with a URL, search words, or stdin '-'",
		"--continue 不能与网址、搜索词或标准输入（-）同时指定",
		"--continue는 URL, 검색어, 표준 입력(-)과 함께 지정할 수 없습니다",
	},
	"前回開いていたページの記録がありません": {
		"No record of the last open page",
		"没有上次打开页面的记录",
		"지난번에 열었던 페이지의 기록이 없습니다",
	},
	"キャッシュを使わない": {
		"Do not use the cache",
		"不使用缓存",
		"캐시를 사용하지 않습니다",
	},
	"標準入力（-）の形式（auto / html / markdown / json / feed / text）": {
		"Input format for stdin '-' (auto / html / markdown / json / feed / text)",
		"标准输入（-）的格式（auto / html / markdown / json / feed / text）",
		"표준 입력(-)의 형식 (auto / html / markdown / json / feed / text)",
	},
	"端末の画面を開かず、ページのテキストとリンクの一覧を標準出力に書き出す": {
		"Write the page text and a list of links to standard output without opening the terminal UI",
		"不打开终端界面，将页面文本和链接列表写到标准输出",
		"터미널 화면을 열지 않고 페이지 텍스트와 링크 목록을 표준 출력에 씁니다",
	},
	"--dump には URL か検索語句、または標準入力（-）を指定してください": {
		"--dump needs a URL, search words, or stdin '-'",
		"--dump 需要指定网址、搜索词或标准输入（-）",
		"--dump에는 URL이나 검색어 또는 표준 입력(-)을 지정하세요",
	},
	"認証情報を含む可能性があり、--dump では確認できないため送信しません": {
		"Not sent: this may contain login information, and --dump cannot ask for confirmation",
		"可能包含登录信息，而 --dump 无法进行确认，因此不发送",
		"로그인 정보가 포함되어 있을 수 있으나 --dump에서는 확인할 수 없어 보내지 않습니다",
	},
	"リンク一覧:": {
		"Links:",
		"链接列表:",
		"링크 목록:",
	},
	"出力に失敗しました: %w": {
		"Cannot write the output: %w",
		"输出失败: %w",
		"출력하지 못했습니다: %w",
	},
	"-format は標準入力（-）と組み合わせて指定してください": {
		"-format can only be used with stdin '-'",
		"-format 只能与标准输入（-）一起使用",
		"-format 옵션은 표준 입력(-)과 함께 지정하세요",
	},
	"未対応の形式です（auto / html / markdown / json / feed / text を指定してください）": {
		"Unsupported format (use auto, html, markdown, json, feed, or text)",
		"不支持的格式（请指定 auto / html / markdown / json / feed / text）",
		"지원하지 않는 형식입니다 (auto / html / markdown / json / feed / text 중 지정하세요)",
	},
	"標準入力": {
		"stdin",
		"标准输入",
		"표준 입력",
	},
	"オプションが不正です": {
		"Invalid option",
		"选项不正确",
		"옵션이 올바르지 않습니다",
	},
	"URL は1つだけ指定してください（検索語句に空白を含めるときは引用符で囲んでください）": {
		"Specify only one URL (quote search terms that contain spaces)",
		"只能指定一个网址（搜索词包含空格时请用引号括起来）",
		"URL은 하나만 지정하세요 (검색어에 공백이 있으면 따옴표로 묶으세요)",
	},
	"URL は %d 文字までです": {
		"The URL is limited to %d characters",
		"网址最多 %d 个字符",
		"URL은 최대 %d자입니다",
	},
	"端末を開けません（端末上で実行してください）: %w": {
		"Cannot open the terminal (run ktb in a terminal): %w",
		"无法打开终端（请在终端中运行）: %w",
		"터미널을 열 수 없습니다 (터미널에서 실행하세요): %w",
	},
	"端末を初期化できません（端末上で実行してください）: %w": {
		"Cannot initialize the terminal (run ktb in a terminal): %w",
		"无法初始化终端（请在终端中运行）: %w",
		"터미널을 초기화할 수 없습니다 (터미널에서 실행하세요): %w",
	},

	// 起動画面
	"設定ファイルの FrontPage を表示できません: %v": {
		"Cannot show FrontPage in the configuration file: %v",
		"无法显示配置文件中的 FrontPage：%v",
		"설정 파일의 FrontPage를 표시할 수 없습니다: %v",
	},
	"http:// か https:// で始まる URL か、.md ファイルを指定してください": {
		"Specify a URL starting with http:// or https://, or an .md file",
		"请指定以 http:// 或 https:// 开头的网址，或 .md 文件",
		"http:// 또는 https://로 시작하는 URL이나 .md 파일을 지정하세요",
	},
	"Markdown ファイルとして読めません（256KB まで）": {
		"Cannot read it as a Markdown file (up to 256 KB)",
		"无法作为 Markdown 文件读取（最大 256KB）",
		"Markdown 파일로 읽을 수 없습니다 (최대 256KB)",
	},
	"FrontPage の値は、引用符で囲んで1行に書いてください": {
		"Write the value of FrontPage in quotes on one line",
		"请将 FrontPage 的值用引号括起来写在一行内",
		"FrontPage 값은 따옴표로 묶어 한 줄에 쓰세요",
	},
	"page_overlap の値は、0 から 100 までの整数で書いてください": {
		"Write page_overlap as a whole number from 0 to 100",
		"请将 page_overlap 写为 0 到 100 的整数",
		"page_overlap 값은 0부터 100까지의 정수로 쓰세요",
	},
	"cursor_mode の値は true か false を書いてください": {
		"Write true or false for cursor_mode",
		"请为 cursor_mode 填写 true 或 false",
		"cursor_mode 값은 true 또는 false로 쓰세요",
	},
	"show_ruby の値は true か false を書いてください": {
		"Write true or false for show_ruby",
		"请为 show_ruby 填写 true 或 false",
		"show_ruby 값은 true 또는 false로 쓰세요",
	},
	"設定ファイルの [search] を読み取れません。検索先は \"https://example.com/?q=%s\" のように書いてください": {
		"Cannot read [search] in the configuration file. Write a search URL like \"https://example.com/?q=%s\"",
		"无法读取配置文件中的 [search]。请按 \"https://example.com/?q=%s\" 的形式填写搜索网址",
		"설정 파일의 [search] 를 읽을 수 없습니다. 검색 주소는 \"https://example.com/?q=%s\" 처럼 적으세요",
	},
	"設定ファイルの [color] を読み取れません": {
		"Cannot read [color] in the configuration file",
		"无法读取配置文件中的 [color]",
		"설정 파일의 [color] 를 읽을 수 없습니다",
	},
	"色の指定は、引用符で囲んで1行に書いてください": {
		"Write color values in quotes on one line",
		"请将颜色值用引号括起来写在一行内",
		"색상 값은 따옴표로 묶어 한 줄에 쓰세요",
	},
	"download_dir の値は、引用符で囲んで1行に書いてください": {
		"Write the value of download_dir in quotes on one line",
		"请将 download_dir 的值用引号括起来写在一行内",
		"download_dir 값은 따옴표로 묶어 한 줄에 쓰세요",
	},
	"cookie_file の値は、引用符で囲んで1行に書いてください": {
		"Write the value of cookie_file in quotes on one line",
		"请将 cookie_file 的值用引号括起来写在一行内",
		"cookie_file 값은 따옴표로 묶어 한 줄에 쓰세요",
	},
	"accept_language の値は、\"ja,en;q=0.8\" のように引用符で囲んで1行に書いてください": {
		"Write the value of accept_language in quotes on one line, as in \"ja,en;q=0.8\"",
		"请将 accept_language 的值用引号括起来写在一行内，例如 \"ja,en;q=0.8\"",
		"accept_language 값은 \"ja,en;q=0.8\"처럼 따옴표로 묶어 한 줄에 쓰세요",
	},
	"timeout の値は、1 から 3600 までの整数（秒）で書いてください": {
		"Write timeout as a whole number of seconds from 1 to 3600",
		"请将 timeout 写为 1 到 3600 的整数（秒）",
		"timeout 값은 1부터 3600까지의 정수(초)로 쓰세요",
	},
	"設定ファイルの proxy を読み取れないため通信しません（例: \"http://127.0.0.1:8080\"）": {
		"Not connecting because proxy in the configuration file cannot be read (example: \"http://127.0.0.1:8080\")",
		"无法读取配置文件中的 proxy，因此不进行通信（例如：\"http://127.0.0.1:8080\"）",
		"설정 파일의 proxy를 읽을 수 없어 통신하지 않습니다 (예: \"http://127.0.0.1:8080\")",
	},
	"user_agent の値は、引用符で囲んで1行に書いてください": {
		"Write the value of user_agent in quotes on one line",
		"请将 user_agent 的值用引号括起来写在一行内",
		"user_agent 값은 따옴표로 묶어 한 줄에 쓰세요",
	},
	":%s にはリンク番号か URL を指定してください（例: :%s 1）": {
		":%s takes a link number or URL (e.g. :%s 1)",
		":%s 请指定链接编号或网址（例如 :%s 1）",
		":%s에는 링크 번호나 URL을 지정하세요 (예: :%s 1)",
	},
	"ダウンロード対象のファイルです": {
		"This response is a downloadable file",
		"此响应是可下载的文件",
		"다운로드 대상 파일입니다",
	},
	"ファイルが大きすぎます": {
		"The file is too large",
		"文件过大",
		"파일이 너무 큽니다",
	},
	"保存先フォルダーが決まりません": {
		"Cannot determine the download folder",
		"无法确定保存文件夹",
		"저장할 폴더를 결정할 수 없습니다",
	},
	"http:// か https:// で始まる URL かリンク番号を指定してください": {
		"Specify a link number or a URL starting with http:// or https://",
		"请指定链接编号，或以 http:// 或 https:// 开头的网址",
		"링크 번호나 http:// 또는 https://로 시작하는 URL을 지정하세요",
	},
	"認証情報を含む可能性がある URL はダウンロードできません": {
		"Cannot download a URL that may contain credentials",
		"无法下载可能包含认证信息的网址",
		"인증 정보가 포함될 수 있는 URL은 다운로드할 수 없습니다",
	},
	"KTB に組み込まれたページはダウンロードできません": {
		"Cannot download a built-in page",
		"无法下载 KTB 内置页面",
		"KTB 내장 페이지는 다운로드할 수 없습니다",
	},
	"画面の%sが足りず確認できないためダウンロードしません": {
		"Not enough %s to show the confirmation; not downloading",
		"屏幕%s不足，无法确认，未下载",
		"화면 %s이(가) 부족해 확인할 수 없어 다운로드하지 않습니다",
	},
	"ダウンロード中（Esc で中止）: %s": {
		"Downloading (Esc to cancel): %s",
		"正在下载（按 Esc 取消）: %s",
		"다운로드 중 (Esc로 취소): %s",
	},
	"ダウンロードを中止しました": {
		"Download canceled",
		"已取消下载",
		"다운로드를 취소했습니다",
	},
	"ダウンロード失敗: %s": {
		"Download failed: %s",
		"下载失败: %s",
		"다운로드 실패: %s",
	},
	"保存しました: %s（%s）": {
		"Saved: %s (%s)",
		"已保存: %s（%s）",
		"저장했습니다: %s (%s)",
	},
	"同じ名前のファイルが多すぎるため保存できません": {
		"Cannot save: too many files with the same name",
		"同名文件过多，无法保存",
		"같은 이름의 파일이 너무 많아 저장할 수 없습니다",
	},
	"ダウンロードを取り消しました": {
		"Download canceled",
		"已取消下载",
		"다운로드를 취소했습니다",
	},
	"このファイルをダウンロードしますか？ (y/N)": {
		"Download this file? (y/N)",
		"要下载此文件吗？ (y/N)",
		"이 파일을 다운로드하시겠습니까? (y/N)",
	},
	"ダウンロードする？ (y/N)": {
		"Download? (y/N)",
		"下载吗？ (y/N)",
		"다운로드? (y/N)",
	},
	"表示中のページ・リンク 01・URL をファイルとして保存": {
		"Save the current page, link 01, or a URL to a file",
		"将当前页面、链接 01 或网址保存为文件",
		"현재 페이지, 링크 01 또는 URL을 파일로 저장",
	},
	"Enter で検索、Esc で取り消し": {
		"Enter to search, Esc to cancel",
		"按 Enter 搜索，按 Esc 取消",
		"Enter로 검색, Esc로 취소",
	},
	"検索": {
		"Search",
		"搜索",
		"검색",
	},
	"キー": {
		"Key",
		"按键",
		"키",
	},
	"動作": {
		"Action",
		"功能",
		"동작",
	},
	"URL・検索語句の入力": {
		"Enter a URL or search words",
		"输入网址或搜索词",
		"URL 또는 검색어 입력",
	},
	"戻る / 進む": {
		"Back / forward",
		"后退 / 前进",
		"뒤로 / 앞으로",
	},
	"1行スクロール": {
		"Scroll one line",
		"滚动一行",
		"한 줄 스크롤",
	},
	"1画面スクロール": {
		"Scroll one screen",
		"滚动一屏",
		"한 화면 스크롤",
	},
	"再読込": {
		"Reload",
		"刷新",
		"새로고침",
	},
	"本文のみ / ページ全体の切り替え": {
		"Toggle main content only / full page",
		"切换仅正文 / 整个页面",
		"본문만 / 페이지 전체 전환",
	},
	"画像の ON / OFF の切り替え": {
		"Turn images on / off",
		"打开 / 关闭图片",
		"이미지 켜기 / 끄기",
	},
	"コマンドの入力": {
		"Enter a command",
		"输入命令",
		"명령 입력",
	},
	"終了": {
		"Quit",
		"退出",
		"종료",
	},
	"フォームの欄 F1 の操作": {
		"Operate form field F1",
		"操作表单栏 F1",
		"폼 항목 F1 조작",
	},

	// f キーでの欄の指定
	"このページに入力できる欄はありません": {
		"This page has no form fields",
		"此页面没有可输入的表单栏",
		"이 페이지에는 입력할 수 있는 항목이 없습니다",
	},
	"欄の番号: %s_": {
		"Field number: %s_",
		"表单栏编号: %s_",
		"항목 번호: %s_",
	},
	"欄の番号: %s_（Enter で確定）": {
		"Field number: %s_ (Enter to accept)",
		"表单栏编号: %s_（按 Enter 确定）",
		"항목 번호: %s_ (Enter로 확정)",
	},
	"欄の番号の入力を取り消しました": {
		"Field number canceled",
		"已取消输入表单栏编号",
		"항목 번호 입력을 취소했습니다",
	},

	// ヘルプ
	"ヘルプ": {
		"Help",
		"帮助",
		"도움말",
	},
	"キーとコマンドの一覧": {
		"List of keys and commands",
		"按键和命令一览",
		"키와 명령 목록",
	},
	"← か Ctrl+P を押すと、元のページに戻ります。": {
		"Press ← or Ctrl+P to go back to the previous page.",
		"按 ← 或 Ctrl+P 返回原来的页面。",
		"← 또는 Ctrl+P를 누르면 원래 페이지로 돌아갑니다.",
	},
	"ショートカットキー": {
		"Shortcut keys",
		"快捷键",
		"단축키",
	},
	"リンク 01 を開く（番号が3桁なら 0 0 1）": {
		"Open link 01 (0 0 1 when numbers have three digits)",
		"打开链接 01（编号为三位时按 0 0 1）",
		"링크 01 열기 (번호가 세 자리이면 0 0 1)",
	},
	"戻る": {
		"Back",
		"后退",
		"뒤로",
	},
	"進む": {
		"Forward",
		"前进",
		"앞으로",
	},
	"認証情報を含む URL は編集できません": {
		"Cannot edit a URL that contains login information",
		"无法编辑包含登录信息的网址",
		"로그인 정보가 포함된 URL은 편집할 수 없습니다",
	},
	"表示中の URL の編集": {
		"Edit the current URL",
		"编辑当前网址",
		"현재 URL 편집",
	},
	"1画面下へスクロール": {
		"Scroll down one screen",
		"向下滚动一屏",
		"한 화면 아래로 스크롤",
	},
	"ページの先頭 / 末尾": {
		"Top / bottom of the page",
		"页面开头 / 末尾",
		"페이지 처음 / 끝",
	},
	"入力の取り消し・検索の終了": {
		"Cancel input / end the search",
		"取消输入 / 结束查找",
		"입력 취소 / 찾기 종료",
	},
	"選択中（y コピー / v 文字 / V 行 / Esc 終了）": {
		"Selecting (y copy / v characters / V lines / Esc end)",
		"选择中（y 复制 / v 字符 / V 行 / Esc 结束）",
		"선택 중 (y 복사 / v 문자 / V 줄 / Esc 종료)",
	},
	"カーソルモード（v 文字 / V 行 / Enter 開く / Esc 終了）": {
		"Cursor mode (v characters / V lines / Enter open / Esc end)",
		"光标模式（v 字符 / V 行 / Enter 打开 / Esc 结束）",
		"커서 모드 (v 문자 / V 줄 / Enter 열기 / Esc 종료)",
	},
	"カーソルモードを終了しました": {
		"Cursor mode ended",
		"已退出光标模式",
		"커서 모드를 종료했습니다",
	},
	"カーソルモードの切り替え（v / V で選択、リンクや欄で Enter）": {
		"Toggle cursor mode (v / V to select, Enter on a link or field)",
		"切换光标模式（按 v / V 选择，在链接或栏位上按 Enter）",
		"커서 모드 전환 (v / V로 선택, 링크나 입력란에서 Enter)",
	},
	"選択をやめました": {
		"Selection ended",
		"已取消选择",
		"선택을 종료했습니다",
	},
	"コピーする文字がありません": {
		"There is no text to copy",
		"没有可复制的文字",
		"복사할 문자가 없습니다",
	},
	"長すぎるためコピーできません": {
		"Too long to copy",
		"内容过长，无法复制",
		"너무 길어서 복사할 수 없습니다",
	},
	"コピーできません: %v": {
		"Cannot copy: %v",
		"无法复制：%v",
		"복사할 수 없습니다: %v",
	},
	"%d 文字をコピーしました": {
		"Copied %d characters",
		"已复制 %d 个字符",
		"%d자를 복사했습니다",
	},
	"%d 文字のコピーを端末に頼みました（対応していない端末ではコピーされません）": {
		"Asked the terminal to copy %d characters (does not work in terminals without support)",
		"已请求终端复制 %d 个字符（不支持的终端无法复制）",
		"터미널에 %d자 복사를 요청했습니다 (지원하지 않는 터미널에서는 복사되지 않습니다)",
	},
	"文字 / 行の選択を始める（y でコピー）": {
		"Start selecting characters / lines (y to copy)",
		"开始选择字符 / 行（按 y 复制）",
		"문자 / 줄 선택 시작 (y로 복사)",
	},
	":copy にはリンク番号を指定してください（例: :copy 1）": {
		":copy takes a link number (e.g. :copy 1)",
		":copy 需要指定链接编号（例如 :copy 1）",
		":copy에는 링크 번호를 지정하세요 (예: :copy 1)",
	},
	"KTB に組み込まれたページの URL はコピーできません": {
		"The URL of a page built into KTB cannot be copied",
		"无法复制 KTB 内置页面的网址",
		"KTB에 내장된 페이지의 URL은 복사할 수 없습니다",
	},
	"認証情報を含む可能性がある URL はコピーできません": {
		"Cannot copy a URL that may contain credentials",
		"无法复制可能包含凭据的网址",
		"인증 정보가 포함되었을 수 있는 URL은 복사할 수 없습니다",
	},
	"URL をコピーしました: %s": {
		"Copied the URL: %s",
		"已复制网址：%s",
		"URL을 복사했습니다: %s",
	},
	"URL のコピーを端末に頼みました: %s": {
		"Asked the terminal to copy the URL: %s",
		"已请求终端复制网址：%s",
		"터미널에 URL 복사를 요청했습니다: %s",
	},
	"表示中のページ（リンク 01）の URL をコピー": {
		"Copy the URL of this page (of link 01)",
		"复制当前页面（链接 01）的网址",
		"현재 페이지(링크 01)의 URL 복사",
	},
	"ページがありません": {
		"There is no page",
		"没有页面",
		"페이지가 없습니다",
	},
	":url にはリンク番号を指定してください（例: :url 1）": {
		":url takes a link number (e.g. :url 1)",
		":url 需要指定链接编号（例如 :url 1）",
		":url에는 링크 번호를 지정하세요 (예: :url 1)",
	},
	"リンク 01 の URL を、開かずに表示": {
		"Show the URL of link 01 without opening it",
		"显示链接 01 的网址而不打开",
		"링크 01의 URL을 열지 않고 표시",
	},
	":%s にはリンク番号を指定してください（例: :%s 1）": {
		":%s takes a link number (e.g. :%s 1)",
		":%s 需要指定链接编号（例如 :%s 1）",
		":%s에는 링크 번호를 지정하세요 (예: :%s 1)",
	},
	"この環境では、ほかのブラウザを起動できません": {
		"another browser cannot be started in this environment",
		"在此环境中无法启动其他浏览器",
		"이 환경에서는 다른 브라우저를 실행할 수 없습니다",
	},
	"KTB に組み込まれたページは、ほかのブラウザで開けません": {
		"Pages built into KTB cannot be opened in another browser",
		"无法在其他浏览器中打开 KTB 内置页面",
		"KTB에 내장된 페이지는 다른 브라우저에서 열 수 없습니다",
	},
	"認証情報を含む可能性がある URL は、ほかのブラウザで開けません": {
		"Cannot open a URL that may contain credentials in another browser",
		"无法在其他浏览器中打开可能包含凭据的网址",
		"인증 정보가 포함되었을 수 있는 URL은 다른 브라우저에서 열 수 없습니다",
	},
	"ブラウザで開けません: %v": {
		"Cannot open in the browser: %v",
		"无法在浏览器中打开：%v",
		"브라우저에서 열 수 없습니다: %v",
	},
	"ブラウザで開きました: %s": {
		"Opened in the browser: %s",
		"已在浏览器中打开：%s",
		"브라우저에서 열었습니다: %s",
	},
	"表示中のページ（リンク 01）を、OS の既定のブラウザで開く": {
		"Open this page (link 01) in the default browser of the OS",
		"在系统默认浏览器中打开当前页面（链接 01）",
		"현재 페이지(링크 01)를 OS 기본 브라우저에서 열기",
	},
	"以前の入力 / 次の入力": {
		"Previous / next input",
		"上一条 / 下一条输入",
		"이전 입력 / 다음 입력",
	},
	"整形済みテキストの長い行を折り返します": {
		"Long lines of preformatted text are wrapped",
		"预格式化文本的长行将自动换行",
		"서식 있는 텍스트의 긴 줄을 줄바꿈합니다",
	},
	"整形済みテキストの長い行を折り返しません": {
		"Long lines of preformatted text are not wrapped",
		"预格式化文本的长行不换行",
		"서식 있는 텍스트의 긴 줄을 줄바꿈하지 않습니다",
	},
	"整形済みテキストの長い行の折り返しの切り替え": {
		"Toggle wrapping of long lines of preformatted text",
		"切换预格式化文本长行的换行",
		"서식 있는 텍스트의 긴 줄 줄바꿈 전환",
	},
	"ページ内検索": {
		"Find in page",
		"页内查找",
		"페이지 내 찾기",
	},
	"検索中は、次 / 前の候補へ移動": {
		"While searching: next / previous match",
		"查找时：下一个 / 上一个匹配项",
		"찾는 중: 다음 / 이전 항목",
	},
	"見つかりません": {
		"Not found",
		"未找到",
		"찾을 수 없습니다",
	},
	"見つかりません（本文のみを検索。Ctrl+T でページ全体）": {
		"Not found in the main content (Ctrl+T for the full page)",
		"正文中未找到（按 Ctrl+T 显示整个页面）",
		"본문에서 찾을 수 없습니다 (Ctrl+T로 전체 페이지)",
	},
	"検索 %d/%s（n 次 / N 前 / Esc 終了）": {
		"Match %d/%s (n next / N previous / Esc end)",
		"匹配 %d/%s（n 下一个 / N 上一个 / Esc 结束）",
		"찾기 %d/%s (n 다음 / N 이전 / Esc 종료)",
	},
	"検索の入力を取り消しました": {
		"Search input canceled",
		"已取消查找输入",
		"찾기 입력을 취소했습니다",
	},
	"検索を終えました": {
		"Search ended",
		"已结束查找",
		"찾기를 종료했습니다",
	},
	":find には検索する語句を指定してください": {
		"Specify the text to find for :find",
		"请为 :find 指定要查找的内容",
		":find에는 찾을 말을 지정하세요",
	},
	"コマンド": {
		"Command",
		"命令",
		"명령",
	},
	"URL を開く（または検索する）": {
		"Open a URL (or search)",
		"打开网址（或搜索）",
		"URL 열기 (또는 검색)",
	},
	"リンク 12 を開く": {
		"Open link 12",
		"打开链接 12",
		"링크 12 열기",
	},
	"フォームの欄 F1 に値を入れる": {
		"Set the value of form field F1",
		"填写表单栏 F1",
		"폼 항목 F1에 값 입력",
	},
	"最初の（2番目の）フォームを送信": {
		"Submit the first (second) form",
		"提交第一个（第二个）表单",
		"첫 번째(두 번째) 폼 전송",
	},
	"入力中のキー": {
		"Keys while typing",
		"输入时的按键",
		"입력 중의 키",
	},
	"確定 / 取り消し": {
		"Accept / cancel",
		"确定 / 取消",
		"확정 / 취소",
	},
	"カーソルの移動": {
		"Move the cursor",
		"移动光标",
		"커서 이동",
	},
	"行の先頭 / 末尾": {
		"Start / end of the line",
		"行首 / 行尾",
		"줄 처음 / 끝",
	},
	"1文字削除": {
		"Delete one character",
		"删除一个字符",
		"한 글자 삭제",
	},
	"行を消去": {
		"Clear the line",
		"清除整行",
		"줄 지우기",
	},
}
