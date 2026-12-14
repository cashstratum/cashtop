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

package pooltags

import "testing"

func TestNibBranches(t *testing.T) {
	for c, want := range map[byte]byte{'0': 0, '9': 9, 'a': 10, 'f': 15, 'A': 10, 'F': 15} {
		if got, ok := nib(c); !ok || got != want {
			t.Errorf("nib(%q) = %d,%v", c, got, ok)
		}
	}
	for _, c := range []byte{'g', 'G', '/', ' '} {
		if _, ok := nib(c); ok {
			t.Errorf("nib(%q) accepted", c)
		}
	}
}
