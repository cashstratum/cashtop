//go:build unix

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

package poolindex

import (
	"os"
	"syscall"
)

func inodeSys(st os.FileInfo) uint64 {
	if s, ok := st.Sys().(*syscall.Stat_t); ok {
		return uint64(s.Ino)
	}
	return 0
}
