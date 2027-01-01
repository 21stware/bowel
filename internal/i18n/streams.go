package i18n

// The strings about a request's timing and the events of a stream, kept
// apart from the main tables so that work on other parts merges cleanly.

func init() { add(jaStreams, hantStreams) }

var jaStreams = map[string]string{
	"流式内容（SSE）没有固定的结尾，改内容的规则不处理它。": "ストリーム（SSE）には決まった終わりがないため、内容を変えるルールは適用されません。",
	"等待 %s": "待機 %s",
	"接收 %s": "受信 %s",
	"共 %d 个事件，这里显示前 %d 个，复制会带上全部": "全 %d 件のイベントのうち先頭の %d 件を表示しています。コピーするとすべて含まれます",
}

var hantStreams = map[string]string{
	"流式内容（SSE）没有固定的结尾，改内容的规则不处理它。": "串流內容（SSE）沒有固定的結尾，改內容的規則不處理它。",
	"等待 %s": "等待 %s",
	"接收 %s": "接收 %s",
	"共 %d 个事件，这里显示前 %d 个，复制会带上全部": "共 %d 個事件，這裡顯示前 %d 個，複製會帶上全部",
}
