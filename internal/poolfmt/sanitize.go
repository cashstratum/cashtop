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

import "github.com/cashstratum/cashtop/v2/internal/textsafe"

// The pool's files carry strings that miners chose (worker names, user
// agents) and, in files written by older pools, may hold control bytes or
// terminal escapes. Every parser in this package hands its strings through
// textsafe.Clean so no consumer has to.

func cleanOpt(o *Opt[string]) {
	if o.OK {
		o.V = textsafe.Clean(o.V)
	}
}

func (r *RejectStats) clean() { cleanOpt(&r.LastReason) }

func (e *Event) clean() {
	for _, p := range []*string{
		&e.ClientID, &e.Address, &e.User, &e.Worker, &e.Name,
		&e.Hash, &e.Protocol, &e.Message, &e.Extra, &e.WStat.Name,
	} {
		*p = textsafe.Clean(*p)
	}
	cleanOpt(&e.Reason)
	e.Stats.Reject.clean()
	e.WStat.Reject.clean()
	cleanOpt(&e.WStat.LastDisconnectReason)
}

func (s *Share) clean() {
	for _, p := range []*string{
		&s.Enonce1, &s.Nonce2, &s.Nonce, &s.NTime, &s.Hash, &s.Error,
		&s.CreateDate, &s.CreateBy, &s.CreateCode, &s.CreateInet,
		&s.WorkerName, &s.UserName, &s.Address, &s.Agent, &s.VersionMask,
	} {
		*p = textsafe.Clean(*p)
	}
}

func (h *SolveHeader) clean() {
	for _, p := range []*string{
		&h.Preserved, &h.Source, &h.Hash, &h.ZMQHash, &h.Finder,
		&h.Outcome, &h.OutcomeDetail, &h.Window,
	} {
		*p = textsafe.Clean(*p)
	}
}

func (e *SolveIndexEntry) clean() {
	for _, p := range []*string{&e.Hash, &e.Outcome, &e.Finder, &e.ContextFile} {
		*p = textsafe.Clean(*p)
	}
}
