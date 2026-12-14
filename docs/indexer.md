# The indexer

`cashtop index` is a headless process that indexes every pool in `cashtop.conf` and keeps the cache
warm.

```sh
cashtop index          # run until stopped
cashtop index --once   # sync once and exit
```

## What it gives you

- With an indexer running, the dashboard opens as a reader (about 0.02 s on a 200 MB fixture pool). A dashboard opened as a reader stays a reader.
- Without one, the dashboard still draws immediately and catches up in the background.
- For pools with `rotate = daily`, the indexer also performs [log rotation](rotation.md).

## Output and exit codes

One line per event goes to stderr, prefixed `cashtop index: pool=<name>`, so journald keeps a
readable log. SIGINT and SIGTERM flush the caches before the process exits.

| Exit code | Meaning |
|---|---|
| 0 | Stopped cleanly, or `--once` finished |
| 1 | Every pool failed |
| 2 | Nothing to index |

Used with `--root`, `--conf` or `--log` and no pool name, `index` ignores `cashtop.conf`, so it
never rotates (`cashtop index --root ~/ckpool` only keeps the cache warm).

## Who runs it

Run it as the **same user** who runs the dashboard. The cache is in `~/.cache/cashtop` (mode
`0700`), so another user would not share it.

It needs read access to the logs folder. It needs write access only if rotation is on or `keep_days` is above 0.

## systemd, system service

```sh
sudo cp packaging/systemd/cashtop-index.service /etc/systemd/system/
sudo editor /etc/systemd/system/cashtop-index.service   # set User=
sudo systemctl daemon-reload
sudo systemctl enable --now cashtop-index
```

## systemd, user service

```sh
mkdir -p ~/.config/systemd/user
cp packaging/systemd/cashtop-index.user.service ~/.config/systemd/user/cashtop-index.service
systemctl --user daemon-reload
systemctl --user enable --now cashtop-index
loginctl enable-linger "$USER"   # keep it running after you log out
```

Both units run `/usr/local/bin/cashtop index` with `Restart=always`, `Nice=10` and idle I/O
scheduling, so they stay out of the pool's way. Edit `ExecStart` if you installed the binary
elsewhere (the install script falls back to `~/.local/bin`).

## Troubleshooting

- `systemctl status cashtop-index` or `journalctl -u cashtop-index` for logs.
- The cache is derived data. Delete `~/.cache/cashtop` and it is rebuilt from the logs.
