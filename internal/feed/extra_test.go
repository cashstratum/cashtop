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

package feed

import (
	"math"
	"strings"
	"testing"
)

// chunkLine builds a log line whose body is exactly joinChunk bytes, the size
// at which the daemon splits a message.
func chunkLine(ts, body string) string {
	pad := joinChunk - len(body)
	if pad < 0 {
		panic("body too long")
	}
	return "[2026-01-01 " + ts + "] " + body + strings.Repeat("x", pad)
}

func TestSplitLineChain(t *testing.T) {
	e := NewEngine(Config{})
	if rows := e.Feed(chunkLine("10:00:00.000", "ERROR part one "), 100); len(rows) != 0 {
		t.Fatalf("first chunk emitted %v", rows)
	}
	// A second full-size chunk inside the join gap keeps holding.
	if rows := e.Feed(chunkLine("10:00:00.010", "part two "), 700); rows != nil {
		t.Fatalf("middle chunk emitted %v", rows)
	}
	rows := e.Feed("[2026-01-01 10:00:00.020] tail", 1300)
	if len(rows) != 1 || rows[0].Offset != 100 || !strings.Contains(rows[0].Text, "part one") ||
		!strings.Contains(rows[0].Text, "part two") || !strings.HasSuffix(rows[0].Text, "tail") {
		t.Fatalf("joined rows = %+v", rows)
	}
	if e.Flush() != nil {
		t.Error("Flush after a completed join returned rows")
	}
}

