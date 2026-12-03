package i18n

// The strings of a node test that failed because the node's server name did
// not resolve (#413), kept apart from the main tables so that work on other
// parts merges cleanly. 节点域名策略 is the DNS setting for the nodes' names.

func init() {
	for k, v := range jaNodeDNS {
		jaTable[k] = v
	}
	for k, v := range hantNodeDNS {
		hantTable[k] = v
	}
}

var jaNodeDNS = map[string]string{
	"域名未解析":   "名前を解決できません",
	"节点域名未解析": "ノードドメインを解決できません",
	"%s 的节点域名大多没有解析出来，可能要用它自己的 DNS：在 设置 › DNS › 节点域名策略 里为这些域名指定它的服务器":            "%s のノードドメインの多くが解決できませんでした。この Provider 自身の DNS が必要かもしれません。設定 › DNS › ノードドメイン用ポリシー で、これらのドメインにそのサーバを指定してください",
	"失败的节点大多是域名没有解析出来，可能要用这个 Provider 自己的 DNS：在 设置 › DNS › 节点域名策略 里为这些域名指定它的服务器": "失敗したノードの多くはドメインを解決できませんでした。この Provider 自身の DNS が必要かもしれません。設定 › DNS › ノードドメイン用ポリシー で、これらのドメインにそのサーバを指定してください",
}

var hantNodeDNS = map[string]string{
	"域名未解析":   "網域未解析",
	"节点域名未解析": "節點網域未解析",
	"%s 的节点域名大多没有解析出来，可能要用它自己的 DNS：在 设置 › DNS › 节点域名策略 里为这些域名指定它的服务器":            "%s 的節點網域大多沒有解析出來，可能要用它自己的 DNS：在 設定 › DNS › 節點網域策略 裡為這些網域指定它的伺服器",
	"失败的节点大多是域名没有解析出来，可能要用这个 Provider 自己的 DNS：在 设置 › DNS › 节点域名策略 里为这些域名指定它的服务器": "失敗的節點大多是網域沒有解析出來，可能要用這個 Provider 自己的 DNS：在 設定 › DNS › 節點網域策略 裡為這些網域指定它的伺服器",
}
