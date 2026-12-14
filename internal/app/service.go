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
	"io/fs"
	"sync"
	"time"

	"github.com/cashstratum/cashtop/v2/internal/poolindex"
	"github.com/cashstratum/cashtop/v2/internal/rotate"
)

// ServicePool is one pool the indexer service keeps warm.
type ServicePool struct {
	Name    string
	Root    string // pool root; the cache is keyed by it, as for the dashboard
	LogsDir string // logs folder; empty means <Root>/logs
	Conf    string // pool configuration; empty disables the node work
	LogPath string // live pool log; empty resolves it from Root and Conf

	Rotate   string // rotate.PolicyOff or rotate.PolicyDaily
	Compress string // rotate.CompressGzip or rotate.CompressNone
	KeepDays int    // delete rotated logs older than this; 0 never deletes
}

// ServiceOptions configures RunService.
type ServiceOptions struct {
	Pools []ServicePool
	// Once syncs every pool, runs one maintenance pass and returns.
	Once bool
	// Logf receives one line per event, without a trailing newline.
	Logf func(format string, args ...any)

	Poll  time.Duration // log poll interval; default 1 s
	Every time.Duration // rotation, compression and node pass interval; default 1 min

	// Rotation seams; zero values use the rotate package defaults.
	ReopenWait    time.Duration
	LogrotateDirs []string
	Now           func() time.Time

	NoNode bool
}

// ErrNothingIndexed is returned by RunService when no pool could be opened.
var ErrNothingIndexed = errors.New("no pool could be indexed")

// servicePool is the running state of one pool.
type servicePool struct {
	p      ServicePool
	a      *App
	o      *ServiceOptions
	rotOff bool   // rotation refused for good (another rotator covers the log)
	last   string // last warning, so a repeating failure is logged once
}

// RunService opens every pool as the cache owner and keeps it current until
// ctx ends: the log is followed, the node work that needs the cache owner
// runs (rewards, orphan checks), and pools with daily rotation have their
// log rotated, compressed and pruned. A pool whose cache another process
// owns is skipped; RunService fails only when no pool could be opened.
// When ctx ends every cache is flushed before it returns.
func RunService(ctx context.Context, o ServiceOptions) error {
	if o.Poll <= 0 {
		o.Poll = time.Second
	}
	if o.Every <= 0 {
		o.Every = time.Minute
	}
	if o.Logf == nil {
		o.Logf = func(string, ...any) {}
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	var pools []*servicePool
	for _, p := range o.Pools {
		a, err := Open(Config{Root: p.Root, LogsDir: p.LogsDir, Conf: p.Conf, LogPath: p.LogPath, Mode: poolindex.ModeWriter,
			Headless: true, NoNode: o.NoNode, Poll: o.Poll, Now: o.Now})
		if errors.Is(err, poolindex.ErrLocked) {
			o.Logf("pool=%s another indexer is running for %s; skipping it", p.Name, p.Name)
			continue
		}
		if err != nil {
			o.Logf("pool=%s cannot open the index: %v", p.Name, err)
			continue
		}
		o.Logf("pool=%s log=%s %s", p.Name, a.logPath, FormatInfo("open", a.IndexInfo()))
		pools = append(pools, &servicePool{p: p, a: a, o: &o})
	}
	if len(pools) == 0 {
		return ErrNothingIndexed
	}
	defer func() {
		for _, sp := range pools {
			if err := sp.a.Close(); err != nil {
				o.Logf("pool=%s closing the index: %v", sp.p.Name, err)
			}
		}
	}()
	if o.Once {
		for _, sp := range pools {
			sp.maintain()
			sp.a.Maintain(ctx)
		}
		return nil
	}
	var wg sync.WaitGroup
	for _, sp := range pools {
		wg.Go(func() { sp.run(ctx) })
	}
	wg.Wait()
	o.Logf("stopping: caches flushed")
	return nil
}

// run follows one pool until ctx ends.
func (sp *servicePool) run(ctx context.Context) {
	var wg sync.WaitGroup
	defer wg.Wait()
	wg.Go(func() { sp.a.index().Run(ctx) })
	t := time.NewTicker(sp.o.Every)
	defer t.Stop()
	for {
		sp.maintain()
		sp.a.Maintain(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (sp *servicePool) rotateConfig() rotate.Config {
	return rotate.Config{Path: sp.a.logPath, Policy: sp.p.Rotate, Compress: sp.p.Compress, KeepDays: sp.p.KeepDays,
		LogrotateDirs: sp.o.LogrotateDirs, ReopenWait: sp.o.ReopenWait, Now: sp.o.Now}
}

// warn logs a failure once until a different one, or a success, happens.
func (sp *servicePool) warn(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	if msg == sp.last {
		return
	}
	sp.last = msg
	sp.o.Logf("pool=%s %s", sp.p.Name, msg)
}

// maintain runs one rotation, compression and pruning pass.
func (sp *servicePool) maintain() {
	c := sp.rotateConfig()
	name := sp.p.Name
	if c.Policy == rotate.PolicyDaily && !sp.rotOff {
		due, _, err := rotate.Due(c)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			// Renamed, and the pool has not written its new log yet.
		case err != nil:
			sp.warn("rotation check failed: %v", err)
		case due:
			sp.rotateNow(c)
		}
	}
	if c.Policy == rotate.PolicyDaily {
		done, err := rotate.CompressReady(c)
		for _, n := range done {
			sp.o.Logf("pool=%s compressed %s", name, n)
		}
		if err != nil {
			sp.warn("compression failed: %v", err)
		}
	}
	if c.KeepDays > 0 {
		gone, err := rotate.Prune(c)
		for _, n := range gone {
			sp.o.Logf("pool=%s deleted %s (older than %d days)", name, n, c.KeepDays)
		}
		if err != nil {
			sp.warn("pruning failed: %v", err)
		}
	}
}

// rotateNow renames the live log once the index has read all of it, so the
// rotated file is never one the index still has to come back to.
func (sp *servicePool) rotateNow(c rotate.Config) {
	if err := sp.a.index().Sync(); err != nil {
		sp.warn("not rotating: the index could not catch up with the log: %v", err)
		return
	}
	res, err := rotate.Rotate(c)
	switch {
	case errors.Is(err, rotate.ErrForeignRotator):
		sp.rotOff = true
		sp.o.Logf("pool=%s rotation disabled: %v", sp.p.Name, err)
	case errors.Is(err, rotate.ErrNotDue):
	case err != nil:
		sp.warn("rotation failed: %v", err)
	default:
		sp.last = ""
		sp.o.Logf("pool=%s rotated %s to %s", sp.p.Name, c.Path, res.Rotated)
	}
}
