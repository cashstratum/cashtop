<div align="center">

<img alt="cashtop" src="assets/banner.webp" width="100%">

<p>
<b>The terminal dashboard for CashStratum and CKPool mining pools.</b><br>
Hashrate, round odds, workers, blocks and the live event feed, one keypress apart.<br>
Opens in a blink. Reads your pool's logs and a read-only node RPC.
</p>

<p>
<a href="https://github.com/cashstratum/cashtop/releases/latest"><img alt="Latest release" src="https://img.shields.io/github/v/release/cashstratum/cashtop?sort=semver&display_name=tag&color=0AC18E&style=flat-square"></a>
<a href="https://github.com/cashstratum/cashtop/actions/workflows/ci.yml?query=branch%3Amain"><img alt="CI status" src="https://img.shields.io/github/actions/workflow/status/cashstratum/cashtop/ci.yml?branch=main&label=CI&style=flat-square"></a>
<a href="go.mod"><img alt="Go version" src="https://img.shields.io/github/go-mod/go-version/cashstratum/cashtop?color=00ADD8&style=flat-square"></a>
<a href="https://pkg.go.dev/github.com/cashstratum/cashtop/v2"><img alt="Go Reference" src="https://img.shields.io/badge/go.dev-reference-007D9C?logo=go&logoColor=white&style=flat-square"></a>
<a href="#install"><img alt="Platforms: Linux and macOS" src="https://img.shields.io/badge/platforms-linux%20%7C%20macOS-555?style=flat-square"></a>
<a href="https://github.com/cashstratum/cashtop/releases"><img alt="Downloads" src="https://img.shields.io/github/downloads/cashstratum/cashtop/total?color=0AC18E&style=flat-square"></a>
<a href="LICENSE"><img alt="License: GPLv3" src="https://img.shields.io/badge/license-GPLv3-0AC18E?style=flat-square"></a>
</p>

<p>
<a href="#install">Install</a> ·
<a href="#quick-start">Quick start</a> ·
<a href="#features">Features</a> ·
<a href="#configuration">Configuration</a> ·
<a href="#log-rotation">Rotation</a> ·
<a href="#cashstratum-and-ckpool">CKPool</a> ·
<a href="#faq">FAQ</a> ·
<a href="#support-the-project">Donate</a>
</p>

<img alt="cashtop dashboard: pool hashrate, round effort and odds, the Block Meter, best shares since the last block and recent blocks." src="assets/dashboard.webp" width="100%">

</div>

## Why cashtop

- **Instant open.** An optional background indexer keeps a cache warm, so the dashboard opens as a
  reader in a fraction of a second, even on years of logs. Without it, the screen still draws
  immediately and catches up in the background (the footer reads `catching up · N MB behind`).
- **CashStratum and CKPool.** The pool software is detected automatically. Panels that need
  CashStratum-only data are hidden on CKPool.
- **Zero setup.** Run `cashtop`. It finds `~/cashstratum` or `~/ckpool`, or asks once for your logs
  folder.
- **Safe on a production host.** By default cashtop only reads: your log files, plus a read-only
  allowlist of node RPC methods. It never calls a mutating RPC method. The one opt-in exception is
  `rotate = daily`: then the indexer renames and gzips rotated copies of the pool log in the logs
  folder (and, if you set `keep_days` above 0, deletes rotated logs older than that). Nothing else in
  your pool install is ever written.
- **History survives rotation.** Rotated logs, including `.gz`, are read like any other log.

## Install

The install script fetches the latest release for your platform:

```sh
curl -fsSL https://raw.githubusercontent.com/cashstratum/cashtop/main/install.sh | sh
```

Pin a version with `CASHTOP_VERSION`:

```sh
curl -fsSL https://raw.githubusercontent.com/cashstratum/cashtop/main/install.sh | CASHTOP_VERSION=v2.0.0 sh
```

Prefer another route? Pick one:

<details>
<summary><b>Prebuilt binary</b></summary>

