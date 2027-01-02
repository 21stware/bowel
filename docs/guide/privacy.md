# Privacy policy

This policy covers the Bowel apps, bowel.dev and cloud.bowel.dev. Bowel is operated by Willingforce LLC, a limited liability company in New Mexico, USA ("we").

**Bowel needs no account, and without one we don't collect your data.** There are no analytics, no advertising and no crash reports sent to us. [Bowel Cloud and Bowel Team](#bowel-cloud-and-bowel-team) are optional, have an account, and keep what is listed below. We run no proxy or VPN servers: your traffic goes to the nodes you add, never to us.

**We don't sell, use or disclose to third parties any data that goes through the VPN, for any purpose.** We never receive it, except for the hourly summaries a team can turn on for its own members, described below.

## What stays on your device

- Your subscriptions, nodes, route groups and settings.
- Traffic totals for today and this month, the IP addresses and places found for your nodes and for your own connection, and the core's log.
- The list of recent connections. It is kept in memory only, and is gone when Bowel quits.
- If you turn on [request handling](requests.md), the requests and responses of the sites you picked, which may include passwords. These too are kept in memory only: they are gone when Bowel quits on a computer, and when the VPN turns off on a phone or a tablet. The certificate used to decrypt them is made on your device, and its key never leaves it.

On a phone or a tablet, deleting the app deletes them. On a computer, delete Bowel's data folder too.

What you export, share or back up goes only where you send it: a file, a link, another device, or the WebDAV server you enter. If you connect an AI agent to Bowel on a computer, what it reads goes where that agent sends it. If you back up your device, for example to iCloud, the system may include Bowel's data.

## Whom Bowel connects to

To do its work, Bowel connects to services that others run. Each sees the IP address the request comes from, which is your own or your node's, and handles it under its own policy.

| Who | When | What they get |
|---|---|---|
| Your providers, and the addresses of rule sets and service packs you add | When you add them, and when they update | The address you added, and the name and version of the proxy core |
| Your nodes | While Bowel is on | The traffic your rules send to them |
| DNS servers | While Bowel is on | The names your apps look up. Unless you change them, these are the public servers of Tencent (`doh.pub`, `119.29.29.29`) and Alibaba (`dns.alidns.com`, `223.5.5.5`), and for some route groups those of Cloudflare and Google. You can change them under Settings › DNS |
| Cloudflare | While Bowel is running, and when you test a node | Requests that measure a node's delay and speed, and that tell where a connection leaves from. One of them goes out directly, to show your own location |
| Services with a route group of their own, such as OpenAI | When a node is tested for them | A test request, with nothing about you in it |
| jsDelivr | About once a month, and when you update the rule data | Requests for public databases of IP addresses and domains |
| bowel.dev, on GitHub Pages | When Settings › Appearance shows the skin gallery, and when you open the pack gallery; when you download a skin, or import a configuration whose skin this device doesn't have; and once a day if you use a pack from the gallery | Requests for the lists, preview pictures and files |
| GitHub | On desktop and Android, to look for a new version. On iOS the App Store does this | A request for the latest release |

## Your local network

Bowel shows itself to other devices on the same network, so that two of them can pass a configuration on. They see the device's name, which you can change, and a random number that tells this copy of Bowel apart. Nothing is handed over until you send it, and nothing is taken until you accept it. This never leaves your network. On iOS you can turn it off in the system's settings, under Local Network.

## The camera

Bowel uses the camera only to read QR codes, when you ask it to. Pictures are read on the device and not kept.

## Buying Bowel

Purchases in the App Store are handled by Apple. We get sales reports, which don't say who you are, and never your payment details. The app asks the App Store on your device which purchases you have, and keeps the answer there.

If you buy Bowel Pro on bowel.dev, Stripe takes the payment and handles your card and billing details under [its own policy](https://stripe.com/privacy). We get your email address, your country and what you paid, and never your full card number. We use them to send your key, to help you and to refund you, and keep them as long as tax law asks us to.

When you activate a key, Bowel sends it to our server at pro.bowel.dev, with a number worked out from your device. The number only counts how many devices the key is on, and we can't tell from it which device is yours. It is deleted when you turn Bowel Pro off on that device.

macOS and Android treat the name of a Wi-Fi network as a location, so switching by Wi-Fi asks for the location permission there. Bowel uses it only to read that name, which stays on your device.

A steady exit measures where its node comes out: about every 10 minutes while it is on, and when a node is to stand in, Bowel opens Cloudflare's `cdn-cgi/trace` through that node. Cloudflare sees the node's address, not yours.

## Bowel Cloud and Bowel Team

These are optional and need an account on cloud.bowel.dev. Your traffic still never goes through us.

| What we keep | How long |
|---|---|
| Your email address | Until you delete the account |
| The state of your subscription, and Stripe's numbers for it, which don't say who you are | They stay after you delete the account. Stripe keeps its own payment records |
| Each device's name, system and Bowel version, when it was last seen, whether Bowel is on and in which mode, and a number worked out from the device | Until you remove the device |
| Your setup, encrypted on your device with your sync password. We can't read it | The last 30 versions |
| The latest diagnosis of a device: what was checked and numbers, without node names or web addresses | Until the next one, or until you remove the device |
| What you told a device to do from the web page | 7 days |
| A team's name, its members' email addresses and roles, its rules, and its servers' addresses | Until the team is deleted |
| What a team's admins changed | 1 year |
| A team's usage records, only if an admin turns them on | 7, 30 or 90 days, as the team chose. 30 unless changed |
| Each browser signed in to cloud.bowel.dev: its name and system, such as "Chrome · macOS", how you signed in, and when it was last used | Until you sign out there, or 30 days after you signed in |
| The address a sign-in code was sent to | 1 day |
| Your IP address and email address, to stop too many sign-in attempts | About an hour, then deleted within another hour |

**Usage records** hold, for each hour: the member and the device, the domain, the app, how much data, and how often it was blocked. They never hold full web addresses or what is in a page. The team's admins can see them. Members are told on the invitation and in the app.

If you sign in with Google, we ask Google only for your email address. Google learns that you signed in to Bowel Cloud.

Cloudflare runs the service and stores the data, Resend sends the sign-in codes, and Stripe takes the payments. We don't sell this data or use it for advertising.

When you delete your account or your team, the rest is removed from the service at once. If you were in someone else's team, its record of what admins changed keeps your email address for up to a year. Backups of the database may hold it for up to 30 more days.

## When you write to us

If you email us or open an issue, we use what you send to answer you, and nothing else. Issues on GitHub are public: take subscription links and passwords out of logs first. To have an email deleted, ask us.

## Children

Bowel isn't directed at children, and we don't knowingly collect data from anyone.

## Changes

When this policy changes, the new version appears on this page. Its earlier versions are in the [history of this file](https://github.com/21stware/bowel/commits/main/docs/guide/privacy.md).

## Contact

Willingforce LLC, [support@willingforce.com](mailto:support@willingforce.com)
