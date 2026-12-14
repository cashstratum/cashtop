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

package fixturegen

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// markerWriter accepts every line until one contains marker, then fails. It
// implements WriteString so a one-byte bufio buffer hands it whole lines.
type markerWriter struct{ marker string }

var errMarker = errors.New("marker hit")

func (m markerWriter) WriteString(s string) (int, error) {
	if strings.Contains(s, m.marker) {
		return 0, errMarker
	}
	return len(s), nil
}

func (m markerWriter) Write(p []byte) (int, error) { return m.WriteString(string(p)) }

func TestGenerateLogStopsOnWriteError(t *testing.T) {
	saved := bulkBufSize
	bulkBufSize = 1
	t.Cleanup(func() { bulkBufSize = saved })
	// Each marker is produced by exactly one kind of generated event, so the
	// failure lands inside that event's multi-line loop.
	for _, marker := range []string{
		"Possible block solve", // block cluster
		"Block hash changed",   // new tip
		"Pool:{",               // periodic tick
		"Stored local",         // workbase
		"Authorised client",
		"Dropped client",
		"User ",
	} {
		n, err := GenerateLogSplit(markerWriter{marker}, 1<<40, 3, false)
		if !errors.Is(err, errMarker) {
			t.Errorf("%q: err = %v after %d bytes", marker, err, n)
		}
	}
}

func TestGenerateLogFlushError(t *testing.T) {
	// With the default buffer the failure surfaces on the final flush.
	if _, err := GenerateLog(markerWriter{"User "}, 10_000, 1); !errors.Is(err, errMarker) {
		t.Errorf("err = %v", err)
	}
}

func TestSplitLine(t *testing.T) {
	stamp := "[2026-01-01 00:00:00.000] "
	short := stamp + strings.Repeat("a", chunkBody) + "\n"
	if got := SplitLine(short); len(got) != 1 || got[0] != short {
		t.Errorf("a full-size body must stay whole, got %d pieces", len(got))
	}
	if got := SplitLine("no stamp " + strings.Repeat("a", 900)); len(got) != 1 {
		t.Errorf("an unstamped line must stay whole, got %d pieces", len(got))
	}
	long := stamp + strings.Repeat("b", 2*chunkBody+7) + "\n"
	got := SplitLine(long)
	if len(got) != 3 {
		t.Fatalf("pieces = %d", len(got))
	}
	for i, p := range got {
		if !strings.HasPrefix(p, stamp) || !strings.HasSuffix(p, "\n") {
			t.Errorf("piece %d lost its stamp or newline", i)
		}
	}
	if strings.Join(got, "") != stamp+strings.Repeat("b", chunkBody)+"\n"+stamp+strings.Repeat("b", chunkBody)+"\n"+stamp+"bbbbbbb\n" {
		t.Error("pieces do not reassemble")
	}
	// Without a trailing newline the pieces carry none either.
	bare := SplitLine(stamp + strings.Repeat("c", chunkBody+1))
	if len(bare) != 2 || strings.HasSuffix(bare[0], "\n") || strings.HasSuffix(bare[1], "\n") {
		t.Errorf("bare pieces = %q", bare)
	}
}

func TestSplitAndVerboseSwitches(t *testing.T) {
	g := New(5, FixtureStart)
	long := Stamp(g.now) + strings.Repeat("z", 600) + "\n"
	if got := g.splitLines([]string{long}); len(got) != 1 {
		t.Errorf("splitting is off by default, got %d lines", len(got))
	}
	g.SetSplit(true)
	if got := g.splitLines([]string{long, "short\n"}); len(got) != 3 {
		t.Errorf("split lines = %d", len(got))
	}
	plain := g.User(0)
	g.SetVerbose(true)
	if v := g.User(0); !strings.Contains(v, "lastrejectreason") || strings.Contains(plain, "lastrejectreason") {
		t.Error("verbose switch did not change the User line")
	}
}

func TestVerboseUserNeverExactlyOneChunk(t *testing.T) {
	g := New(1, FixtureStart)
	g.SetUsers(1, 3)
	g.NetworkDiff = 1e5 // sizes the line so some seeds land on exactly one chunk
	g.SetVerbose(true)
	padded := 0
	for i := 0; i < 3000; i++ {
		l := g.User(0)
		if body := len(l) - len(Stamp(g.now)) - 1; body == chunkBody {
			t.Fatalf("line %d body is exactly %d bytes", i, chunkBody)
		}
		if strings.HasSuffix(l, " }\n") {
			padded++
		}
		g.Advance(1)
	}
	if padded == 0 {
		t.Error("no line needed the padding")
	}
}

