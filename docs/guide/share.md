# Sharing and links

To give someone a provider, you send its link: the subscription link, or the node links you pasted in. This page covers how to share, which links Bowel understands, and what the coming `bowel://` links will look like. 中文版见 [share.zh-CN.md](share.zh-CN.md)。

## Share a provider

In Providers, open a provider:

- **Copy link** / **Copy links**: puts the subscription link or the node links on the clipboard, for the other person to paste.
- **QR code**: shows the same as a QR code, with Save image…. Bowel, Clash Meta, Shadowrocket and other clients can scan it.

On Android, tap a provider's More and choose Share for the same QR code and Copy link; when the content is too long for a QR code, only the link can be copied.

Only subscriptions and node links can be shared. A local YAML file has no link to send; to share it, send the file itself.

**A link works like the account.** A subscription link usually carries your token: whoever has it can use your traffic and see your nodes. Only send it to people you trust, and if it goes to the wrong person, reset the subscription link with your provider.

## Links Bowel understands

When you paste into Add provider or scan a QR code, Bowel tells from the content what it is:

| Content | Example | Added as |
|---|---|---|
| Subscription link | one line of `https://…` or `http://…` | a subscription, downloaded and updated on a schedule |
| Node links, one per line | `vmess://` `vless://` `trojan://` `ss://` `ssr://` `hysteria://` `hysteria2://` `hy2://` `tuic://` `wireguard://` `wg://` `anytls://` `socks://` `socks5://` `http://` `https://` `mieru://` `snell://` | node links: these nodes |
| Clash / mihomo YAML | contains `proxies:` or `proxy-providers:` | a config file |

A single `http(s)://` line is always taken as a subscription; to add an HTTP proxy as a node, paste it together with other node links: more than one line is taken as node links.

### Other clients' install links

The one-click import buttons and QR codes of many subscription services hold another client's install link. When you scan such a QR code on a computer, Bowel takes the subscription link out of it and adds that:

| Link | What is taken |
|---|---|
| `clash://install-config?url=<subscription link>` | the `url` parameter |
| `clashx://`, `clash-meta://`, `mihomo://`, `stash://`, `clashmi://`, `flclash://` with `?url=` | the `url` parameter |
| `sub://<subscription link in Base64>#name` (Shadowrocket) | the decoded link |

For now only scanning on a computer does this; pasting an install link, or scanning it on the phone, isn't recognized yet. Paste what follows `url=` (URL-decoded) instead. Clicking such a link on a web page doesn't open Bowel either: Bowel registers no link scheme yet.

## bowel:// links (planned)

This section is a design that has been agreed but not built: the current version does not take these links.

```text
bowel://add-provider?url=<subscription link>
bowel://add-pack?url=<service pack link>
```

- The `url` parameter is URL-encoded, and only `https://` links are taken.
- `add-provider` adds a subscription; `add-pack` imports a service pack: a set of site rules, rule sets and apps, optionally with the route group settings it asks for. Links to a GitHub file page or a gist page are turned into their raw links.
- **Nothing takes effect silently.** Any web page can trigger such a link, so Bowel only opens a window that names the source's domain and what would be added, and waits for you to confirm.
- A setting will let Bowel take `clash://install-config` too. It is off by default, since it would compete for those links with other Clash clients you have installed.
- Planned for Windows, macOS, Linux and Android, handled whether Bowel is already running or not.

If you need it, or have thoughts on the format, [open an issue](https://github.com/21stware/bowel/issues) on GitHub.
