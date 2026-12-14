# Configuration

cashtop reads `cashtop.conf`, an INI-style file with one `[pool NAME]` section per pool.

## Location

In order of precedence:

1. the path in `CASHTOP_CONFIG`;
2. `$XDG_CONFIG_HOME/cashtop/cashtop.conf`;
3. `~/.config/cashtop/cashtop.conf`.

The cache lives in `$XDG_CACHE_HOME/cashtop` or `~/.cache/cashtop` (mode `0700`), one `<hash>`
folder per pool root. Diagnostics go to `cashtop.log` in that folder.

## Example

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

## Keys

| Key | Where | Meaning |
|---|---|---|
| `default` | top level | Pool opened by plain `cashtop`. |
| `logs` | pool | Folder holding the pool's logs (any name). Required. |
| `conf` | pool | Pool configuration file. Optional. The node RPC and ZMQ settings are read from it. |
| `rotate` | pool | `off` (default) or `daily`. See [rotation](rotation.md). |
| `compress` | pool | `gzip` or `none`. How rotated logs are stored. |
| `keep_days` | pool | Delete rotated logs older than this many days. `0` never deletes. |

## Opening pools

`init`, `index`, `version` and `help` are reserved and cannot be pool names.

- `cashtop` opens the `default` pool.
- `cashtop <pool>` opens the named pool, for example `cashtop prop`.
- `cashtop init` runs the setup again to add or update a pool.

## Bypassing the config

`--root`, `--conf` and `--log` given without a pool name bypass `cashtop.conf`: the pool is used
exactly as the flags say, with no rotation settings (so `cashtop index --root X` never rotates).

## No config at all

cashtop auto-detects a pool in `~/cashstratum` or `~/ckpool`, and honours `--root`, `--conf` and
`--log`. If it finds nothing and a terminal is attached, a one-time setup asks for the logs folder
and writes the config file.

## Flags

| Flag | Meaning |
|---|---|
| `--root DIR` | Pool root directory. |
| `--conf FILE` | Pool configuration file. |
| `--log FILE` | Pool log file. |
| `--demo[=showcase]` | Run on generated data. |
| `--notify MODE` | `auto`, `bell`, `osc9`, `osc777` or `off`. |
| `--quiet` | No celebrations or notifications. |
| `--reduce-motion` | Disable animations. |
| `--ascii` | ASCII-only glyphs. |
| `--no-color` | No colour. |
| `--theme NAME` | `cashgreen` or `mono`. |
| `--replay-last-block` | Replay the most recent block celebration. |
| `--once` | With `index`: sync every pool once, run one maintenance pass, exit. |
| `--version` | Print the version. |

## Safety

The node RPC is read-only: cashtop uses an allowlist of read methods and never calls a mutating one.
