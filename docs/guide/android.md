# Android

The Android app runs the same mihomo core as the desktop, with the same route groups and rules, and the two share one backup file. This page covers what is different on Android: the system VPN, the Quick Settings tile, apps that skip Bowel, TV boxes, and where things are. What Android doesn't have is in [Known limits](limits.md).

## The system VPN

On Android, takeover is the system VPN. Turn on "VPN" under Settings › Connection, or use the Quick Settings tile. The first time, the system asks whether Bowel may set up a VPN connection; it connects once you allow it.

- While the VPN is on, Bowel has a notification with the upload and download speeds of proxied and direct traffic. Tap it to return to Bowel, or tap "Disconnect" to turn the VPN off. The speeds don't refresh while the screen is off.
- Android allows one VPN at a time. When another VPN app (the Tailscale app included) connects, the system takes the VPN away from Bowel and Bowel disconnects; turn it on in Bowel again afterwards. To reach a tailnet from Bowel, use its built-in Tailscale: see [Tailscale and Headscale](headscale.md#on-android).

### Always-on VPN

Bowel doesn't turn the VPN back on by itself after the phone restarts. To take over from startup, use the system's always-on VPN: Settings › Connection › "Always-on VPN" opens the system's VPN settings, where you pick Bowel and turn it on. The system settings usually also have "Block connections without VPN", which keeps every other app offline while the VPN isn't connected; choose as you need.

### Hide from Recents

Some phones stop the VPN when Recents is cleared. With "Hide from Recents" on under Settings › Connection, Bowel no longer shows in Recents, so clearing them doesn't take it along. Once it is hidden, return to Bowel from its home screen icon or from the notification.

## The Quick Settings tile

Add the "Bowel" tile to the Quick Settings panel you pull down (edit the panel and drag it in). The tile is lit while the VPN runs.

- **Tap**: turns the VPN on or off. On a locked phone it asks you to unlock first. If Bowel has not yet been allowed to run a VPN, a tap opens Bowel to give that permission in the app.
- **Long-press**: opens Bowel.

## Apps that skip Bowel

Settings › Connection › "Apps that skip Bowel" is an exclusion list: apps turned off there bypass the VPN entirely and connect directly, where none of Bowel's rules reach them. You can search the apps by name.

- Changes apply after the VPN reconnects.
- The list doesn't choose a node for an app. To send an app through a route group or node of your choice, add an "App" rule to that route group, which needs Android 10 or later; see [Routing by app](routes.md#routing-by-app). An app already on the list can't be given an "App" rule; for an app with a rule that is put on the list afterwards, Bowel says the rule stops matching once the VPN reconnects.
- Bowel has no mode that proxies only chosen apps.

### Import and export

On the list's page, "Export" copies the excluded package names to the clipboard, one per line, and "Import" reads them back. On import you choose "Add to the current ones" or "Replace the current ones". Apps not installed on this device are kept too, and apply once installed.

Import picks package names out of text with any separators, another client's JSON included. Note that the list other clients usually export is of apps to proxy, which means the opposite here: the apps on it would skip Bowel.

## TV boxes

Bowel runs on Android TVs and TV boxes: it has an entry on the TV's launcher and works with a remote. A 32-bit box takes the `-armv7.apk`; see [Install](install.md#install). Typing with a remote is slow, so links and settings for the TV can be sent from a phone. The phone must be on the same network as the TV, and the TV on Wi-Fi or a wired network.

### Send a link from a phone

While the TV's "Provider" list is still empty, its page shows "Add your first Provider from a phone"; after that, a "Send a link from a phone" button sits beside the search field. The TV shows a QR code and an address: scan it with a phone or open the address in the phone's browser, paste a subscription or node link, and send it.

- Receiving stops once a link is added. It also stops after 5 minutes with nothing sent, when the window is closed or you leave Bowel, or after too many wrong requests; "Start again" gives a new address.
- The address carries a random part that only someone who can see the TV's screen knows.

On a device that isn't a TV, the same thing is under "More ways to add" on the Provider page.

### Set up from a phone

On the TV, Settings starts with Phone › "Set up from a phone". Scanning its code opens a settings page in the phone's browser, where you can:

- add Providers (subscription or node links, one a line, several node links at once) and rename the ones there
- add rules and import rule sets
- change Tailscale's device name, control server, MagicDNS domain and auth key
- edit the apps that skip Bowel (one package name a line)
- change the theme color and the core options

Each save is stored on the TV at once. The page stops working once its window on the TV is closed, or after 10 minutes unused.

## Backup and restore

Settings › "Backup and restore" saves the settings, Providers, rules and rule sets as a `.bowel` file, the same kind of file the desktop exports, so either can restore the other.

**Local file**:

- "Export configuration" saves a file for another phone or a reinstall; this device's own settings stay out of it.
- "Import configuration (merge)" adds only the Providers this device lacks, replacing and deleting nothing, and leaves the settings and rule sets alone. "Import configuration (overwrite)" replaces this device's Providers, rules and rule sets with the file's.
- "Configuration file password" is optional: with one, an exported file is encrypted with it, and it opens an encrypted file on import.
- "Undo the last import" puts the configuration back as it was before the last import or restore; doing it again brings back that import.

**WebDAV**:

1. Fill in "WebDAV URL" (such as `https://dav.example.com/dav`), "User" and "Password". Some services want an app password. An empty "Remote folder" is the server's root.
2. "Back up to WebDAV" uploads `latest.bowel` and a timestamped copy, keeping at most 20 timestamped copies. Nothing is uploaded when the server already holds the same configuration.
3. "Auto-backup interval" is in hours (0–720); 0 means only when you click.
4. On a new phone, fill in the same server and use "Restore (merge)" or "Restore (overwrite)". Merge adds only the Providers the device lacks; overwrite replaces its Providers, rule sets and settings with the backup.

"Backup file password" is optional; with one, the uploaded backup is encrypted. The saved WebDAV password is used only with the URL and user it was entered for: change either without entering the password again, and the saved one is cleared.

## Tailscale

Android allows one VPN at a time, so Bowel carries a Tailscale node of its own and reaches a tailnet without the Tailscale app, a self-hosted Headscale included. Set it up under Settings › Connection › Tailscale; the steps are in [Tailscale and Headscale](headscale.md#on-android).

## Where things are

The desktop window has four tabs at the top, "Proxy", "Log", "Provider" and "Routes", with settings in a window of their own. Android has four tabs at the bottom:

| Tab | What it holds |
| --- | --- |
| Proxy | The home page: the connection's state, each route's exit, the speed now |
| Activity | "Connections" and "Logs", to filter, search, disconnect connections and copy the logs |
| Provider | Adding and managing Providers |
| Settings | Connection, Appearance, Routes and rules, Backup and restore, General |

- Route groups and "My rules" are under Settings › Routes and rules.
- The core options (DNS, domain sniffing, Geo data and so on) are under Settings › General › "Core options".
- What is used less is under "More": a Provider row's "More" has Rename, Reorder, Share, Auto update, Disable and Delete; route groups have a "More" too. The other ways to add a Provider (send a link from a phone, choose a YAML file, read a QR code from Photos, paste a link from the clipboard, a composite node, update all subscriptions) are under "More ways to add" beside the search field, with "Scan QR code" as the button next to it.
- Where the desktop reorders by dragging, Android has move-up and move-down arrows.
