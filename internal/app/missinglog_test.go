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
	"bytes"
	"log"
	"os"
	"strings"
	"testing"
	"time"
)

// openLogged opens a memory app on dir and returns what it logged.
func openLogged(t *testing.T, dir string) string {
	t.Helper()
	var buf bytes.Buffer
	a, err := Open(Config{Root: dir, Memory: true, NoNode: true, Log: log.New(&buf, "", 0),
		Now: time.Now})
	if err != nil {
		t.Fatal(err)
	}
	a.Close()
	return buf.String()
}

func TestMissingLogAfterRotationWaits(t *testing.T) {
	tr, dir := tree(t, false)
	if err := os.Rename(tr.LogPath, tr.LogPath+".20260101"); err != nil {
		t.Fatal(err)
	}
	out := openLogged(t, dir)
	if strings.Contains(out, "does not exist") {
		t.Fatalf("misleading warning after rotation: %q", out)
	}
	if !strings.Contains(out, "waiting for the pool to reopen") {
		t.Fatalf("no waiting line: %q", out)
	}
}

func TestMissingLogWithoutRotatedWarns(t *testing.T) {
	tr, dir := tree(t, false)
	if err := os.Remove(tr.LogPath); err != nil {
		t.Fatal(err)
	}
	out := openLogged(t, dir)
	if !strings.Contains(out, "does not exist") || strings.Contains(out, "waiting for") {
		t.Fatalf("want the missing-log warning only: %q", out)
	}
}
