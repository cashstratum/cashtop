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
	"errors"
	"fmt"
	"os"
	"syscall"

	"github.com/cashstratum/cashtop/v2/internal/poolindex"
	"github.com/cashstratum/cashtop/v2/internal/termcap"
)

// index is the pool index currently serving the App. A background open
// replaces the cache reader with the caught-up index once it is ready.
func (a *App) index() *poolindex.Index { return a.ixp.Load() }

// IndexInfo describes how the current index obtained its state.
func (a *App) IndexInfo() poolindex.Info { return a.index().Info() }

// CatchingUp reports whether a background catch-up is still running.
func (a *App) CatchingUp() bool { return a.catching.Load() }

// CaughtUp is closed when the background catch-up has ended; it is nil when
// Open did not start one.
func (a *App) CaughtUp() <-chan struct{} { return a.caughtUp }

// catchUp opens the index as the cache owner, which reads everything the
// cache is missing, and then takes it over from the cache reader. When
// another process owns the cache (an indexer is running) the reader stays:
// that process keeps the cache current.
func (a *App) catchUp(opt poolindex.Options) {
	defer close(a.caughtUp)
	defer a.catching.Store(false)
	w, err := openIndex(opt)
	switch {
	case errors.Is(err, poolindex.ErrLocked):
		a.cfg.Log.Printf("index: another process owns the cache; following it as a reader")
		return
	case err != nil:
		a.cfg.Log.Printf("index catch-up failed, staying on the cached state: %v", err)
		return
	}
	a.logOpen("catch-up", w)
	a.ixMu.Lock()
	if a.isClosed {
		a.ixMu.Unlock()
		if err := w.Close(); err != nil {
			a.cfg.Log.Printf("closing the index: %v", err)
		}
		return
	}
	old := a.ixp.Swap(w)
	a.ixMu.Unlock()
	old.Close()
}

// indexLoop keeps the current index up to date, moving to the caught-up
// index when a background catch-up hands it over.
func (a *App) indexLoop(ctx context.Context) {
	ready := a.caughtUp
	for {
		ix := a.index()
		c, cancel := context.WithCancel(ctx)
		done := make(chan struct{})
		go func() { ix.Run(c); close(done) }()
		select {
		case <-ctx.Done():
			cancel()
			<-done
			return
		case <-ready:
			ready = nil
			cancel()
			<-done
		}
	}
}

// logOpen records how an index obtained its state in the diagnostics log.
// An in-memory index has no cache whose state needs explaining.
func (a *App) logOpen(what string, ix *poolindex.Index) {
	if a.cfg.Memory {
		return
	}
	a.cfg.Log.Print(FormatInfo(what, ix.Info()))
}

// FormatInfo renders an index Info as one diagnostics line.
func FormatInfo(what string, in poolindex.Info) string {
	return fmt.Sprintf("index %s: mode=%s persistent=%t rescanned=%t reason=%q resumed=%q lines=%d bytes=%d duration=%s",
		what, in.Mode, in.Persistent, in.Rescanned, in.Reason, in.Resumed, in.Lines, in.Bytes, in.Duration.Round(1e6))
}

// indexStatus is the short line the dashboard shows while its data is not
// current: during a catch-up, how far the cached state is behind the live
// log; as a reader, that the cache owner has not saved a state yet.
func (a *App) indexStatus(v poolindex.View) string {
	sep := "·"
	if a.cfg.Caps.Glyphs == termcap.ASCII {
		sep = "-"
	}
	if a.catching.Load() {
		behind := int64(0)
		if st, err := os.Stat(a.logPath); err == nil {
			behind = st.Size()
			if fileInode(st) == v.Cursor.Inode && v.Cursor.Offset <= behind {
				behind -= v.Cursor.Offset
			}
		}
		if behind < 1<<20 {
			return "catching up"
		}
		return fmt.Sprintf("catching up %s %d MB behind", sep, behind>>20)
	}
	if v.Cursor.Inode == 0 && len(v.Blocks) == 0 {
		if in := a.index().Info(); in.Mode == poolindex.ModeReader {
			return "waiting for the indexer"
		}
	}
	return ""
}

func fileInode(st os.FileInfo) uint64 {
	if sys, ok := st.Sys().(*syscall.Stat_t); ok {
		return uint64(sys.Ino)
	}
	return 0
}