func TestGeneratorAccessors(t *testing.T) {
	g := New(9, FixtureStart)
	if !g.Now().Equal(FixtureStart) {
		t.Errorf("Now = %v", g.Now())
	}
	if n := g.Intn(10); n < 0 || n >= 10 {
		t.Errorf("Intn = %d", n)
	}
	w := g.Worker(1, 2)
	if !strings.Contains(w, "Worker "+FullWorker(1, 2)+":{") {
		t.Errorf("Worker line = %q", w)
	}
}

func TestBlockEventString(t *testing.T) {
	e := BlockEvent{Height: 12, Hash: "ab", Finder: "w"}
	if got := e.String(); got != "12 ab w" {
		t.Errorf("String = %q", got)
	}
}

func TestValueEdges(t *testing.T) {
	if IP(-4) != IP(4) {
		t.Errorf("IP(-4) = %q, IP(4) = %q", IP(-4), IP(4))
	}
	for _, h := range []float64{0, 0.5, -3} {
		if got := SuffixString(h); got != "0" {
			t.Errorf("SuffixString(%v) = %q", h, got)
		}
	}
}

func TestVerifyCashAddrRejects(t *testing.T) {
	good := Addr(0)
	if !VerifyCashAddr(good) {
		t.Fatal("generated address does not verify")
	}
	for _, bad := range []string{"nocolon", "bitcoincash:short", "bitcoincash:", good[:len(good)-1] + "b", "bitcoincash:" + strings.Repeat("!", 40)} {
		if VerifyCashAddr(bad) {
			t.Errorf("VerifyCashAddr(%q) accepted", bad)
		}
	}
}

func TestSolvedHeightsIdxSortsAndDedupes(t *testing.T) {
	got := string(SolvedHeightsIdx([]int{300, 100, 200, 100, 300}))
	want := "# cashstratum solve index v1: verified baseline\n00000064\n000000c8\n0000012c\n"
	if got != want {
		t.Errorf("idx = %q", got)
	}
	if got := string(SolvedHeightsIdx(nil)); !strings.HasPrefix(got, "# cashstratum") || strings.Count(got, "\n") != 1 {
		t.Errorf("empty idx = %q", got)
	}
}

// blockPath makes dir/rel an obstacle: a regular file where the tree wants a
// directory, or a directory where it wants a file.
func blockPath(t *testing.T, dir, rel string, asDir bool) {
	t.Helper()
	p := filepath.Join(dir, rel)
	if asDir {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		return
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestWriteTreeReportsEachFailure(t *testing.T) {
	ref := t.TempDir()
	tr, err := WriteTree(ref, DefaultSeed, true)
	if err != nil || len(tr.Found) == 0 {
		t.Fatal(err)
	}
	shares, _ := filepath.Glob(filepath.Join(ref, "logs", "0*", "*.sharelog"))
	if len(shares) == 0 {
		t.Fatal("no sharelog to obstruct")
	}
	shareRel, _ := filepath.Rel(ref, shares[0])
	first := tr.Found[0]

	cases := []struct {
		name  string
		setup func(t *testing.T, dir string)
	}{
		{"log file", func(t *testing.T, dir string) { blockPath(t, dir, "logs", false) }},
		{"users dir", func(t *testing.T, dir string) { blockPath(t, dir, "logs/users", false) }},
		{"pool status", func(t *testing.T, dir string) { blockPath(t, dir, "logs/pool", false) }},
		{"sharelog", func(t *testing.T, dir string) { blockPath(t, dir, shareRel, true) }},
		{"solved heights", func(t *testing.T, dir string) { blockPath(t, dir, "solved-heights.idx", true) }},
		{"solve file", func(t *testing.T, dir string) {
			blockPath(t, dir, filepath.Join("solves", SolveFileName(first.Height, first.Hash)), true)
		}},
		{"solve index", func(t *testing.T, dir string) { blockPath(t, dir, "solves/INDEX.tsv", true) }},
	}
	for _, c := range cases {
		dir := t.TempDir()
		c.setup(t, dir)
		if _, err := WriteTree(dir, DefaultSeed, true); err == nil {
			t.Errorf("%s: WriteTree succeeded despite the obstacle", c.name)
		}
	}
}
