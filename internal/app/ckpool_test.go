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
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cashstratum/cashtop/v2/internal/poolfmt"
)

const ckHash = "000000000000000000011f2d0c0b5b9a9d3c5e1d1b4f6a7a8b9c0d1e2f3a4b5c"

// ckTree writes a minimal tree shaped like upstream CKPool's: logs/ckpool.log
// with upstream-form lines and no CashStratum-only evidence.
func ckTree(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	logs := filepath.Join(dir, "logs")
	if err := os.MkdirAll(logs, 0o700); err != nil {
		t.Fatal(err)
	}
	body := strings.Join([]string{
		"[2026-01-01 00:00:00.100] ckpool stratifier starting",
		"[2026-01-01 00:00:01.100] Authorised client 1 192.0.2.7 worker 1BpEi6DfDAUFd7GtittLSdBeYJvcoaVggu.rig as user 1BpEi6DfDAUFd7GtittLSdBeYJvcoaVggu",
		"[2026-01-01 00:00:02.100] ZMQ block hash " + ckHash,
		"",
	}, "\n")
	if err := os.WriteFile(filepath.Join(logs, "ckpool.log"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestResolveRootFindsCKPoolLog(t *testing.T) {
	dir := ckTree(t)
	env := func(string) string { return "" }
	r, _, err := ResolveRoot("", filepath.Join(dir, "ckpool.conf"), env)
	if err != nil || r != dir {
		t.Fatalf("conf dir: %q %v", r, err)
	}
	home := t.TempDir()
	if err := os.Rename(dir, filepath.Join(home, "ckpool")); err != nil {
		t.Fatal(err)
	}
	r, _, err = ResolveRoot("", "", func(k string) string {
		if k == "HOME" {
			return home
		}
		return ""
	})
	if err != nil || r != filepath.Join(home, "ckpool") {
		t.Fatalf("home: %q %v", r, err)
	}
	if got := ResolveLogPath(r, "", ""); got != filepath.Join(r, "logs", "ckpool.log") {
		t.Fatalf("ResolveLogPath: %q", got)
	}
}

func TestResolveLogPathPrefersCashStratum(t *testing.T) {
	dir := ckTree(t)
	cs := filepath.Join(dir, "logs", "cashstratum.log")
	if err := os.WriteFile(cs, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := ResolveLogPath(dir, "", ""); got != cs {
		t.Fatalf("got %q", got)
	}
}

func TestErrNoRootNamesBothLogs(t *testing.T) {
	msg := ErrNoRoot.Error()
	if !strings.Contains(msg, "cashstratum.log") || !strings.Contains(msg, "ckpool.log") {
		t.Fatal(msg)
	}
	if _, _, err := ResolveRoot("", "", func(string) string { return "" }); err != nil && !errors.Is(err, ErrNoRoot) {
		t.Fatal(err)
	}
}

func TestCKPoolFlavourFromLog(t *testing.T) {
	t.Cleanup(func() { poolfmt.SetLegacyVerbatim(false) })
	dir := ckTree(t)
	a := openAt(t, dir, Config{}, time.Date(2026, 1, 1, 0, 1, 0, 0, time.UTC))
	if a.Flavour() != poolfmt.FlavourCKPool {
		t.Fatalf("flavour %v", a.Flavour())
	}
	s := a.Snapshot()
	if s.Flavour != poolfmt.FlavourCKPool {
		t.Fatalf("snapshot flavour %v", s.Flavour)
	}
	if len(s.Round.Miners) != 0 || len(s.Shares) != 0 {
		t.Fatalf("sharelog-derived data in CKPool mode: %+v %d", s.Round, len(s.Shares))
	}
	const legacy = "1BpEi6DfDAUFd7GtittLSdBeYJvcoaVggu"
	if got := poolfmt.CanonicalAddress(legacy); got != legacy {
		t.Fatalf("BTC address re-encoded: %q", got)
	}
	var authorised bool
	for _, r := range s.Feed {
		authorised = authorised || (strings.Contains(r.Text, "rig") && !strings.Contains(r.Text, "d="))
	}
	if !authorised {
		t.Fatalf("authorised row missing from feed: %+v", s.Feed)
	}
}

func TestCashStratumFlavourFromFixture(t *testing.T) {
	_, dir := tree(t, false)
	a := open(t, dir)
	if a.Flavour() == poolfmt.FlavourCKPool {
		t.Fatal("CashStratum fixture detected as CKPool")
	}
	if a.Snapshot().Flavour == poolfmt.FlavourCKPool {
		t.Fatal("snapshot flavour")
	}
	if got := poolfmt.CanonicalAddress("1BpEi6DfDAUFd7GtittLSdBeYJvcoaVggu"); got == "1BpEi6DfDAUFd7GtittLSdBeYJvcoaVggu" {
		t.Fatalf("BCH mode must convert legacy addresses, got %q", got)
	}
}
