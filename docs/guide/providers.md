# Providers

A provider is where nodes come from: a service's subscription link, node links you paste, or a Clash / mihomo config file. The nodes of all providers together are what the route groups pick from (see [Route groups and nodes](routes.md)).

On a computer it is the window's Provider page. On Android it is the Provider tab: at the bottom on a phone held upright; on a tablet or a phone on its side, in the rail at the left, where the page is the computer's one, as below.

<img src="../../site/shots/providers-en.webp" width="880" alt="Providers">

## Adding one

### On a computer

The add bar at the top of the page takes whatever you paste. Press Enter or click Add:

- **A subscription link**: an `https://` subscription address. Bowel downloads its nodes, then updates them on schedule.
- **Node links**: links such as `vless://`, `hy2://` or `trojan://`, one per line; several lines can be pasted at once.
- **A Clash config**: the YAML itself can be pasted too.

Under the bar, "Will add as" says what it becomes, such as "Subscription · Downloads the nodes from sub.example.com, then updates them on schedule", or why it can't be read. With the focus outside a text field, ⌘V (Ctrl+V on Windows and Linux) pastes into the add bar too.

Other ways:

- **Choose file…**: pick a local Clash / mihomo config file.
- **Drop a file on the window**: a `.yaml`, `.yml`, `.txt` or `.conf` file is added as a provider named after the file, as Choose file… does. A `.bowel` backup dropped there asks for its password and imports the backup instead.
- **Scan QR**:
  - Scan with the camera: hold up a code on a phone or paper; once read, it goes into the add bar. Only macOS has this for now.
  - Scan the screen: reads codes in view on every display, and frames the one it read.
  - From a picture…: choose an image.
  - From a picture on the clipboard: a screenshot or a copied code. With a picture on the clipboard, ⌘V does the same.

  What is read goes into the add bar first; check it, then click Add.
- **A composite node**: in by one node and out by another, see [Proxy chains](chain.md).

### On Android

On a phone held upright, paste a subscription or node link into the field at the bottom of the page and tap Add. Beside it:

- Scan QR (while the field is empty): scan with the camera, read a picture, or read a picture on the clipboard.
- ＋, More ways to add: Paste from the clipboard, Send a link from a phone (scan a code on another phone and paste the link there instead of typing it here), the same three ways to read a QR code, Choose file… and Create composite node….

Update all, at the top right of the tab, updates every subscription.

## What a row shows

On a computer, each provider is a row:

- **Its name**, under it the kind and source (a subscription shows only its scheme and host, never its token), how many nodes and when it was updated; a disabled one says "disabled" and the row is faded.
- **Usage and expiry**: the data left first, then the days, as "69.0 GB · 48 days". A subscription whose server sends no usage says "Usage unknown"; one that sends it with neither a total nor an expiry says "Unlimited · never expires". Node links and local files have no usage and say nothing about it.
- **Node health**: one bar per node, fastest first, taller is faster, over "N/M up". Before a test it says "Not tested".
- **Auto-update**: subscriptions only.
- **Test, Update or Reload**, and the chevron.

Click a row to open its nodes: node, exit location, protocol, "Used by routes" (the route groups using that node now), ping and delay. At the bottom of the open row are the source and the buttons Copy link, QR code, Rename, Disable and Delete. Escape closes it.

On a phone, tap a provider to open its page: its data left and days, when it was updated, Update (Reload for a file), Test, the copy icon (Copy link), More and the Enabled switch, then its nodes, with a keyword filter, status, region, grouping and sort.

## Managing them

