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

package solvecheck

import (
	"context"
	"errors"
	"testing"

	"github.com/cashstratum/cashtop/v2/internal/noderpc"
	"github.com/cashstratum/cashtop/v2/internal/poolfmt"
	"github.com/cashstratum/cashtop/v2/internal/poolindex"
)

type fakeNode struct {
	hash     string
	hashErr  error
	cb       noderpc.BlockCoinbase
	cbErr    error
	gotCbFor string
}

func (n *fakeNode) GetBlockHash(ctx context.Context, height int64) (string, error) {
	return n.hash, n.hashErr
}

func (n *fakeNode) GetBlockCoinbase(ctx context.Context, hash string) (noderpc.BlockCoinbase, error) {
	n.gotCbFor = hash
	return n.cb, n.cbErr
}

type fakeStore struct {
	statuses  []string
	verified  []string
	statusErr error
	verifyErr error
}

func (s *fakeStore) SetSolveStatus(height int64, status string) error {
	s.statuses = append(s.statuses, status)
	return s.statusErr
}

func (s *fakeStore) VerifySolveHash(height int64, hash string) (bool, error) {
	s.verified = append(s.verified, hash)
	return true, s.verifyErr
}

func TestOwnerKnown(t *testing.T) {
	cases := []struct {
		o    Owner
		want bool
	}{
		{Owner{}, false},
		{Owner{PoolAddress: "a"}, true},
		{Owner{Sig: "/p/"}, true},
	}
	for _, c := range cases {
		if got := c.o.Known(); got != c.want {
			t.Errorf("%+v.Known() = %v, want %v", c.o, got, c.want)
		}
	}
}

