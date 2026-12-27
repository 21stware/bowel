package i18n

// The strings of an Apple TV: the code in place of a browser
// (ui_tv_apple.go), and what the pages say without files.

func init() { add(jaAppleTV, hantAppleTV) }

var jaAppleTV = map[string]string{
	"在手机上打开": "スマホで開く",
	"电视上没有浏览器。用手机扫描二维码，打开这个网页。":                 "テレビにはブラウザがありません。スマホで QR コードを読み取り、このページを開いてください。",
	"把设置、Provider、规则和规则集备份到你的 WebDAV 服务器，换机时恢复": "設定、Provider、ルール、ルールセットを自分の WebDAV サーバーにバックアップし、機器を替えたときに復元します",
	"从链接": "リンクから",
	"输入服务包或分组包的 https 链接。GitHub 和 gist 的页面链接也可以。": "サービスパックまたはグループパックの https リンクを入力します。GitHub や gist のページのリンクも使えます。",
	"输入订阅链接或节点链接": "サブスクリプション URL またはノードリンクを入力",
	"输入一条节点链接":    "ノードのリンクを入力する",
	"输入规则集链接。":    "ルールセットのリンクを入力します。",
}

var hantAppleTV = map[string]string{
	"在手机上打开": "在手機上打開",
	"电视上没有浏览器。用手机扫描二维码，打开这个网页。":                 "電視上沒有瀏覽器。用手機掃描 QR 碼，打開這個網頁。",
	"把设置、Provider、规则和规则集备份到你的 WebDAV 服务器，换机时恢复": "把設定、Provider、規則和規則集備份到你的 WebDAV 伺服器，換機時還原",
	"从链接": "從連結",
	"输入服务包或分组包的 https 链接。GitHub 和 gist 的页面链接也可以。": "輸入服務包或分組包的 https 連結。GitHub 和 gist 的頁面連結也可以。",
	"输入订阅链接或节点链接": "輸入訂閱連結或節點連結",
	"输入一条节点链接":    "輸入一條節點連結",
	"输入规则集链接。":    "輸入規則集連結。",
}
