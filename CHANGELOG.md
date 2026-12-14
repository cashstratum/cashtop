# Changelog

## 2.0.0

First standalone release of cashtop, now in its own repository.

- **Instant open.** `cashtop index` is a background indexer that keeps a cache warm, so the
  dashboard opens as a reader (about 0.02 s on a 200 MB fixture pool). Without it, the dashboard draws at once and
  catches up in the background.
- **Log rotation.** Optional daily rotation (`rotate = daily`) with gzip compression, optional
  pruning (`keep_days`), no copytruncate, and a refusal to act on files that `logrotate` manages.
- **Rotated-log reading.** Rotated and gzipped logs are read like any other log, so history
  survives rotation.
- **CKPool support.** The pool software is detected automatically; panels that need CashStratum-only
  data are hidden on CKPool.
- **`cashtop.conf` and first-run setup.** Multiple named pools, `cashtop <pool>`, `cashtop init`,
  and a one-time setup when no pool is found. `init`, `index`, `version` and `help` are reserved
  names.
- **Prebuilt binaries** for Linux and macOS (amd64 and arm64), an install script and systemd units
  for the indexer.
