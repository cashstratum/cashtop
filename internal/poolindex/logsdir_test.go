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
	"path/filepath"
	"testing"
)

func TestLogsDirDefaultsToRootLogs(t *testing.T) {
	root := t.TempDir()
	ix := &Index{opt: Options{Root: root}}
	if got, want := ix.logsDir(), filepath.Join(root, "logs"); got != want {
		t.Fatalf("logsDir = %q, want %q", got, want)
	}
	ix2, err := Open(Options{Root: root, Memory: true})
	if err != nil {
		t.Fatal(err)
	}
	defer ix2.Close()
	if got, want := ix2.opt.LogsDir, filepath.Join(root, "logs"); got != want {
		t.Fatalf("opened LogsDir = %q, want %q", got, want)
	}
	if got, want := ix2.opt.LogPath, filepath.Join(root, "logs", "cashstratum.log"); got != want {
		t.Fatalf("LogPath = %q, want %q", got, want)
	}
}

func TestLogsDirNamedOtherThanLogs(t *testing.T) {
	root := t.TempDir()
	logs := filepath.Join(root, "mylogs")
	if err := os.MkdirAll(filepath.Join(logs, "000000ab"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "logs", "000000ff"), 0o755); err != nil {
		t.Fatal(err)
	}
	ix, err := Open(Options{Root: root, LogsDir: logs, Memory: true})
	if err != nil {
		t.Fatal(err)
	}
	defer ix.Close()
	if got, want := ix.opt.LogPath, filepath.Join(logs, "cashstratum.log"); got != want {
		t.Fatalf("LogPath = %q, want %q", got, want)
	}
	h, dir, ok := ix.newestHeightDir()
	if !ok || h != 0xab || dir != filepath.Join(logs, "000000ab") {
		t.Fatalf("newestHeightDir = %d %q %v", h, dir, ok)
	}
}
