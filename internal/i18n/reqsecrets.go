package i18n

// The string about an agent reading a request's secrets, kept apart from
// the main tables so that work on other parts merges cleanly.

func init() { add(jaReqSecrets, hantReqSecrets) }

var jaReqSecrets = map[string]string{
	"读取一个请求的完整内容，包括其中的密码和令牌": "リクエスト 1 件の内容全体を、パスワードやトークンも含めて読み取る",
}

var hantReqSecrets = map[string]string{
	"读取一个请求的完整内容，包括其中的密码和令牌": "讀取一個請求的完整內容，包括其中的密碼和權杖",
}