Download `cashtop_<version>_<os>_<arch>.tar.gz` for Linux or macOS (amd64 or arm64) from the
[releases page](https://github.com/cashstratum/cashtop/releases/latest), check it against
`checksums.txt`, and put the `cashtop` binary on your `PATH`.

</details>

<details>
<summary><b>go install</b></summary>

```sh
go install github.com/cashstratum/cashtop/v2/cmd/cashtop@latest
```

Needs the Go version in [`go.mod`](go.mod).

</details>

<details>
<summary><b>From source</b></summary>

```sh
git clone https://github.com/cashstratum/cashtop
cd cashtop
go build -ldflags="-s -w" -o cashtop ./cmd/cashtop
go test ./...
```

Needs the Go version in [`go.mod`](go.mod).

</details>

<details>
<summary><b>systemd indexer</b></summary>

Run `cashtop index` as a service so every open is instant. As a system service:

```sh
sudo cp packaging/systemd/cashtop-index.service /etc/systemd/system/
sudo editor /etc/systemd/system/cashtop-index.service   # set User=
sudo systemctl daemon-reload
sudo systemctl enable --now cashtop-index
```

Or as a user service, no root needed:

```sh
mkdir -p ~/.config/systemd/user
cp packaging/systemd/cashtop-index.user.service ~/.config/systemd/user/cashtop-index.service
systemctl --user daemon-reload
systemctl --user enable --now cashtop-index
```

The unit files ship in every release archive and under [`packaging/systemd`](packaging/systemd).
See [The indexer](#the-indexer) for what it needs and how it logs.

</details>

## Quick start

```sh
cashtop
```

### Try it without a pool

```sh
cashtop --demo=showcase
```

Demo mode generates synthetic data for a busy sample pool. `--demo` alone gives a smaller one.

### First run

With no `cashtop.conf`, cashtop looks for a pool in `~/cashstratum` and `~/ckpool` (and honours
`--root`, `--conf` and `--log`). If it finds nothing and a terminal is attached, a one-time setup
asks for your logs folder and writes `~/.config/cashtop/cashtop.conf`. Run `cashtop init` later to
add or update a pool.

> [!TIP]
> Run `cashtop index` as a service (see [The indexer](#the-indexer)) and every open is instant.

## Features

The five tabs are **Dashboard**, **Workers**, **Blocks**, **Feed** and **Network**. Press `1` to `5`
to jump to one, `?` for help.

**Dashboard** (shown above). Pool hashrate, round effort and odds, time since the last network
block, the difficulty change, the Block Meter (best share against network difficulty) and the best
shares since the last block.

<table>
  <tr>
    <td width="50%" valign="top">
      <b>Workers.</b> Rig types, and live, stale and idle state.<br><br>
      <img alt="Workers tab with rig types and live or stale state" src="assets/workers.webp" width="100%">
    </td>
    <td width="50%" valign="top">
      <b>Address view.</b> <kbd>enter</kbd> on a worker shows per-address round work.<br><br>
      <img alt="Address view with per-address round work and shares" src="assets/address.webp" width="100%">
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <b>Blocks.</b> Block history with effort, confirmations and reward.<br><br>
      <img alt="Blocks tab with effort, confirmations and rewards" src="assets/blocks.webp" width="100%">
    </td>
    <td width="50%" valign="top">
      <b>Sharelog drill-down.</b> <kbd>enter</kbd> on a block opens the shares for that height, with the winning share highlighted.<br><br>
      <img alt="Sharelog drill-down for a solved height with the winning share" src="assets/drilldown.webp" width="100%">
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <b>Feed.</b> The pool's event stream in a scrollable, filtered pane.<br><br>
      <img alt="Feed tab with the filtered pool event stream" src="assets/feed.webp" width="100%">
    </td>
    <td width="50%" valign="top">
      <b>Network.</b> Node and chain state from the node's read-only RPC.<br><br>
      <img alt="Network tab" src="assets/network.webp" width="100%">
    </td>
  </tr>
</table>

**Block found.** A full-screen celebration, the terminal bell and desktop notifications where your
terminal supports them. `--quiet` turns it off.

<img alt="Block-found celebration" src="assets/celebration.webp" width="100%">

## How it works

```mermaid
flowchart LR
    pool["CashStratum / CKPool"] -->|writes| logs[("logs folder<br>.log, .log.YYYYMMDD, .gz")]
    logs -->|reads| idx["cashtop index<br>(optional service)"]
    idx -->|keeps warm| cache[("cache<br>~/.cache/cashtop")]
    cache -->|reader| tui["cashtop<br>(TUI)"]
    node["node RPC<br>(read-only)"] --> tui
```

The pool writes its logs as it always has. `cashtop index` reads them incrementally into a cache,
and the dashboard opens that cache as a reader. If no indexer is running, the dashboard builds and
refreshes the cache itself in the background. The cache is derived data and safe to delete.

### Measured

| Scenario | Time |
|---|---|
| Warm open, 200 MB fixture pool | about 0.01 s |
| Open as a reader while the indexer runs, same pool | about 0.02 s |
| Cold index of 560,000 log lines | about 4.4 s |

For scale: on a production pool with 1.3 GB written over three idle days, the previous version
(the cashtop bundled with CashStratum, which had no indexer) took 34 s to open and 0.27 s once
warm. The numbers above are from one fixture and one machine; yours will differ.

## Usage

| Command | What it does |
|---|---|
| `cashtop` | Opens the default pool from `cashtop.conf`. With no config it auto-detects a pool. |
| `cashtop <pool>` | Opens a named pool from the config. |
| `cashtop init` | Runs the setup again: adds or updates a pool. |
| `cashtop index` | Headless indexer for every pool in the config. Keeps the cache warm and rotates logs for pools with `rotate = daily`. |
| `cashtop index --once` | Syncs once and exits. |
| `cashtop version`, `--version` | Prints the version. |

`init`, `index`, `version` and `help` are reserved words, so a pool cannot have one of those names.
`cashtop help` (or `--help`) prints the full usage.

Flags: `--root DIR` (pool root), `--conf FILE` (pool configuration), `--log FILE` (pool log),
`--demo[=showcase]`, `--notify auto|bell|osc9|osc777|off`, `--quiet`, `--reduce-motion`,
`--replay-last-block`, `--ascii`, `--no-color`, `--theme cashgreen|mono`, `--once` (with `index`).
Given without a pool name, `--root`, `--conf` and `--log` bypass `cashtop.conf`: the pool is
opened (or indexed) exactly as those flags say, and no rotation settings apply.

Exit codes: `cashtop` 0 on a clean quit, 2 if it cannot start (bad flag, no pool found, unreadable
config); `cashtop init` 0, 1 if the setup fails, 2 if the config cannot be read; `cashtop index`
0 on a clean stop or finished `--once`, 1 if every pool failed, 2 if there is nothing to index.

Environment: `CASHTOP_CONFIG` (config path), `XDG_CONFIG_HOME`, `XDG_CACHE_HOME`.

### Key bindings

| Key | Action |
|---|---|
| `1` `2` `3` `4` `5` | Dashboard, Workers, Blocks, Feed, Network |
| `tab`, `l`, `→` / `shift+tab`, `h`, `←` | Next / previous tab |
| `j` `k`, `↓` `↑` | Move selection or scroll |
| `pgdn` `pgup` | Move by ten |
| `g` `G`, `home` `end` | First / last (Feed: `G` follows new events) |
| `enter` | Dashboard: miner view of the picked row. Workers: address view. Blocks: sharelog for the height |
| `o` | Workers: show or hide workers that are off |
| `r` | Feed: toggle share rain |
| `/` | Search a height, an address or a worker name |
| `:` | Command: `test-celebrate` replays the newest block, `q` quits |
| `esc`, `backspace` | Close search, help or a detail view |
| `ctrl+l` | Redraw the screen |
| `?` | Help |
| `q`, `ctrl+c` | Quit |

## Configuration

`cashtop.conf` lives at `~/.config/cashtop/cashtop.conf` (or `$XDG_CONFIG_HOME/cashtop/`, or the
path in `CASHTOP_CONFIG`).

```ini
# cashtop.conf
default = main

[pool main]
logs      = /home/alice/cashstratum/logs
conf      = /home/alice/cashstratum/cashstratum.conf   # optional: node RPC + ZMQ come from here
rotate    = off        # off | daily
compress  = gzip       # gzip | none
keep_days = 0          # 0 = never delete rotated logs

[pool prop]
logs = /home/alice/cashstratum-prop/logs
```

Full reference: [docs/configuration.md](docs/configuration.md).

## The indexer

`cashtop index` runs in the background, indexes every pool in the config and keeps the cache in
`~/.cache/cashtop` warm. Run it as **the same user** who runs the dashboard. It needs read access
to the logs folder, and write access only if rotation is on or `keep_days` is above 0.

Install it as a system or user service with the units in [`packaging/systemd`](packaging/systemd)
(they also ship in every release archive); the commands are under
[Install › systemd indexer](#install).

The indexer writes one line per event to stderr, prefixed `cashtop index: pool=<name>`, so
`journalctl -u cashtop-index` reads well. On SIGINT or SIGTERM it flushes its caches before it
exits. More in [docs/indexer.md](docs/indexer.md).

## Log rotation

Set `rotate = daily` on a pool and the indexer rotates its log once a day:

- renames `<name>.log` to `<name>.log.YYYYMMDD` (a collision gets `.N`, and `.gz` is added when
  compressed);
- gzips the old file after more than 65 seconds, once the pool has reopened its log (CKPool and
  CashStratum reopen every 60 seconds); compression only happens with `rotate = daily`;
- never uses copytruncate, and refuses to act if `logrotate` already manages the file (it scans
  `/etc/logrotate.conf` and `/etc/logrotate.d`);
- keeps rotated logs in the same folder, and cashtop reads them all, `.gz` included.

`keep_days = 0` means cashtop never deletes anything. With `keep_days` above 0 the indexer deletes
rotated logs older than that many days (the live log is never touched). Details in
[docs/rotation.md](docs/rotation.md).

## CashStratum and CKPool

| Feature | CashStratum | CKPool |
|---|:---:|:---:|
| Dashboard, workers, blocks, feed, network | ✓ | ✓ |
| Rotated and gzipped log history | ✓ | ✓ |
| Block-found celebration and notifications | ✓ | ✓ |
| Reject analytics | ✓ | — |
| Rental and pinned difficulty events | ✓ | — |
| Luck and round fields | ✓ | — |
| Worker disconnect history | ✓ | — |
| Solve index and finder effort | ✓ | — |
| Sharelog history | ✓ | — |

On CKPool the status bar reads `CKPool mode`, the finder column and the dashboard's round table
are left out, and the panels above are hidden. Upstream CKPool keeps only the last share per
sharelog file, so share history needs CashStratum. Sharelogs on CKPool require starting `ckpool`
with `-L`. BTC and BCH addresses are shown as the pool logs them. See [docs/ckpool.md](docs/ckpool.md).

## FAQ

<details>
<summary><b>Why is the first open slow without the indexer?</b></summary>

cashtop has to read your logs once to build its cache. The screen draws immediately and fills in as
it catches up. With `cashtop index` running, that work is already done and the dashboard opens as a
reader. A dashboard opened as a reader stays a reader.

</details>

<details>
<summary><b>Where is the cache?</b></summary>

In `~/.cache/cashtop/<hash>` (or under `$XDG_CACHE_HOME`), one folder per pool root, mode `0700`.
Diagnostics go to `cashtop.log` in that folder, never to your terminal. The cache is derived data:
delete it and cashtop rebuilds it from the logs.

</details>

<details>
<summary><b>Is it safe on a production pool?</b></summary>

By default cashtop only reads your log files and talks to the node through a read-only RPC
allowlist. The one optional exception is log rotation, enabled per pool with `rotate = daily`: it
renames and compresses rotated copies of the pool log in the logs folder and, if `keep_days` is
above 0, deletes rotated logs older than that. It writes nothing else in the pool install.

</details>

<details>
<summary><b>What permissions does it need?</b></summary>

Read access to the logs folder (and to the pool conf if you use `conf =`). Write access to the logs
folder only if rotation is on or `keep_days` is above 0. Run the indexer as the same user as the dashboard.

</details>

<details>
<summary><b>Why are some panels missing on my pool?</b></summary>

You are probably running CKPool, which does not log the data those panels need. See the
[feature matrix](#cashstratum-and-ckpool).

</details>

## Contributing

Bug reports, ideas and pull requests are welcome. See [CONTRIBUTING.md](CONTRIBUTING.md). Report
security issues privately, as described in [SECURITY.md](SECURITY.md).

## Credits

Built by Shirleyson Kaisser. cashtop works with pool software from
[CKPool](https://bitbucket.org/ckolivas/ckpool) by Con Kolivas and with
[CashStratum](https://cashstratum.com).

## Support the project

cashtop is free and always will be. If it helps you run your pool, a donation keeps it going.
Send any token listed for a network to that network's address. More options and QR codes at
[cashstratum.com/donate](https://cashstratum.com/donate).

| Network | Address | Accepts |
|---|---|---|
| Bitcoin | `bc1quwu57zv9f8zv3xqa6smf0gl2mnq06jxtuk9ulv` | BTC |
| Bitcoin Cash | `bitcoincash:qpwf98m6k3ddn4yvkpgtuns6nsscaadvwc3l3y5se0` | BCH |
| Ethereum (ERC-20) | `0x8222262a6B633c7974c5d7868CFFadA690a657F3` | ETH, USDC, USDT, EURC |
| Solana (SPL) | `9MjHQMdD4KHJGvn5DWqcZdzt3fFPQsuZ59aFjgvXWyBW` | SOL, USDC, USDT, EURC |
| BNB Smart Chain (BEP-20) | `0x8222262a6B633c7974c5d7868CFFadA690a657F3` | BNB, USDC, USDT |

> [!WARNING]
> Send tokens only on the network named in the table. Funds sent on the wrong network can be lost.

## License

Copyright 2026 Shirleyson Kaisser. cashtop is free software, released under the
[GNU General Public License, version 3](LICENSE) or (at your option) any later version.
