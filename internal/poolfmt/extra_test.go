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

package poolfmt

import (
	"errors"
	"strings"
	"testing"
)

// brokenReader fails every read with a non-limit error.
type brokenReader struct{}

func (brokenReader) Read([]byte) (int, error) { return 0, errors.New("read failed") }

const bigInt = "99999999999999999999" // overflows int64

func TestReadErrorsPropagate(t *testing.T) {
	if _, err := readAll(brokenReader{}); err == nil {
		t.Error("readAll swallowed the error")
	}
	if _, err := readAll(nil); !errors.Is(err, ErrEmpty) {
		t.Errorf("readAll(nil) = %v", err)
	}
	if _, err := ParsePoolStatus(brokenReader{}); err == nil {
		t.Error("ParsePoolStatus swallowed the error")
	}
	if _, err := ParseSolvedHeights(brokenReader{}); err == nil || errors.Is(err, ErrTooLong) {
		t.Errorf("ParseSolvedHeights = %v", err)
	}
	if _, err := ParseSolveHeader(brokenReader{}); err == nil {
		t.Error("ParseSolveHeader swallowed the error")
	}
	if _, err := ParseSolvesIndex(brokenReader{}); err == nil {
		t.Error("ParseSolvesIndex swallowed the error")
	}
}

func TestNilReaders(t *testing.T) {
	if _, err := ParseSolvedHeights(nil); !errors.Is(err, ErrEmpty) {
		t.Errorf("ParseSolvedHeights(nil) = %v", err)
	}
	if _, err := ParseSolveHeader(nil); !errors.Is(err, ErrEmpty) {
		t.Errorf("ParseSolveHeader(nil) = %v", err)
	}
	if _, err := ParseSolvesIndexIn(nil, nil); !errors.Is(err, ErrEmpty) {
		t.Errorf("ParseSolvesIndexIn(nil) = %v", err)
	}
}

func TestParseHashrateEdges(t *testing.T) {
	for _, s := range []string{".", "K", "1.2.3", "12x", "-5"} {
		if _, err := ParseHashrate(s); err == nil {
			t.Errorf("ParseHashrate(%q) accepted", s)
		}
	}
}

func TestDigitsBounds(t *testing.T) {
	if _, ok := digits("12", 1, 3); ok {
		t.Error("digits ran past the end")
	}
	if v, ok := digits("a123", 1, 3); !ok || v != 123 {
		t.Errorf("digits = %d %v", v, ok)
	}
	if _, ok := digits("1x3", 0, 3); ok {
		t.Error("digits accepted a letter")
	}
}

func TestSolveFilenameOverflow(t *testing.T) {
	name := bigInt + "-" + strings.Repeat("a", 64) + ".log"
	if _, _, ok := ParseSolveFilename(name); ok {
		t.Error("overflowing height accepted")
	}
}

func TestSolveHeaderLimits(t *testing.T) {
	var b strings.Builder
	b.WriteString("# preserved 2026-01-01\n")
	b.WriteString("# just a remark with no key\n")
	b.WriteString("# height: 12\n")
	for i := 0; i < 70; i++ {
		b.WriteString("# filler line\n")
	}
	b.WriteString("# source: late\n")
	h, err := ParseSolveHeader(strings.NewReader(b.String()))
	if err != nil || h.Height != 12 || h.Source != "" || h.Preserved == "" {
		t.Errorf("header = %+v %v", h, err)
	}
}

func TestFlavourStrings(t *testing.T) {
	for f, want := range map[Flavour]string{
		FlavourUnknown: "unknown", FlavourCashStratum: "CashStratum", FlavourCKPool: "CKPool",
	} {
		if f.String() != want {
			t.Errorf("%d = %q", f, f.String())
		}
	}
}

