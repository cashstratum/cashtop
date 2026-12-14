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

package glyphs

import "testing"

func TestTagAndOwned(t *testing.T) {
	cases := []struct {
		c     Class
		tag   string
		owned bool
	}{
		{ASIC, "asic", true},
		{Axe, "axe", true},
		{Rental, "rent", false},
		{Proxy, "proxy", false},
		{Software, "soft", false},
		{Unknown, "?", false},
		{Class(99), "?", false},
	}
	for _, tc := range cases {
		if got := tc.c.Tag(); got != tc.tag {
			t.Errorf("Tag(%d) = %q, want %q", tc.c, got, tc.tag)
		}
		if got := tc.c.Owned(); got != tc.owned {
			t.Errorf("Owned(%d) = %v, want %v", tc.c, got, tc.owned)
		}
	}
}

func TestInferProxyAndFallback(t *testing.T) {
	if got := Infer("ckproxy/1.0", ""); got != Proxy {
		t.Errorf("proxy: %v", got)
	}
	// The useragent is checked first; the worker name only decides when the
	// useragent matches nothing.
	if got := Infer("unknown/1", "u.bitaxe1"); got != Axe {
		t.Errorf("worker fallback: %v", got)
	}
	if got := Infer("", ""); got != Unknown {
		t.Errorf("empty: %v", got)
	}
}

func TestBadgeAll(t *testing.T) {
	if Badge(Axe, true) != "*" || Badge(Proxy, false) != "◇" || Badge(Software, true) != "o" {
		t.Error("badge variants")
	}
}
