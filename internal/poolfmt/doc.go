/*
 * cashtop: a terminal dashboard for CashStratum and CKPool mining pools.
 * https://github.com/cashstratum/cashtop | https://cashstratum.com
 *
 * Copyright 2026 Shirleyson Kaisser
 *
 * This program is free software; you can redistribute it and/or modify it
 * under the terms of the GNU General Public License as published by the Free
 * Software Foundation; either version 3 of the License, or (at your option)
 * any later version.  See LICENSE for more details.
 */

// Package poolfmt parses the on-disk and log formats written by the
// CashStratum pool daemon: cashstratum.log lines, users/<address> files,
// pool.status, sharelog records, solved-heights.idx and the optional solves/
// archive.
//
// The package is pure: it does only io.Reader work, uses the standard library,
// and every function is total (bad input yields an error or an Unknown event,
// never a panic).
package poolfmt
