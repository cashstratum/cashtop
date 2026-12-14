# Using cashtop with CKPool

cashtop detects CKPool and CashStratum automatically.

## What works on CKPool

Dashboard, workers, blocks, feed and network tabs, rotated and gzipped log history, and the
block-found celebration. BTC and BCH addresses are shown as the pool logs them.

## What is hidden

CKPool does not log some data that CashStratum does, so these panels are hidden:

- reject analytics
- rental and pinned difficulty events
- luck and round fields
- worker disconnect history
- solve index and finder effort
- the finder column and the dashboard round table
- sharelog history: upstream CKPool keeps only the last share per sharelog file

The status bar shows `CKPool mode` when this applies.

## Sharelogs

Start `ckpool` with `-L` to write sharelogs. Without it there are none for cashtop to read.

## Setup

```sh
cashtop --root ~/ckpool      # or let cashtop auto-detect ~/ckpool
cashtop init                 # or write a pool section in cashtop.conf
```
