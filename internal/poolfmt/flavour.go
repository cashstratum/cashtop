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
	"path/filepath"
	"strings"
)

// Flavour is the daemon family that wrote the files being read.
type Flavour int

const (
	// FlavourUnknown means no decisive evidence has been seen yet. Callers
	// treat it like CashStratum: show everything.
	FlavourUnknown Flavour = iota
	// FlavourCashStratum is a CashStratum daemon.
	FlavourCashStratum
	// FlavourCKPool is upstream CKPool, which lacks several CashStratum
	// products (reject analytics, luck, connect history, difficulty events).
	FlavourCKPool
)

func (f Flavour) String() string {
	switch f {
	case FlavourCashStratum:
		return "CashStratum"
	case FlavourCKPool:
		return "CKPool"
	}
	return "unknown"
}

// FlavourDetector accumulates evidence about the daemon flavour from what the
// caller reads. CashStratum is a superset of CKPool, so a single CashStratum-
// only observation is final; CKPool is concluded from the absence-forms that
// CashStratum never writes. The zero value is ready to use and is not safe
// for concurrent use.
type FlavourDetector struct {
	cashstratum bool // saw something only CashStratum produces
	ckpool      bool // saw something CashStratum never produces, or a ckpool name
}

// ObserveLogName feeds the pool log's file name or the process name of the
// "<name> stratifier starting" line. The stock CKPool name is a hint only: a
// CashStratum observation always overrides it.
func (d *FlavourDetector) ObserveLogName(name string) {
	name = strings.TrimSuffix(filepath.Base(name), ".log")
	switch strings.ToLower(name) {
	case "ckpool":
		d.ckpool = true
	case "cashstratum":
		d.cashstratum = true
	}
}

// ObserveEvent feeds one parsed log line.
func (d *FlavourDetector) ObserveEvent(ev Event) {
	switch ev.Kind {
	case KindPoolStart:
		d.ObserveLogName(ev.Extra)
	case KindAuthorised:
		if ev.AuthDiff.OK {
			d.cashstratum = true // upstream's Authorised line has no difficulty
		} else {
			d.ckpool = true
		}
	case KindZMQBlock:
		if ev.Endpoint.OK {
			d.cashstratum = true
		} else {
			d.ckpool = true
		}
	case KindRentalDetected, KindPatternDiff, KindPasswordDiff:
		d.cashstratum = true
	case KindPool:
		d.ObservePool(ev.Pool)
	case KindUser:
		d.ObserveUser(ev.Stats)
	case KindWorker:
		d.ObserveWorker(ev.WStat)
	}
}

// ObservePool feeds a pool status object; luck is CashStratum-only.
func (d *FlavourDetector) ObservePool(p PoolStatus) {
	if p.Luck > 0 {
		d.cashstratum = true
	}
}

// ObserveUser feeds a user statistics object.
func (d *FlavourDetector) ObserveUser(u UserStats) {
	if u.Reject.Present || u.RoundShares.OK || u.Luck.OK {
		d.cashstratum = true
	}
}

// ObserveWorker feeds a worker statistics object.
func (d *FlavourDetector) ObserveWorker(w WorkerStats) {
	if w.Reject.Present || w.Connects.OK || w.Disconnects.OK || w.LastDisconnect.OK {
		d.cashstratum = true
	}
}

// Flavour reports the current conclusion.
func (d *FlavourDetector) Flavour() Flavour {
	switch {
	case d.cashstratum:
		return FlavourCashStratum
	case d.ckpool:
		return FlavourCKPool
	}
	return FlavourUnknown
}
