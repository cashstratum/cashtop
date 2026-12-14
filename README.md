<div align="center">

# cashtop

**A terminal dashboard for CashStratum and CKPool mining pools.**<br>
Opens instantly. Reads only your pool's files and a read-only node RPC. Never touches your pool.

[![License: GPL v3](https://img.shields.io/badge/license-GPLv3-blue.svg)](LICENSE)
[![Go version](https://img.shields.io/github/go-mod/go-version/cashstratum/cashtop)](go.mod)
[![Latest release](https://img.shields.io/github/v/release/cashstratum/cashtop)](https://github.com/cashstratum/cashtop/releases/latest)
[![CI](https://github.com/cashstratum/cashtop/actions/workflows/ci.yml/badge.svg)](https://github.com/cashstratum/cashtop/actions/workflows/ci.yml)

<img alt="cashtop dashboard: pool hashrate, round effort and odds, the Block Meter, best shares since the last block and recent blocks." src="assets/dashboard.webp" width="100%">

</div>

## Why cashtop

- **Instant open.** An optional background indexer keeps a cache warm, so the dashboard opens as a
  reader in well under a second, even on years of logs. Without it, the screen still draws
  immediately and catches up in the background.
- **CashStratum and CKPool.** The pool software is detected automatically. Panels that need
  CashStratum-only data are hidden on CKPool.
- **Zero setup.** Run `cashtop`. It finds `~/cashstratum` or `~/ckpool`, or asks once for your logs
  folder.
- **Safe on a production host.** cashtop reads log files and calls a read-only allowlist of node RPC
  methods. It never writes inside your pool install and never calls a mutating RPC method.
- **History survives rotation.** Rotated logs, including `.gz`, are read like any other log.

## Quick start

```sh
curl -fsSL https://raw.githubusercontent.com/cashstratum/cashtop/main/install.sh | sh
cashtop
```

Other ways to install:

<details>
<summary><strong>Go toolchain</strong></summary>

```sh
go install github.com/cashstratum/cashtop/cmd/cashtop@latest
```

</details>

<details>
<summary><strong>Prebuilt binaries</strong></summary>

Download `cashtop_<version>_<os>_<arch>.tar.gz` for Linux or macOS (amd64 or arm64) from the
[releases page](https://github.com/cashstratum/cashtop/releases/latest), check it against
`checksums.txt`, and put the `cashtop` binary on your `PATH`.

</details>

<details>
<summary><strong>Pin a version with the install script</strong></summary>

```sh
curl -fsSL https://raw.githubusercontent.com/cashstratum/cashtop/main/install.sh | CASHTOP_VERSION=v2.0.0 sh
```

</details>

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

## A tour

The five tabs are **Dashboard**, **Workers**, **Blocks**, **Feed** and **Network**. Press `1` to `5`
to jump to one, `?` for help.

| | |
|---|---|
| **Dashboard.** Pool hashrate, round effort and odds, time since the last network block, the difficulty change, the Block Meter (best share against network difficulty) and the best shares since the last block. | **Workers.** Rig types, live, stale and idle state, and per-address round work. |
| <img alt="Workers tab with rig types and live or stale state" src="assets/workers.webp" width="100%"> | <img alt="Address view with per-address round work and shares" src="assets/address.webp" width="100%"> |
| **Blocks.** Block history with effort, confirmations and reward. | **Sharelog drill-down.** Enter on a block opens the shares for that height, with the winning share highlighted. |
| <img alt="Blocks tab with effort, confirmations and rewards" src="assets/blocks.webp" width="100%"> | <img alt="Sharelog drill-down for a solved height with the winning share" src="assets/drilldown.webp" width="100%"> |
| **Network.** Node and chain state from the node's read-only RPC. | **Feed.** The pool's event stream in a scrollable, filtered pane. |
| <img alt="Network tab" src="assets/network.webp" width="100%"> | <img alt="Feed tab with the filtered pool event stream" src="assets/feed.webp" width="100%"> |

**Block found.** A full-screen celebration, the terminal bell and desktop notifications where your
terminal supports them. `--quiet` turns it off.

<img alt="Block-found celebration" src="assets/celebration.webp" width="100%">

## Usage

| Command | What it does |
|---|---|
| `cashtop` | Opens the default pool from `cashtop.conf`. With no config it auto-detects a pool. |
| `cashtop <pool>` | Opens a named pool from the config. |
| `cashtop init` | Runs the setup again: adds or updates a pool. |
| `cashtop index` | Headless indexer for every pool in the config. Keeps the cache warm and rotates logs for pools with `rotate = daily`. |
| `cashtop index --once` | Syncs once and exits. |
| `cashtop version`, `--version` | Prints the version. |

Flags: `--root DIR` (pool root), `--conf FILE` (pool configuration), `--log FILE` (pool log),
`--demo[=showcase]`, `--notify auto|bell|osc9|osc777|off`, `--quiet`, `--reduce-motion`, `--ascii`,
`--no-color`, `--theme cashgreen|mono`.

Environment: `CASHTOP_CONFIG` (config path), `XDG_CONFIG_HOME`, `XDG_CACHE_HOME`.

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
to the logs folder, and write access only if rotation is on.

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
More in [docs/indexer.md](docs/indexer.md).

## Log rotation

Set `rotate = daily` on a pool and the indexer rotates its log once a day:

- renames `<name>.log` to `<name>.log.YYYYMMDD` (a collision gets `.N`);
- gzips the old file after more than 65 seconds, once the pool has reopened its log (CKPool and
  CashStratum reopen every 60 seconds);
- never uses copytruncate, and refuses to act if `logrotate` already manages the file;
- keeps rotated logs in the same folder, and cashtop reads them all, `.gz` included.

`keep_days = 0` means cashtop never deletes anything. Details in [docs/rotation.md](docs/rotation.md).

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

Upstream CKPool keeps only the last share per sharelog file, so share history needs CashStratum.
Sharelogs on CKPool require starting `ckpool` with `-L`. BTC and BCH addresses are shown as the
pool logs them. See [docs/ckpool.md](docs/ckpool.md).

## Key bindings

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

## FAQ

<details>
<summary><strong>Why is the first open slow without the indexer?</strong></summary>

cashtop has to read your logs once to build its cache. The screen draws immediately and fills in as
it catches up. With `cashtop index` running, that work is already done and the dashboard opens as a
reader in well under a second.

</details>

<details>
<summary><strong>Where is the cache?</strong></summary>

In `~/.cache/cashtop` (or under `$XDG_CACHE_HOME`), mode `0700`. It is derived data: delete it and
cashtop rebuilds it from the logs.

</details>

<details>
<summary><strong>Is it safe on a production pool?</strong></summary>

cashtop reads your log files and talks to the node only through a read-only RPC allowlist. It writes
nothing inside the pool install. The one optional exception is log rotation, which you enable per
pool with `rotate = daily` and which renames and compresses log files in the logs folder.

</details>

<details>
<summary><strong>What permissions does it need?</strong></summary>

Read access to the logs folder (and to the pool conf if you use `conf =`). Write access to the logs
folder only if rotation is on. Run the indexer as the same user as the dashboard.

</details>

<details>
<summary><strong>Why are some panels missing on my pool?</strong></summary>

You are probably running CKPool, which does not log the data those panels need. See the
[feature matrix](#cashstratum-and-ckpool).

</details>

## Build from source

```sh
git clone https://github.com/cashstratum/cashtop
cd cashtop
go build -ldflags="-s -w" -o cashtop ./cmd/cashtop
go test ./...
```

Needs the Go version in [`go.mod`](go.mod).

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
