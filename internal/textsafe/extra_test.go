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

package textsafe

import "testing"

func TestCSIIntermediateBytes(t *testing.T) {
	// ESC [ 1 SP q is a cursor-style sequence: parameter, intermediate, final.
	if got := Clean("a\x1b[1 qb"); got != "ab" {
		t.Errorf("Clean = %q", got)
	}
	// A CSI that breaks off after its intermediates stops before the next byte.
	if got := Clean("a\x1b[ \x01b"); got != "ab" {
		t.Errorf("Clean = %q", got)
	}
}

func TestEscAtEndOfInput(t *testing.T) {
	if got := skipEsc("abc", 3); got != 3 {
		t.Errorf("skipEsc past end = %d", got)
	}
	if got := Clean("ab\x1b"); got != "ab" {
		t.Errorf("Clean = %q", got)
	}
}

func TestLines(t *testing.T) {
	in := []string{"ok", "a\x1b[31mred\x1b[0m", "x\x07y"}
	out := Lines(in)
	want := []string{"ok", "ared", "xy"}
	for i := range want {
		if out[i] != want[i] || in[i] != want[i] {
			t.Errorf("line %d = %q (in %q), want %q", i, out[i], in[i], want[i])
		}
	}
	if got := Lines(nil); got != nil {
		t.Errorf("Lines(nil) = %v", got)
	}
}

func TestEscFollowedByControlByte(t *testing.T) {
	// ESC followed by a byte outside every escape class ends the sequence
	// without consuming it; the control byte is then dropped on its own.
	if got := Clean("a\x1b\x01b"); got != "ab" {
		t.Errorf("Clean = %q", got)
	}
}
