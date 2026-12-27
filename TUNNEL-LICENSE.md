# The iOS VPN tunnel's license

What follows says iOS for the Apple TV app too: its tunnel is built from the same code.

Bowel is licensed under the [PolyForm Noncommercial License 1.0.0](LICENSE). The VPN tunnel of the iOS app is not: Willingforce LLC (the licensor) licenses it under the **GNU General Public License, version 3 only** (`GPL-3.0-only`).

## What is under the GPL

- `mobile/bridge/`: the Go package that runs the mihomo core.
- `mobile/ios/PacketTunnel/`: the Network Extension that iOS starts, and its entitlements.
- `mobile/ios/build-tunnel.sh`: the script that builds the two into `PacketTunnel.appex`.

`process/`, the Go module that reads and rewrites the requests of chosen sites, is used by the tunnel and by the app. It is offered under either license, at your choice: the GPL, version 3 only, or the PolyForm Noncommercial License 1.0.0 (`GPL-3.0-only OR PolyForm-Noncommercial-1.0.0`). The tunnel uses it under the GPL, the app under the other.

The full text of the license is in [mobile/bridge/LICENSE](mobile/bridge/LICENSE) and, the same, in [mobile/ios/PacketTunnel/LICENSE](mobile/ios/PacketTunnel/LICENSE).

Everything else stays under the PolyForm Noncommercial License 1.0.0, unless it says otherwise. That includes the iOS app itself and `internal/iosvpn`, the app's side of the VPN.

## Why

On the other platforms Bowel runs mihomo, which is under GPL-3.0, as a separate program and does not link it. An iOS app may start no program of its own, so there the core runs as a library inside a Network Extension. That extension links mihomo, so it is under the GPL as a whole.

## How the tunnel and the app are separate

- The tunnel is an executable of its own, `PlugIns/PacketTunnel.appex`, which iOS runs in a process of its own. The app links neither the tunnel nor mihomo.
- The app starts and stops the tunnel through iOS's own VPN interface (`NETunnelProviderManager`). So do its widgets and its Control Center switch, `PlugIns/BowelWidget.appex`, which are the app's. In a folder the two share, the app leaves the core's `config.yaml`, and `config.on.yaml` for a start from outside the app; the tunnel leaves a file named `stopped` when the user turned the VPN off, and one named `failed` when it did not start; and the core's controller listens on a unix socket, or, on an Apple TV, whose path to that folder is too long for one, on a loopback port with a secret.
- When requests are processed, the app also leaves `process.json` in that folder and asks for what was recorded over a second unix socket.
- Neither uses the other's code. `process/`, offered under both licenses, is the one module both build from, each on its own. A test, `internal/iosvpn/license_test.go`, keeps it that way.

## What this allows

- **The tunnel.** Anyone may use, change, share and sell it, for commercial purposes too, on the terms of the GPL.
- **The rest of Bowel.** The tunnel's license gives no right to it. Commercial use needs a commercial license, as before.
- **Building the tunnel.** `build-tunnel.sh` reads three files that are not under the GPL: `mygo.json`, `mobile/ios/Bowel.entitlements` and `internal/iosvpn/swift/Sources/Iosvpn/TunnelSwitch.swift`. Anyone may also copy, change and share those three in order to build the tunnel or a changed version of it, for any purpose.

## Source code

The source of the tunnel in a version of the iOS app is in this repository, under that version's tag. mihomo's is at [MetaCubeX/mihomo](https://github.com/MetaCubeX/mihomo), under the version that `mobile/bridge/go.mod` names.
