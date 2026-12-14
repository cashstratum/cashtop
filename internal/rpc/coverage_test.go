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

package rpc

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cashstratum/cashtop/v2/internal/ckconf"
)

func TestAllowedEveryMethod(t *testing.T) {
	for m := range allowed {
		if !Allowed(m) {
			t.Errorf("%s should be allowed", m)
		}
	}
	for _, m := range []string{"", "getblocktemplate", "stop", "sendrawtransaction", "GETBLOCK", "getblock "} {
		if Allowed(m) {
			t.Errorf("%q must be denied", m)
		}
	}
	if len(allowed) != 11 {
		t.Errorf("allowlist size changed: %d", len(allowed))
	}
}

func TestBlockHeaderDiffAndGetBlockHash(t *testing.T) {
	c, _ := server(t, map[string]string{
		"getblockheader": `{"hash":"hh","height":7,"time":99,"difficulty":3.5,"previousblockhash":"pp"}`,
		"getblockhash":   `"hh"`,
	})
	ctx := context.Background()
	h, err := c.BlockHeaderDiff(ctx, "hh")
	if err != nil || h.Height != 7 || h.Difficulty != 3.5 || h.PreviousHash != "pp" || h.Time != 99 {
		t.Fatalf("header diff %+v %v", h, err)
	}
	if v, err := c.GetBlockHash(ctx, 7); err != nil || v != "hh" {
		t.Fatalf("GetBlockHash %q %v", v, err)
	}
	bad, _ := server(t, nil)
	if _, err := bad.BlockHeaderDiff(ctx, "hh"); err == nil {
		t.Fatal("want error")
	}
}

func TestEveryHelperPropagatesRPCError(t *testing.T) {
	c, _ := server(t, nil)
	ctx := context.Background()
	checks := map[string]func() error{
		"chain":     func() error { _, e := c.ChainInfo(ctx); return e },
		"mining":    func() error { _, e := c.MiningInfo(ctx); return e },
		"mempool":   func() error { _, e := c.MempoolInfo(ctx); return e },
		"nhps":      func() error { _, e := c.NetworkHashPS(ctx, 1); return e },
		"best":      func() error { _, e := c.BestBlockHash(ctx); return e },
		"hash":      func() error { _, e := c.BlockHash(ctx, 1); return e },
		"header":    func() error { _, e := c.BlockHeader(ctx, "h"); return e },
		"reward":    func() error { _, e := c.BlockReward(ctx, "h"); return e },
		"template":  func() error { _, e := c.TemplateCoinbaseValue(ctx); return e },
		"orphan":    func() error { _, e := c.IsOrphaned(ctx, 1, "h"); return e },
		"getcb":     func() error { _, e := c.GetBlockCoinbase(ctx, "h"); return e },
		"latency":   func() error { _, e := c.Latency(ctx); return e },
		"coinbase":  func() error { _, e := c.BlockCoinbase(ctx, "h"); return e },
		"getHash":   func() error { _, e := c.GetBlockHash(ctx, 1); return e },
		"hdrdiffer": func() error { _, e := c.BlockHeaderDiff(ctx, "h"); return e },
	}
	for name, f := range checks {
		if f() == nil {
			t.Errorf("%s: want error", name)
		}
	}
}

func TestDecodeErrors(t *testing.T) {
	c, _ := server(t, map[string]string{
		"getblockhash":     `12`,
		"getblocktemplate": `"text"`,
	})
	_, err := c.BlockHash(context.Background(), 1)
	if err == nil || !strings.Contains(err.Error(), "decode getblockhash") {
		t.Fatalf("decode err: %v", err)
	}
	if _, err := c.TemplateCoinbaseValue(context.Background()); err == nil || !strings.Contains(err.Error(), "decode getblocktemplate") {
		t.Fatalf("template decode err: %v", err)
	}
}

func TestRedactStripsSecretsFromErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"result":null,"error":{"code":-1,"message":"bad s3cretpass here"}}`)
	}))
	defer srv.Close()
	c := New(&ckconf.BtcdEndpoint{URL: srv.URL, Auth: "rpcuser-xyz", Pass: "s3cretpass"})
	ctx := context.Background()
	for name, f := range map[string]func() error{
		"call":     func() error { _, e := c.BestBlockHash(ctx); return e },
		"template": func() error { _, e := c.TemplateCoinbaseValue(ctx); return e },
		"coinbase": func() error { _, e := c.GetBlockCoinbase(ctx, "h"); return e },
	} {
		err := f()
		if err == nil || strings.Contains(err.Error(), "s3cretpass") || !strings.Contains(err.Error(), "***") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if c.redact(nil) != nil {
		t.Error("redact(nil)")
	}
	if got := c.GoString(); got != c.String() {
		t.Errorf("GoString %q", got)
	}
}

func TestNewNilEndpoint(t *testing.T) {
	c := New(nil)
	if len(c.secret) != 0 {
		t.Fatal("no secrets for nil endpoint")
	}
	if _, err := c.BestBlockHash(context.Background()); err == nil {
		t.Fatal("nil endpoint must fail")
	}
}

func TestBlockRewardEdgeCases(t *testing.T) {
	ctx := context.Background()
	empty, _ := server(t, map[string]string{"getblock": `{"tx":[]}`})
	if _, err := empty.BlockReward(ctx, "h"); err == nil || !strings.Contains(err.Error(), "no transactions") {
		t.Fatalf("empty block: %v", err)
	}
	noTx, _ := server(t, map[string]string{"getblock": `{"tx":["cb"]}`})
	if _, err := noTx.BlockReward(ctx, "h"); err == nil {
		t.Fatal("missing coinbase tx must fail")
	}
	huge, _ := server(t, map[string]string{
		"getblock":          `{"tx":["cb"]}`,
		"getrawtransaction": `{"vout":[{"value":1e999}]}`,
	})
	if _, err := huge.BlockReward(ctx, "h"); err == nil || !strings.Contains(err.Error(), "coinbase value") {
		t.Fatalf("bad value: %v", err)
	}
}

func TestTemplateCoinbaseValueUnusable(t *testing.T) {
	for _, body := range []string{`{"coinbasevalue":0}`, `{"coinbasevalue":1.5}`, `{"coinbasevalue":-4}`} {
		c, _ := server(t, map[string]string{"getblocktemplate": body})
		if _, err := c.TemplateCoinbaseValue(context.Background()); err == nil {
			t.Errorf("%s: want error", body)
		}
	}
}

func TestIsOrphanedErrorsAndMatch(t *testing.T) {
	ctx := context.Background()
	hdrErr, _ := server(t, nil)
	if _, err := hdrErr.IsOrphaned(ctx, 5, "aa"); err == nil {
		t.Fatal("header error must propagate")
	}
	hashErr, _ := server(t, map[string]string{"getblockheader": `{"confirmations":2}`})
	if _, err := hashErr.IsOrphaned(ctx, 5, "aa"); err == nil {
		t.Fatal("getblockhash error must propagate")
	}
	ok, _ := server(t, map[string]string{"getblockheader": `{"confirmations":2}`, "getblockhash": `"aa"`})
	if o, err := ok.IsOrphaned(ctx, 5, "aa"); err != nil || o {
		t.Fatalf("on best chain: %v %v", o, err)
	}
}

func TestBlockCoinbaseEdgeCases(t *testing.T) {
	ctx := context.Background()
	noTx, _ := server(t, map[string]string{"getblock": `{"tx":["cb"]}`})
	if _, err := noTx.BlockCoinbase(ctx, "h"); err == nil {
		t.Fatal("missing coinbase tx must fail")
	}
	c, _ := server(t, map[string]string{
		"getblock":          `{"height":3,"tx":["cb"]}`,
		"getrawtransaction": `{"vin":[]}`,
	})
	got, err := c.BlockCoinbase(ctx, "requested")
	if err != nil || got.Hash != "requested" || got.ScriptHex != "" || got.Height != 3 {
		t.Fatalf("fallbacks: %+v %v", got, err)
	}
}

func TestGetBlockCoinbaseSuccess(t *testing.T) {
	c, _ := server(t, map[string]string{
		"getblock": `{"tx":[{"vin":[{"coinbase":"03aa"}],"vout":[{"value":3.125,"n":0,"scriptPubKey":{"address":"bitcoincash:qq"}}]}]}`,
	})
	cb, err := c.GetBlockCoinbase(context.Background(), "h")
	if err != nil || cb.ScriptSig != "03aa" {
		t.Fatalf("coinbase %+v %v", cb, err)
	}
}

func TestLatencyAndDisallowedMessage(t *testing.T) {
	c, _ := server(t, map[string]string{"getbestblockhash": `"aa"`})
	if d, err := c.Latency(context.Background()); err != nil || d < 0 {
		t.Fatalf("latency %v %v", d, err)
	}
	_, err := c.Call(context.Background(), "stop")
	if err == nil || !strings.Contains(err.Error(), "not permitted") {
		t.Fatalf("deny message: %v", err)
	}
}