func TestSplitLineFlushAndTimeout(t *testing.T) {
	e := NewEngine(Config{})
	e.Feed(chunkLine("10:00:00.000", "ERROR held "), 5)
	rows := e.Flush()
	if len(rows) != 1 || rows[0].Offset != 5 || !strings.Contains(rows[0].Text, "held") {
		t.Fatalf("flushed rows = %+v", rows)
	}
	if e.Flush() != nil {
		t.Error("second Flush returned rows")
	}

	// A follow-up line outside the join gap releases the held line first.
	e.Feed(chunkLine("10:00:00.000", "ERROR stale "), 9)
	rows = e.Feed("[2026-01-01 10:00:05.000] ERROR next", 99)
	if len(rows) != 2 || !strings.Contains(rows[0].Text, "stale") || !strings.Contains(rows[1].Text, "next") {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestStampHandling(t *testing.T) {
	if stampLen("") != 0 || stampLen("plain") != 0 || stampLen("[no close") != 0 {
		t.Error("stampLen accepted a non-stamp")
	}
	if got := stampLen("[2026-01-01 10:00:00.000] x"); got != 25 {
		t.Errorf("stampLen = %d", got)
	}
	for _, ts := range []string{"short", "2026-13-45 99:99:99"} {
		if _, ok := parseStamp(ts); ok {
			t.Errorf("parseStamp(%q) accepted", ts)
		}
	}
	if _, ok := lineStamp("no stamp here"); ok {
		t.Error("lineStamp accepted a plain line")
	}
	if got, ok := parseStamp("2026-01-01 10:00:00.250"); !ok || got.Nanosecond() != 250e6 {
		t.Errorf("parseStamp ms = %v %v", got, ok)
	}
	if got, ok := parseStamp("2026-01-01 10:00:00.xyz"); !ok || got.Nanosecond() != 0 {
		t.Errorf("parseStamp bad ms = %v %v", got, ok)
	}
	for _, h := range []string{"10:00", "10x00:00", "1a:00:00", "10:00x00"} {
		if validHMS(h) {
			t.Errorf("validHMS(%q) accepted", h)
		}
	}
	if !validHMS("10:00:00") {
		t.Error("validHMS rejected a good time")
	}
}

func TestOddStampsStillProduceRows(t *testing.T) {
	for _, line := range []string{
		"ERROR no stamp at all",
		"[2026-01-01 10:00] ERROR short stamp",
		"[2026-01-01 10x00:00] ERROR bad colon",
		"[2026-01-01 1a:00:00] ERROR bad digit",
		"[2026-13-45 99:99:99] ERROR bad date",
	} {
		rows := NewEngine(Config{}).Feed(line, 0)
		if len(rows) != 1 || !strings.Contains(rows[0].Text, "ERROR") || !rows[0].Time.IsZero() {
			t.Errorf("%q -> %+v", line, rows)
		}
	}
}

func TestAuthorisedWithoutUsableTime(t *testing.T) {
	e := NewEngine(Config{})
	line := "Authorised client 7 192.0.2.1 worker " + addrA + ".rig as user bitcoincash:" + addrA + " with diff 1024"
	if rows := e.Feed(line, 0); len(rows) != 1 {
		t.Fatalf("rows = %+v", rows)
	}
	if _, ok := e.authAt.lookup("7"); ok {
		t.Error("authorisation time recorded without a timestamp")
	}
}

func TestDurFormats(t *testing.T) {
	for d, want := range map[int]string{5: "5s", 59: "59s", 60: "1m00s", 125: "2m05s", 3599: "59m59s", 3600: "1h00m", 7384: "2h03m"} {
		if got := dur(d); got != want {
			t.Errorf("dur(%d) = %q, want %q", d, got, want)
		}
	}
}

func TestGroupLabelsAndColours(t *testing.T) {
	e := NewEngine(Config{Groups: ParseGroups("bitcoincash:" + addrA + " farm red\n" + addrB + " shed\n")})
	if got := e.label(addrA); got != " [farm]" {
		t.Errorf("label = %q", got)
	}
	if got := e.label("other"); got != "" {
		t.Errorf("label = %q", got)
	}
	if code, idx := e.addrColor(addrA); code != "1;31" || idx != -1 {
		t.Errorf("coloured group = %q %d", code, idx)
	}
	if code, idx := e.addrColor(addrB); code != "1" || idx != -1 {
		t.Errorf("uncoloured group = %q %d", code, idx)
	}
	if code, idx := e.addrColor("other"); !strings.HasPrefix(code, "38;5;") || idx < 0 {
		t.Errorf("palette colour = %q %d", code, idx)
	}
}

func TestBaseAddrAndNoprefix(t *testing.T) {
	for in, want := range map[string]string{
		"bitcoincash:qq.rig1": "qq", "qq.rig": "qq", "qq": "qq", "bitcoincash:qq": "qq",
	} {
		if got := baseAddr(in); got != want {
			t.Errorf("baseAddr(%q) = %q", in, got)
		}
	}
}

func TestAwkNumEdges(t *testing.T) {
	for in, want := range map[string]float64{
		"+5": 5, "-2.5": -2.5, "  7abc": 7, ".5": 0.5, "1e3": 1000, "1e+2x": 100, "2e": 2,
		"abc": 0, "": 0, "+": 0, ".": 0, "-": 0, "1e-400": 0,
	} {
		if got := awkNum(in); got != want {
			t.Errorf("awkNum(%q) = %v, want %v", in, got, want)
		}
	}
	if got := awkNum("1e999"); !math.IsInf(got, 1) {
		t.Errorf("awkNum overflow = %v", got)
	}
}

func TestJgetEdges(t *testing.T) {
	for _, c := range []struct{ s, key, want string }{
		{`{"a":"text"}`, "a", "text"},
		{`{"a":"unterminated`, "a", ""},
		{`{"a":5,"b":1}`, "a", "5"},
		{`{"a":5}`, "a", "5"},
		{`"a":7`, "a", "7"},
		{`{"a":1}`, "missing", ""},
	} {
		if got := jget(c.s, c.key); got != c.want {
			t.Errorf("jget(%q,%q) = %q, want %q", c.s, c.key, got, c.want)
		}
	}
}

func TestLuckBands(t *testing.T) {
	for in, want := range map[string]string{
		"": "", "5": "  luck 5.00%", "50": "  luck 50.0%", "999.9": "  luck 999.9%", "1500": "  luck 1500%",
	} {
		if got := luck(in); got != want {
			t.Errorf("luck(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestColourCodes(t *testing.T) {
	for in, want := range map[string]string{
		"208": "38;5;208", "red": "31", "green": "32", "yellow": "33", "blue": "34",
		"magenta": "35", "cyan": "36", "white": "37", "": "", "puce": "", "12x": "",
	} {
		if got := colourCode(in); got != want {
			t.Errorf("colourCode(%q) = %q, want %q", in, got, want)
		}
	}
	g := ParseGroups("# comment\n\nlonely\nbitcoincash:addr team 208\n")
	if g["lonely"] != (Group{}) || g["addr"] != (Group{Label: "team", Colour: "38;5;208"}) {
		t.Errorf("groups = %+v", g)
	}
}

func TestCapMapCompactsStaleOrder(t *testing.T) {
	m := newCapMap[int](2)
	m.set("keep", 1)
	// Keys that are set and deleted again pile up in the eviction order
	// until it is compacted.
	for i := 0; i < 20; i++ {
		k := string(rune('a' + i%3))
		m.set(k, i)
		m.del(k)
	}
	m.set("again", 2)
	if len(m.order) > 2*m.max+1 {
		t.Errorf("order not compacted: %v", m.order)
	}
	if v, ok := m.lookup("again"); !ok || v != 2 {
		t.Errorf("lookup = %v %v", v, ok)
	}
	seen := map[string]bool{}
	for _, k := range m.order {
		if seen[k] && m.m[k] != 0 {
			t.Errorf("duplicate live key %q in order", k)
		}
		seen[k] = true
	}
}
