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

// Package feed turns raw pool log lines into the filtered, annotated rows of
// the live feed. The rules are an ordered, first-match-wins port of
// monitor.sh's filtered view: idle users and the pool's own API probes are
// hidden, difficulty-source tags are attached to the next connect, quick
// reconnect loops fold into a single FLAP row, and the three Pool lines of a
// minute collapse into one POOL row.
//
// The engine is stateful and single-goroutine: feed it lines in file order.
// Elapsed times use full timestamps, so gaps longer than a day do not wrap.
package feed