func TestFlavourObserveEvent(t *testing.T) {
	cases := []struct {
		name string
		ev   Event
		want Flavour
	}{
		{"authorised with diff", Event{Kind: KindAuthorised, AuthDiff: some(1.0)}, FlavourCashStratum},
		{"authorised without diff", Event{Kind: KindAuthorised}, FlavourCKPool},
		{"zmq with endpoint", Event{Kind: KindZMQBlock, Endpoint: some(int64(1))}, FlavourCashStratum},
		{"zmq without endpoint", Event{Kind: KindZMQBlock}, FlavourCKPool},
		{"rental", Event{Kind: KindRentalDetected}, FlavourCashStratum},
		{"pattern diff", Event{Kind: KindPatternDiff}, FlavourCashStratum},
		{"password diff", Event{Kind: KindPasswordDiff}, FlavourCashStratum},
		{"pool with luck", Event{Kind: KindPool, Pool: PoolStatus{Luck: 1}}, FlavourCashStratum},
		{"pool without luck", Event{Kind: KindPool}, FlavourUnknown},
		{"user with luck", Event{Kind: KindUser, Stats: UserStats{Luck: some(1.0)}}, FlavourCashStratum},
		{"user plain", Event{Kind: KindUser}, FlavourUnknown},
		{"worker with connects", Event{Kind: KindWorker, WStat: WorkerStats{Connects: some(int64(1))}}, FlavourCashStratum},
		{"worker plain", Event{Kind: KindWorker}, FlavourUnknown},
		{"pool start ckpool", Event{Kind: KindPoolStart, Extra: "ckpool"}, FlavourCKPool},
		{"pool start cashstratum", Event{Kind: KindPoolStart, Extra: "cashstratum"}, FlavourCashStratum},
		{"unrelated", Event{Kind: KindSolved}, FlavourUnknown},
	}
	for _, c := range cases {
		var d FlavourDetector
		d.ObserveEvent(c.ev)
		if got := d.Flavour(); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestJoinerHelpers(t *testing.T) {
	closed := map[string]bool{
		`no braces`:            false,
		`{"a":1} trailing`:     false,
		`{"a":"x\"}"}`:         true, // escaped quote and brace inside a string
		`{"a":{}`:              false,
		`{"a":"}"}`:            true,
		`prefix {"a":{"b":1}}`: true,
		`{"a":1}}`:             false,
	}
	for body, want := range closed {
		if got := jsonClosed(body); got != want {
			t.Errorf("jsonClosed(%q) = %v", body, got)
		}
	}
	for in, want := range map[string]string{
		"no bracket":        "",
		"[unterminated":     "",
		"[2026-01-01] rest": "[2026-01-01]",
	} {
		if got := stampOf(in); got != want {
			t.Errorf("stampOf(%q) = %q", in, got)
		}
	}
	if _, ok := stampMs("[2026-01-01 10:00]"); ok {
		t.Error("short stamp accepted")
	}
	if _, ok := stampMs("[2026-01-01 aa:00:00.000]"); ok {
		t.Error("non-digit stamp accepted")
	}
	if v, ok := stampMs("[2026-01-01 01:02:03.004]"); !ok || v != ((1*60+2)*60+3)*1000+4 {
		t.Errorf("stampMs = %d %v", v, ok)
	}
}

func TestParseBodyMalformedForms(t *testing.T) {
	huge := strings.Repeat("9", 400)
	hash := strings.Repeat("a", 64)
	for _, body := range []string{
		"Authorised nonsense",
		"Authorised client 1 192.0.2.1 worker a.b as user a with diff " + huge,
		"Dropped nothing useful",
		"Dropped 1 192.0.2.1 with " + bigInt + " subclients",
		"User a:{not json}",
		"User a",
		"Worker a:{not json}",
		"Worker a",
		"Pool without colon",
		"Pool:{\"unknown\":1}",
		"Block solved after " + bigInt + " shares at 1.5% diff",
		"Block something else",
		"SV2/JD unknown message",
		"ZMQ block hash " + hash + " from endpoint " + bigInt,
	} {
		if ev := ParseBody(body); ev.Kind != KindUnknown {
			t.Errorf("ParseBody(%q) = %v", body, ev.Kind)
		}
	}
	ev := ParseBody("Client 5 set difficulty to 100 via password parameter (pinned, requested " + bigInt + ")")
	if ev.Kind != KindUnknown {
		t.Errorf("overflowing requested diff = %v", ev.Kind)
	}
}

func TestParsePoolMalformedObjects(t *testing.T) {
	for _, js := range []string{
		`{"runtime":"text"}`,
		`{"runtime":null}`,
		`{"hashrate1m":bad}`,
		`{"diff":"text"}`,
		`{"diff":null}`,
		`{"other":1}`,
	} {
		var ps PoolStatus
		if poolFrom(js, &ps) {
			t.Errorf("poolFrom(%s) accepted", js)
		}
	}
}

func TestHashrateValues(t *testing.T) {
	if v, ok := hr([]byte(`12.5`)); !ok || v != 12.5 {
		t.Errorf("numeric hr = %v %v", v, ok)
	}
	if v, ok := hr([]byte(`"2K"`)); !ok || v != 2000 {
		t.Errorf("string hr = %v %v", v, ok)
	}
	for _, raw := range []string{``, `null`, `"abc`, `"zz"`} {
		if _, ok := hr([]byte(raw)); ok {
			t.Errorf("hr(%q) accepted", raw)
		}
	}
	if _, ok := decodeStats(`{bad`); ok {
		t.Error("decodeStats accepted bad JSON")
	}
}
