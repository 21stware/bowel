package i18n

// The strings of `bowel mcp` that leaves Bowel closed (#789), kept apart
// from the main tables so that work on other parts merges cleanly.

func init() { add(jaMCPAutoStart, hantMCPAutoStart) }

var jaMCPAutoStart = map[string]string{
	"允许 MCP 自动启动 Bowel": "MCP による Bowel の自動起動を許可",
	"AI 客户端一启动就会连接 MCP，Bowel 没开时会被打开。关闭后，Bowel 只由你打开；没开时，agent 的调用会失败，并提示先打开它": "AI クライアントは起動するとすぐ MCP に接続し、Bowel が起動していなければ開きます。オフにすると Bowel を開くのはあなただけです。起動していない間、エージェントの呼び出しは失敗し、先に開くよう伝えます",
	"关闭后，打开 AI 客户端时不会启动 Bowel；Bowel 没开时，agent 的调用会失败，并提示先打开它":                  "オフにすると、AI クライアントを開いても Bowel は起動しません。起動していない間、エージェントの呼び出しは失敗し、先に開くよう伝えます",
	"Bowel 没有打开，而且设置为不由 MCP 启动。请让用户先打开 Bowel，再调用一次。":                           "Bowel は起動しておらず、MCP からは起動しない設定です。ユーザーに Bowel を開いてもらってから、もう一度呼び出してください。",
	"Bowel 还没回答就退出了，不确定这次调用有没有生效。请让用户重新打开 Bowel，先看看现在的状态，再决定要不要重试。":            "Bowel が応答する前に終了したため、この呼び出しが反映されたかどうかは分かりません。ユーザーに Bowel を開き直してもらい、現在の状態を確認してから再試行するか決めてください。",
	"Bowel 开着，但没有应答。请让用户退出 Bowel，重新打开后再调用一次。":                                  "Bowel は起動していますが、応答しません。ユーザーに Bowel を終了して開き直してもらってから、もう一度呼び出してください。",
	"%s 只能单独用在 bowel mcp 后面": "%s は bowel mcp とだけ一緒に使えます",
	"Bowel 没开时不启动它，agent 的调用会失败；不加时按设置 mcpAutoStart（默认会启动）": "Bowel が起動していなくても起動せず、エージェントの呼び出しは失敗します。付けない場合は設定 mcpAutoStart に従います（既定では起動します）",
}

var hantMCPAutoStart = map[string]string{
	"允许 MCP 自动启动 Bowel": "允許 MCP 自動啟動 Bowel",
	"AI 客户端一启动就会连接 MCP，Bowel 没开时会被打开。关闭后，Bowel 只由你打开；没开时，agent 的调用会失败，并提示先打开它": "AI 用戶端一啟動就會連線 MCP，Bowel 沒開啟時會被開啟。關閉後，Bowel 只由你開啟；沒開啟時，agent 的呼叫會失敗，並提示先開啟它",
	"关闭后，打开 AI 客户端时不会启动 Bowel；Bowel 没开时，agent 的调用会失败，并提示先打开它":                  "關閉後，開啟 AI 用戶端時不會啟動 Bowel；Bowel 沒開啟時，agent 的呼叫會失敗，並提示先開啟它",
	"Bowel 没有打开，而且设置为不由 MCP 启动。请让用户先打开 Bowel，再调用一次。":                           "Bowel 沒有開啟，而且設定為不由 MCP 啟動。請讓使用者先開啟 Bowel，再呼叫一次。",
	"Bowel 还没回答就退出了，不确定这次调用有没有生效。请让用户重新打开 Bowel，先看看现在的状态，再决定要不要重试。":            "Bowel 還沒回答就結束了，不確定這次呼叫有沒有生效。請讓使用者重新開啟 Bowel，先看看現在的狀態，再決定要不要重試。",
	"Bowel 开着，但没有应答。请让用户退出 Bowel，重新打开后再调用一次。":                                  "Bowel 開著，但沒有回應。請讓使用者結束 Bowel，重新開啟後再呼叫一次。",
	"%s 只能单独用在 bowel mcp 后面": "%s 只能單獨用在 bowel mcp 後面",
	"Bowel 没开时不启动它，agent 的调用会失败；不加时按设置 mcpAutoStart（默认会启动）": "Bowel 沒開啟時不啟動它，agent 的呼叫會失敗；不加時依設定 mcpAutoStart（預設會啟動）",
}