| Action | On a computer | On a phone (the provider's page) |
| --- | --- | --- |
| Rename | Rename in the open row; Enter saves, Escape cancels | More › Rename |
| Change a subscription's link | More › Change link…: its name, hidden nodes, auto-update and the route groups using it stay. The new link is downloaded and checked first; if it won't do, the old one stays in use | More › Change link…, the same |
| Disable / enable | Disable in the open row; a disabled row has Enable on it | The Enabled switch |
| Reorder | Drag the row (with two providers or more) | More › Move up, Move down |
| Auto-update interval | Auto-update on the row: off, every 6, 12 or 24 h | Auto-update on a subscription's page, with the same choices |
| Update | Update on a subscription's row; Update all in the page head updates every enabled subscription | Update; Update all at the top of the Provider tab |
| Reload | Reload on a local file's row | Reload |
| Test | Test on the row: the ping and delay of every node of this source | Test |
| Share | Copy link (Copy links for node links) next to Test, or the source line under More; More › Share for the QR code | The copy icon next to Test; More › Share: the QR code and copy button |
| Delete | Delete in the open row, then Confirm delete | More › Delete, confirmed |

The menu of the menu bar icon (right-click it on macOS and Windows; on Linux, the tray icon's menu) has a Provider submenu, one item per provider: untick one to disable it, tick it to enable it again.

Some notes:

- **Disable**: its nodes leave every route group, while the provider stays in the list with all its settings; enabling it brings them back. Disabling the provider whose config's routing is in use goes back to Bowel's routing, which returns when you enable it again.
- **Order**: the providers' order is the order of the nodes everywhere, the route groups' node lists too.
- **Share**: what is shared is the subscription link or the node links themselves; Bowel, Clash Meta, Shadowrocket and others can add them from the code. A subscription link works like the account for that subscription, so only send it to people you trust. The QR code window can also Save image…. Local files and composite nodes can't be shared.
- **Delete**: it can't be undone, and its nodes go with it.

## Removing a single node

For a node you don't want, click × at the end of its row in the open provider (Remove this node) on a computer, or, on a phone, untick the box at the start of the node's row (tick it again to bring it back). It doesn't ask first:

- It stays removed when the subscription updates.
- Route groups that picked it by hand are named in the message, and need another node.
- Removed nodes are listed under Removed nodes, each with Restore to bring it back.

## Usage, expiry and renewal reminders

When a subscription sends its usage and expiry, Bowel shows them and warns:

- Over 90% of the data used: "almost out of data".
- Ending within 7 days: "expires in N days" or "expires today".
- Ended or out of data: "has expired", "is out of data". Its nodes no longer connect then; renew, then update the subscription.

The reminder shows in the window's title bar after the tabs and at the top of the menu bar panel, for enabled providers only. When Bowel knows the provider's website (one the subscription names, an entry like "官网：example.com" among the nodes, or the subscription's own host), its button is Renew; otherwise View, which opens the Provider page. Renew while the nodes still work: once a plan lapses, its site may not open.

## A complete config: its routing, or only its nodes

When a subscription or file is a complete config with route groups and rules of its own, Bowel can route by them, or take only its nodes and keep using its own route groups.

- Just after adding it, the open row asks once: "This config has N route groups and M rules of its own. Route by them, or only use its nodes?" Click Route by this config or Nodes only. Left unanswered, nothing changes and only its nodes are used.
- After that the row keeps saying "This config has N route groups and M rules" with Use them. When you have rules or rule sets of your own, the button becomes "Confirm (pauses N rules and M rule sets)" and takes a second click.
- While it is in use, the row says "Using its N route groups", with Back to Bowel's routing. The Routes page shows this config's groups instead, in the config's order; new route groups, rule changes and testing an address aren't available, and your rules and rule sets are paused until you go back. DNS, TUN and local ports keep following Bowel's own settings; the config's DNS can be copied into Settings › DNS once, with Copy its DNS into settings… on the Routes page.
- Updates of the subscription keep its routing in use. Deleting the provider goes back to Bowel's routing.
- When a config has route groups that can't be used, the row says why; if what it lacks is a local file it refers to, Choose file… there adds it.

On a phone, a provider with routing of its own has Use its nodes only and Use its config under More, the one in use ticked; when you have rules or rule sets of your own, Bowel asks first.

From the command line, `bowel routing <provider>` uses a config's routing and `bowel routing bowel` goes back; see [the command line page](../cli.md#route-groups).
