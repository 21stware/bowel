package i18n

// The strings about who holds a port (procinfo.Holder), kept apart from the
// main tables so that work on other parts merges cleanly.

func init() { add(jaPortHolder, hantPortHolder) }

var jaPortHolder = map[string]string{
	"端口 %d 被 %s（PID %d）占用": "ポート %d は %s（PID %d）が使用中です",
	"端口 %s 被 %s（PID %d）占用，代理没有在监听。关掉那个程序后重启 Bowel，或换一个端口": "ポート %s は %s（PID %d）が使用中のため、プロキシは待ち受けていません。そのプログラムを閉じて Bowel を再起動するか、別のポートを選んでください",
}

var hantPortHolder = map[string]string{
	"端口 %d 被 %s（PID %d）占用": "連接埠 %d 被 %s（PID %d）佔用",
	"端口 %s 被 %s（PID %d）占用，代理没有在监听。关掉那个程序后重启 Bowel，或换一个端口": "連接埠 %s 被 %s（PID %d）佔用，代理沒有在監聽。關閉該程式後重新啟動 Bowel，或換一個連接埠",
}
