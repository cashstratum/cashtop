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
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/cashstratum/cashtop/v2/internal/fixturegen"
)

func TestLogsDirDefault(t *testing.T) {
	if got := (Config{Root: "/srv/pool"}).logsDir(); got != "/srv/pool/logs" {
		t.Fatalf("default logs dir = %q", got)
	}
	if got := (Config{Root: "/srv/pool", LogsDir: "/srv/pool/mylogs"}).logsDir(); got != "/srv/pool/mylogs" {
		t.Fatalf("configured logs dir = %q", got)
	}
}

func TestOpenWithLogsFolderNotNamedLogs(t *testing.T) {
	_, dir := tree(t, true)
	logs := filepath.Join(dir, "mylogs")
	if err := os.Rename(filepath.Join(dir, "logs"), logs); err != nil {
		t.Fatal(err)
	}
	a, err := Open(Config{Root: dir, LogsDir: logs, LogPath: filepath.Join(logs, "cashstratum.log"),
		Memory: true, NoNode: true,
		Now: func() time.Time { return fixturegen.FixtureStart.Add(41 * time.Minute) }})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	s := a.Snapshot()
	if len(s.Workers) == 0 || s.Pool.Hashrate1m <= 0 {
		t.Fatalf("users and pool.status not read from the configured folder: %d workers, %v hashrate",
			len(s.Workers), s.Pool.Hashrate1m)
	}
	h, nd := newestShareDir(logs)
	if nd == "" {
		t.Fatal("no height directory in the configured folder")
	}
	if got, want := filepath.Dir(nd), logs; got != want {
		t.Fatalf("height directory under %q, want %q", got, want)
	}
	line := fmt.Sprintf(`{"workinfoid":1,"diff":300,"sdiff":400,"result":true,"createdate":"%d,0","workername":"%s.rig01","username":"%s"}`+"\n",
		fixturegen.FixtureStart.Unix()+60, fixturegen.BareAddr(3), fixturegen.Addr(3))
	if err := os.WriteFile(filepath.Join(nd, "00000000000000ff.sharelog"), []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
	dd, err := a.DrillDown(int(h))
	if err != nil {
		t.Fatal(err)
	}
	if len(dd.Jobs) == 0 {
		t.Fatal("drill-down did not read the sharelog from the configured folder")
	}
}
