package main

// App rules and the list of apps that skip Bowel, on Android: an app on
// the list connects outside the VPN, where no rule sees it. As the Flutter
// app did (mobile/flutter/lib/pages/routing.dart, docs/platform-parity.md),
// a rule for an app on the saved list is refused, and one whose app was
// put on the list afterwards is marked.

import (
	"fmt"
	"slices"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

// vpnExcludes is whether the list keeps apps out of the VPN: Android's
// alone. Tests turn it on.
var vpnExcludes = onAndroid

// excludedApps is the saved list of apps that skip Bowel, which the
// running VPN takes up when it next starts; nil where there is none.
func excludedApps(s settings.Settings) []string {
	if !vpnExcludes {
		return nil
	}
	return s.VPNExcluded
}

// appSkipsBowel says whether r is a rule for an app on excluded: from the
// VPN's next start no rule sees that app's traffic.
func appSkipsBowel(r routes.UserRule, excluded []string) bool {
	return r.Kind == routes.KindApp && slices.Contains(excluded, r.Value)
}

// skipsBowelErr is why a rule for app name, on the list, is refused.
func skipsBowelErr(name string) error {
	return fmt.Errorf(i18n.T("%s 已设为不走 Bowel（设置 ›「不走 Bowel 的 App」），重新连接 VPN 后它的连接不经过 Bowel，这条规则不会生效。先在那里打开它。",
		"%s is set to skip Bowel (Settings › Apps that skip Bowel): once the VPN reconnects its connections bypass Bowel and this rule would not match. Turn it on there first."), name)
}

// skipsBowelWord marks a rule whose app was put on the list after it.
func skipsBowelWord() string {
	return i18n.T("已设为不走 Bowel，重新连接后规则不生效", "Set to skip Bowel; rule stops matching after a reconnect")
}

// appRuleRoute is the route group of the rule for app pkg, if one has one:
// putting the app on the list says that rule stops matching.
func appRuleRoute(rules []routes.UserRule, pkg string) (string, bool) {
	for _, r := range rules {
		if r.Kind == routes.KindApp && r.Value == pkg {
			return r.Route, true
		}
	}
	return "", false
}