func TestOwnerOwns(t *testing.T) {
	prop := Owner{PoolAddress: poolfmt.CanonicalAddress(feeNow)}
	sig := Owner{Sig: "/pool/"}
	cases := []struct {
		name string
		o    Owner
		cb   noderpc.BlockCoinbase
		want bool
	}{
		{"prop: vout1 matches", prop, coinbase("x", feeNow), true},
		{"prop: vout1 differs", prop, coinbase("x", feeOld), false},
		{"prop: single output", prop, noderpc.BlockCoinbase{Outputs: []noderpc.BlockOutput{{Address: feeNow}}}, false},
		{"prop: no outputs", prop, noderpc.BlockCoinbase{}, false},
		{"sig: tag present", sig, coinbase("/pool/", feeOld), true},
		{"sig: tag absent", sig, coinbase("/other/", feeOld), false},
		{"sig: script not hex", sig, noderpc.BlockCoinbase{ScriptSig: "zz"}, false},
		{"unknown owner", Owner{}, coinbase("/pool/", feeNow), false},
	}
	for _, c := range cases {
		if got := c.o.Owns(c.cb); got != c.want {
			t.Errorf("%s: Owns = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestLoadOwnerBadJSON(t *testing.T) {
	if LoadOwner(writeConf(t, `{not json`)).Known() {
		t.Fatal("an unparsable conf must decide nothing")
	}
}

func TestClassify(t *testing.T) {
	ours := coinbase("/pool/", feeOld)
	theirs := coinbase("/other/", feeOld)
	owner := Owner{Sig: "/pool/"}
	boom := errors.New("node down")

	cases := []struct {
		name     string
		owner    Owner
		node     *fakeNode
		want     Verdict
		wantHash string
	}{
		{"unknown owner skips node", Owner{}, &fakeNode{hash: "h", cb: ours}, Unknown, ""},
		{"hash error", owner, &fakeNode{hashErr: boom}, Unknown, ""},
		{"coinbase error", owner, &fakeNode{hash: "h", cbErr: boom}, Unknown, ""},
		{"ours", owner, &fakeNode{hash: "h1", cb: ours}, Ours, "h1"},
		{"not ours", owner, &fakeNode{hash: "h2", cb: theirs}, NotOurs, "h2"},
	}
	for _, c := range cases {
		v, hash, cb := Classify(context.Background(), c.node, c.owner, 100)
		if v != c.want || hash != c.wantHash {
			t.Errorf("%s: = (%v, %q), want (%v, %q)", c.name, v, hash, c.want, c.wantHash)
		}
		if (v == Ours || v == NotOurs) && cb.ScriptSig != c.node.cb.ScriptSig {
			t.Errorf("%s: coinbase not returned", c.name)
		}
		if v == Unknown && (cb.ScriptSig != "" || len(cb.Outputs) != 0) {
			t.Errorf("%s: unknown verdict returned a coinbase", c.name)
		}
	}
	// The coinbase is fetched for the hash the node reported.
	n := &fakeNode{hash: "tiphash", cb: ours}
	Classify(context.Background(), n, owner, 5)
	if n.gotCbFor != "tiphash" {
		t.Errorf("coinbase fetched for %q", n.gotCbFor)
	}
}

func TestSettle(t *testing.T) {
	owner := Owner{Sig: "/pool/"}
	ours := coinbase("/pool/", feeOld)
	theirs := coinbase("/other/", feeOld)
	boom := errors.New("store")

	cases := []struct {
		name         string
		node         *fakeNode
		st           *fakeStore
		tip          int64
		status       string
		wantV        Verdict
		wantStatuses []string
		wantVerified int
		wantErr      bool
	}{
		{"ours pending is accepted", &fakeNode{hash: "h", cb: ours}, &fakeStore{}, 100, "pending", Ours, []string{poolindex.StatusAccepted}, 1, false},
		{"ours already accepted only verifies", &fakeNode{hash: "h", cb: ours}, &fakeStore{}, 100, poolindex.StatusAccepted, Ours, nil, 1, false},
		{"ours verify error surfaces", &fakeNode{hash: "h", cb: ours}, &fakeStore{verifyErr: boom}, 100, poolindex.StatusAccepted, Ours, nil, 1, true},
		{"ours status error surfaces", &fakeNode{hash: "h", cb: ours}, &fakeStore{statusErr: boom}, 100, "pending", Ours, []string{poolindex.StatusAccepted}, 1, true},
		{"not ours past tip is orphaned", &fakeNode{hash: "h", cb: theirs}, &fakeStore{}, 101, "pending", NotOurs, []string{poolindex.StatusOrphaned}, 0, false},
		{"not ours orphan error surfaces", &fakeNode{hash: "h", cb: theirs}, &fakeStore{statusErr: boom}, 101, "pending", NotOurs, []string{poolindex.StatusOrphaned}, 0, true},
		{"not ours already orphaned untouched", &fakeNode{hash: "h", cb: theirs}, &fakeStore{}, 101, poolindex.StatusOrphaned, NotOurs, nil, 0, false},
		{"not ours at the tip untouched", &fakeNode{hash: "h", cb: theirs}, &fakeStore{}, 100, "pending", NotOurs, nil, 0, false},
		{"node error changes nothing", &fakeNode{hashErr: boom}, &fakeStore{}, 200, "pending", Unknown, nil, 0, false},
	}
	for _, c := range cases {
		v, hash, cb, err := Settle(context.Background(), c.st, c.node, owner, 100, c.tip, c.status)
		if v != c.wantV {
			t.Errorf("%s: verdict = %v, want %v", c.name, v, c.wantV)
		}
		if (err != nil) != c.wantErr {
			t.Errorf("%s: err = %v, wantErr %v", c.name, err, c.wantErr)
		}
		if len(c.st.statuses) != len(c.wantStatuses) {
			t.Errorf("%s: statuses = %v, want %v", c.name, c.st.statuses, c.wantStatuses)
		} else {
			for i := range c.wantStatuses {
				if c.st.statuses[i] != c.wantStatuses[i] {
					t.Errorf("%s: statuses = %v, want %v", c.name, c.st.statuses, c.wantStatuses)
				}
			}
		}
		if len(c.st.verified) != c.wantVerified || (c.wantVerified == 1 && c.st.verified[0] != hash) {
			t.Errorf("%s: verified = %v (hash %q)", c.name, c.st.verified, hash)
		}
		_ = cb
	}
}
