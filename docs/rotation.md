# Log rotation

cashtop can rotate a pool's log for you. It is off by default and is the only thing in cashtop that
writes to the logs folder.

## Enable

```ini
[pool main]
logs      = /home/alice/cashstratum/logs
rotate    = daily
compress  = gzip
keep_days = 0
```

Rotation runs inside `cashtop index`, so the indexer needs write access to the logs folder.

## What happens

1. Once a day, `<name>.log` is renamed to `<name>.log.YYYYMMDD`. If that name exists, a numeric
   suffix `.N` is added.
2. The pool reopens its log (CKPool and CashStratum do this every 60 seconds).
3. After more than 65 seconds, once the pool has reopened its log, the rotated file is gzipped
   (`compress = gzip`).

cashtop never uses copytruncate, and it refuses to rotate a file that `logrotate` already manages.

## Reading history

Rotated logs stay in the same folder, and cashtop reads them all, including `.gz`. History
survives rotation.

## Deleting old logs

`keep_days = 0` means cashtop never deletes anything. Set a number of days to have cashtop remove
rotated logs older than that. If another tool already prunes old logs on your host, leave
`keep_days` at `0`. CashStratum installs ship `clean-old-blocks.sh`, whose `ROTATED_LOG_DAYS`
setting owns deletion there.
