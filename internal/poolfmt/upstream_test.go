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
	"strings"
	"testing"
)

func TestUpstreamAuthorised(t *testing.T) {
	e := ParseBody("Authorised client 17 192.0.2.7 worker u.rig as user u")
	if e.Kind != KindAuthorised || e.ClientID != "17" || e.Worker != "u.rig" || e.User != "u" {
		t.Fatalf("%+v", e)
	}
	if e.AuthDiff.OK || e.Diff != 0 {
		t.Errorf("missing diff must stay unknown: %+v", e)
	}
	e = ParseBody("Authorised client 17 192.0.2.7 worker u.rig as user u with diff 5000")
	if !e.AuthDiff.OK || e.AuthDiff.V != 5000 || e.Diff != 5000 {
		t.Errorf("%+v", e)
	}
}

func TestUpstreamZMQ(t *testing.T) {
	h := strings.Repeat("ab", 32)
	e := ParseBody("ZMQ block hash " + h)
	if e.Kind != KindZMQBlock || e.Hash != h || e.Endpoint.OK {
		t.Fatalf("%+v", e)
	}
	e = ParseBody("ZMQ block hash " + h + " from endpoint 2")
	if !e.Endpoint.OK || e.Endpoint.V != 2 || e.Count != 2 {
		t.Errorf("%+v", e)
	}
}
