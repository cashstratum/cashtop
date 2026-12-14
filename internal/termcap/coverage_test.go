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

package termcap

import (
	"math"
	"strings"
	"testing"
)

func TestTerminalString(t *testing.T) {
	want := map[Terminal]string{
		ITerm2: "iTerm2", WezTerm: "WezTerm", Kitty: "kitty", Ghostty: "Ghostty",
		VTE: "VTE", AppleTerminal: "Apple Terminal", Other: "other", Unknown: "unknown",
		Terminal(99): "unknown",
	}
	for term, s := range want {
		if got := term.String(); got != s {
			t.Errorf("%d: got %q want %q", term, got, s)
		}
	}
}

func TestParseNotify(t *testing.T) {
	for in, want := range map[string]Notify{
		"": NotifyAuto, " AUTO ": NotifyAuto, "Bell": NotifyBell, "osc9": NotifyOSC9,
		"osc777": NotifyOSC777, "off": NotifyOff,
	} {
		got, ok := ParseNotify(in)
		if !ok || got != want {
			t.Errorf("%q: got %q,%v want %q", in, got, ok, want)
		}
	}
	if got, ok := ParseNotify("bogus"); ok || got != NotifyAuto {
		t.Errorf("bogus: %q,%v", got, ok)
	}
}

func TestDetectBadNotifyKeepsAuto(t *testing.T) {
	c := Detect(env(map[string]string{"TERM": "xterm"}), Flags{Notify: "nope", Quiet: true})
	if c.Notify != NotifyAuto || !c.Quiet {
		t.Errorf("caps: %+v", c)
	}
	c = Detect(env(map[string]string{"TERM": "dumb"}), Flags{Notify: "off"})
	if c.Notify != NotifyOff || !c.NoColor {
		t.Errorf("dumb: %+v", c)
	}
}

func TestIdentifyEnvAllPaths(t *testing.T) {
	cases := []struct {
		env  map[string]string
		want Terminal
	}{
		{map[string]string{"TERM_PROGRAM": "iTerm.app"}, ITerm2},
		{map[string]string{"TERM_PROGRAM": "ghostty"}, Ghostty},
		{map[string]string{"TERM_PROGRAM": "kitty"}, Kitty},
		{map[string]string{"TERM_PROGRAM": "vscode"}, Unknown},
		{map[string]string{"WEZTERM_EXECUTABLE": "/x"}, WezTerm},
		{map[string]string{"WEZTERM_UNIX_SOCKET": "/x"}, WezTerm},
		{map[string]string{"GHOSTTY_BIN_DIR": "/x"}, Ghostty},
	}
	for _, tc := range cases {
		if got := identifyEnv(env(tc.env)); got != tc.want {
			t.Errorf("%v: got %v want %v", tc.env, got, tc.want)
		}
	}
}

func TestWithXTVersionMore(t *testing.T) {
	c := Caps{Terminal: Unknown}
	for in, want := range map[string]Terminal{
		"screen 4.9": Unknown, "gnome-terminal 3": VTE, "foot": Other,
	} {
		if got := c.WithXTVersion(in).Terminal; got != want {
			t.Errorf("%q: got %v want %v", in, got, want)
		}
	}
	// An already-known terminal is not downgraded by an unrecognised reply.
	if got := (Caps{Terminal: Kitty}).WithXTVersion("foot").Terminal; got != Kitty {
		t.Errorf("downgraded to %v", got)
	}
	if c.Identified() || !(Caps{Terminal: Other}).Identified() {
		t.Error("Identified")
	}
}

func TestCountingWriterWrapped(t *testing.T) {
	var sb strings.Builder
	w := &CountingWriter{W: &sb}
	if n, err := w.Write([]byte("abc")); n != 3 || err != nil || sb.String() != "abc" || w.Bytes() != 3 {
		t.Errorf("wrapped write: %d %v %q %d", n, err, sb.String(), w.Bytes())
	}
}

func TestBELAndSanitizeControls(t *testing.T) {
	if BEL() != "\a" {
		t.Error("BEL")
	}
	if got := Sanitize("a\tb\x7fc\u0085d e"); got != "a bcd e" {
		t.Errorf("sanitize: %q", got)
	}
}

func TestNotificationsPerTerminal(t *testing.T) {
	for _, tm := range []Terminal{WezTerm, Ghostty, VTE} {
		got := Notifications(Caps{Notify: NotifyAuto, Terminal: tm}, "T", "")
		if len(got) != 2 || got[0] != "\a" {
			t.Errorf("%v: %q", tm, got)
		}
	}
	got := Notifications(Caps{Notify: NotifyAuto, Terminal: Ghostty, InTmux: true}, "T", "B")
	if len(got) != 2 || !strings.HasPrefix(got[1], "\x1bPtmux;") {
		t.Errorf("tmux wrap: %q", got)
	}
	if got := Notifications(Caps{Notify: NotifyOSC9}, "T", "B"); len(got) != 1 || got[0] != "\x1b]9;T: B\a" {
		t.Errorf("osc9: %q", got)
	}
}

func TestTmuxHintSkips(t *testing.T) {
	for _, c := range []Caps{
		{InTmux: true, Quiet: true}, {InTmux: true, Notify: NotifyOff}, {InTmux: true, Notify: NotifyBell},
	} {
		if c.TmuxHint(new(bool)) != "" {
			t.Errorf("%+v should not hint", c)
		}
	}
	if (Caps{InTmux: true}).TmuxHint(nil) != "" {
		t.Error("nil shown")
	}
	done := true
	if (Caps{InTmux: true}).TmuxHint(&done) != "" {
		t.Error("already shown")
	}
}

func TestGlyphEdgeCases(t *testing.T) {
	u, a := Caps{Glyphs: UTF8}, Caps{Glyphs: ASCII}
	nan := math.NaN()
	if u.SparkLevel(nan) != '▁' || u.SparkLevel(-1) != '▁' || u.SparkLevel(5) != '█' {
		t.Error("spark clamp")
	}
	if u.BrailleFallback('⠀') != ' ' || a.BrailleFallback('⠀') != ' ' || a.BrailleFallback('⣿') != '.' {
		t.Error("braille fallback")
	}
	if !u.BrailleOK() {
		t.Error("braille ok")
	}
}
