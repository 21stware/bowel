package i18n

// The strings about taking back an agent's change, kept apart from the main
// tables so that work on other parts merges cleanly.

func init() { add(jaAgentUndo, hantAgentUndo) }

var jaAgentUndo = map[string]string{
	"已撤销": "取り消し済み",
	"这部分设置后来又改过，没有撤销": "この設定はその後また変更されているため、取り消しませんでした",
}

var hantAgentUndo = map[string]string{
	"已撤销": "已復原",
	"这部分设置后来又改过，没有撤销": "這部分設定後來又改過，沒有復原",
}
