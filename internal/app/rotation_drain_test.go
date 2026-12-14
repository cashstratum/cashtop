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

package app

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/cashstratum/cashtop/v2/internal/fixturegen"
	"github.com/cashstratum/cashtop/v2/internal/poolindex"
	"github.com/cashstratum/cashtop/v2/internal/rotate"
)

// clusterText is log text holding a few logins and one solve at height h,
// stamped from start on.
func clusterText(seed uint64, start time.Time, h int) string {
	g := fixturegen.New(seed, start)
	var sb strings.Builder
	for i := 0; i < 2; i++ {
		sb.WriteString(g.Authorised())
		g.Advance(time.Millisecond)
	}
	for _, l := range g.BlockCluster(h, fixturegen.FullWorker(1, 0), "SV1") {
		sb.WriteString(l)
	}
	return sb.String()
}

func appendText(t *testing.T, p, s string) {
	t.Helper()
	f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(s); err != nil {
		t.Fatal(err)
	}
}

func sortedKeys(ks []blockKey) []blockKey {
	out := append([]blockKey(nil), ks...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Height != out[j].Height {
			return out[i].Height < out[j].Height
		}
		return out[i].Status < out[j].Status
	})
	return out
}

// Index passes run while the pool still writes the log the indexer just
// renamed: one pass already sees the pool's new live log, the pool writes
// the renamed file once more, and the file is compressed before the next
// pass. Every solve must survive, once, exactly as a cold rebuild sees them.
func TestServiceOncePassesKeepLateWritesToRotatedLog(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	tr, dir := tree(t, true)
	openView(t, dir, tr.LogPath)
	var lg logLines
	opts := ServiceOptions{Once: true, Logf: lg.logf, NoNode: true, LogrotateDirs: []string{t.TempDir()},
		Pools: []ServicePool{{Name: "main", Root: dir, LogPath: tr.LogPath, Rotate: "daily", Compress: "gzip"}}}
	pass := func() {
		t.Helper()
		lg = logLines{}
		if err := RunService(context.Background(), opts); err != nil {
			t.Fatal(err)
		}
		if lg.has("rescanned=true") || lg.has("failed") {
			t.Fatalf("pass log:\n%s", lg.String())
		}
	}
	pass()
	rots, _ := filepath.Glob(tr.LogPath + ".2026*")
	if len(rots) != 1 || strings.HasSuffix(rots[0], ".gz") {
		t.Fatalf("rotated files: %v", rots)
	}
	rot := rots[0]

	// Late writes on the renamed inode, then the pool's new live log. Live
	// lines are dated today so the next passes do not rotate it again.
	appendText(t, rot, clusterText(501, fixturegen.FixtureStart.Add(24*time.Hour), 9201))
	today := time.Now().UTC().Truncate(time.Hour)
	appendText(t, tr.LogPath, clusterText(502, today, 9202))
	pass()

	// The pass above left the renamed file draining; the pool writes it once
	// more, and it is compressed before the next pass.
	appendText(t, rot, clusterText(503, fixturegen.FixtureStart.Add(25*time.Hour), 9203))
	later := func() time.Time { return time.Now().Add(2 * time.Minute) }
	done, err := rotate.CompressReady(rotate.Config{Path: tr.LogPath, Policy: rotate.PolicyDaily,
		Compress: rotate.CompressGzip, Now: later})
	if err != nil || len(done) != 1 {
		t.Fatalf("compressed %v: %v", done, err)
	}
	appendText(t, tr.LogPath, clusterText(504, today.Add(time.Minute), 9204))
	pass()

	warm, info := openView(t, dir, tr.LogPath)
	if info.Rescanned {
		t.Fatalf("warm open rescanned: %+v", info)
	}
	seen := map[int64]int{}
	for _, k := range warm {
		if k.Status == poolindex.StatusAccepted {
			seen[k.Height]++
		}
	}
	for _, h := range []int64{9201, 9202, 9203, 9204} {
		if seen[h] != 1 {
			t.Fatalf("height %d accepted %d times: %v\n%s", h, seen[h], warm, lg.String())
		}
	}
	if err := os.RemoveAll(filepath.Join(os.Getenv("XDG_CACHE_HOME"), "cashtop")); err != nil {
		t.Fatal(err)
	}
	cold, info := openView(t, dir, tr.LogPath)
	if !info.Rescanned {
		t.Fatalf("cold open did not rescan: %+v", info)
	}
	if !reflect.DeepEqual(sortedKeys(warm), sortedKeys(cold)) {
		t.Fatalf("warm and cold blocks differ:\n%v\n%v", sortedKeys(warm), sortedKeys(cold))
	}
}
