package i18n

// The strings of the Apple TV's purchase (app_store.go, ui_store.go); those it
// shares with the tier an iPhone buys are in processing.go.

func init() { add(jaStore, hantStore) }

var jaStore = map[string]string{
	"请稍候…": "お待ちください…",
	"在 Apple TV 上开启 VPN 需要先购买": "Apple TV で VPN をオンにするには、先に購入が必要です",
	"开启后，所有应用都会通过 Bowel 上网。在 Apple TV 上开启需要单独购买，一次付费。": "オンにすると、すべてのアプリが Bowel を通して通信します。Apple TV では別途購入が必要です（買い切り）。",
	"已购买": "購入済み",
	"用同一个 Apple 账户登录的 Apple TV 上都能开启 VPN":                                 "同じ Apple Account でサインインしている Apple TV なら、どれでも VPN をオンにできます",
	"在 Apple TV 上开启 VPN 需要单独购买。没有订阅，由 App Store 收款":                       "Apple TV で VPN を使うには別途購入が必要です。サブスクリプションではありません。支払いは App Store を通じて行います",
	"在 iPhone、iPad 或 Apple TV 上买过的，用同一个 Apple 账户恢复":                       "iPhone、iPad、Apple TV のいずれかで購入済みなら、同じ Apple Account で復元できます",
	"已购买，可以开启 VPN 了":                                                      "購入しました。VPN をオンにできます",
	"在 Apple TV 上开启 VPN 需要单独购买。一次付费，没有订阅。":                                "Apple TV で VPN を使うには別途購入が必要です。買い切りで、サブスクリプションではありません。",
	"也可以在 iPhone 或 iPad 上买，在 Bowel 的「设置 › 关于」里。用同一个 Apple 账户买过的，在这里恢复就行。": "iPhone や iPad でも、Bowel の「設定 › 情報」から購入できます。同じ Apple Account で購入済みなら、ここで復元できます。",
	"以后再说": "あとで",
}

var hantStore = map[string]string{
	"请稍候…": "請稍候…",
	"在 Apple TV 上开启 VPN 需要先购买": "在 Apple TV 上開啟 VPN 需要先購買",
	"开启后，所有应用都会通过 Bowel 上网。在 Apple TV 上开启需要单独购买，一次付费。": "開啟後，所有應用程式都會透過 Bowel 上網。在 Apple TV 上開啟需要單獨購買，一次付費。",
	"已购买": "已購買",
	"用同一个 Apple 账户登录的 Apple TV 上都能开启 VPN":                                 "用同一個 Apple 帳號登入的 Apple TV 上都能開啟 VPN",
	"在 Apple TV 上开启 VPN 需要单独购买。没有订阅，由 App Store 收款":                       "在 Apple TV 上開啟 VPN 需要單獨購買。沒有訂閱，由 App Store 收款",
	"在 iPhone、iPad 或 Apple TV 上买过的，用同一个 Apple 账户恢复":                       "在 iPhone、iPad 或 Apple TV 上買過的，用同一個 Apple 帳號回復",
	"已购买，可以开启 VPN 了":                                                      "已購買，可以開啟 VPN 了",
	"在 Apple TV 上开启 VPN 需要单独购买。一次付费，没有订阅。":                                "在 Apple TV 上開啟 VPN 需要單獨購買。一次付費，沒有訂閱。",
	"也可以在 iPhone 或 iPad 上买，在 Bowel 的「设置 › 关于」里。用同一个 Apple 账户买过的，在这里恢复就行。": "也可以在 iPhone 或 iPad 上買，在 Bowel 的「設定 › 關於」裡。用同一個 Apple 帳號買過的，在這裡回復就行。",
	"以后再说": "以後再說",
}
