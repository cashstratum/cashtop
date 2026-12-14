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

package noderpc

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/cashstratum/cashtop/v2/internal/ckconf"
)

// reply starts a server that answers every request with body and records the
// last request's decoded envelope.
func reply(t *testing.T, body string) (*Client, *map[string]any) {
	t.Helper()
	var last map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &last)
		io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return New(&ckconf.BtcdEndpoint{URL: srv.URL, Auth: "u", Pass: "p"}), &last
}

func TestRPCURL(t *testing.T) {
	if got := rpcURL("127.0.0.1:8332"); got != "http://127.0.0.1:8332" {
		t.Errorf("bare host = %q", got)
	}
	if got := rpcURL("https://node:8332"); got != "https://node:8332" {
		t.Errorf("scheme kept = %q", got)
	}
}

func TestNewWithOptions(t *testing.T) {
	c := NewWithOptions(nil, 5*time.Second, "myid")
	if c.timeout != 5*time.Second || c.requestID != "myid" || c.http.Timeout != 5*time.Second {
		t.Fatalf("client = %+v", c)
	}
	c = New(nil)
	if c.timeout != DefaultTimeout || c.requestID != DefaultRequestID {
		t.Fatalf("defaults = %+v", c)
	}
}

func TestCallErrors(t *testing.T) {
	ctx := context.Background()

	t.Run("unmarshalable params", func(t *testing.T) {
		c, _ := reply(t, `{"result":1}`)
		if _, err := c.Call(ctx, "m", []any{make(chan int)}); err == nil {
			t.Fatal("want marshal error")
		}
	})
	t.Run("bad url", func(t *testing.T) {
		c := New(&ckconf.BtcdEndpoint{URL: "http://[::1"})
		if _, err := c.Call(ctx, "m", nil); err == nil {
			t.Fatal("want request build error")
		}
	})
	t.Run("truncated body", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Length", "100")
			io.WriteString(w, `{"res`)
		}))
		defer srv.Close()
		c := New(&ckconf.BtcdEndpoint{URL: srv.URL})
		if _, err := c.Call(ctx, "m", nil); err == nil {
			t.Fatal("want read error")
		}
	})
	t.Run("non-200 with valid body", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			io.WriteString(w, `{"result":1}`)
		}))
		defer srv.Close()
		c := New(&ckconf.BtcdEndpoint{URL: srv.URL, Auth: "secretuser", Pass: "secretpass"})
		_, err := c.Call(ctx, "m", nil)
		if err == nil || !strings.Contains(err.Error(), "HTTP 401") {
			t.Fatalf("err = %v", err)
		}
		if strings.Contains(err.Error(), "secret") {
			t.Fatalf("credentials leaked into error: %v", err)
		}
	})
	t.Run("malformed json", func(t *testing.T) {
		c, _ := reply(t, `not json`)
		if _, err := c.Call(ctx, "m", nil); err == nil {
			t.Fatal("want decode error")
		}
	})
	t.Run("rpc error object", func(t *testing.T) {
		c, _ := reply(t, `{"result":null,"error":{"code":-8,"message":"bad"}}`)
		if _, err := c.Call(ctx, "m", nil); err == nil || !strings.Contains(err.Error(), "bad") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("missing result", func(t *testing.T) {
		c, _ := reply(t, `{"error":null}`)
		if _, err := c.Call(ctx, "m", nil); err == nil {
			t.Fatal("want no-result error")
		}
	})
	t.Run("cancelled context", func(t *testing.T) {
		c, _ := reply(t, `{"result":1}`)
		cctx, cancel := context.WithCancel(ctx)
		cancel()
		if _, err := c.Call(cctx, "m", nil); err == nil {
			t.Fatal("want context error")
		}
	})
	t.Run("deadline", func(t *testing.T) {
		release := make(chan struct{})
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			io.Copy(io.Discard, r.Body)
			select {
			case <-release:
			case <-r.Context().Done():
			}
		}))
		defer srv.Close()
		defer close(release)
		c := NewWithOptions(&ckconf.BtcdEndpoint{URL: srv.URL}, 50*time.Millisecond, "x")
		if _, err := c.Call(ctx, "m", nil); err == nil {
			t.Fatal("want timeout")
		}
	})
}

func TestGetBlockHeader_BadResult(t *testing.T) {
	c, _ := reply(t, `{"result":"notanobject"}`)
	if _, ok, err := c.GetBlockHeader(context.Background(), "h"); ok || err == nil {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
}

func TestParseGetBlockHeaderResponse_BadResult(t *testing.T) {
	if _, err := parseGetBlockHeaderResponse([]byte(`{"result":"x"}`)); err == nil {
		t.Fatal("want unmarshal error")
	}
}

func TestGetBlockTemplateValue(t *testing.T) {
	ctx := context.Background()
	c, last := reply(t, `{"result":{"coinbasevalue":312500000}}`)
	v, err := c.GetBlockTemplateValue(ctx)
	if err != nil || v != 312500000 {
		t.Fatalf("= %d, %v", v, err)
	}
	if (*last)["method"] != "getblocktemplate" {
		t.Fatalf("method = %v", (*last)["method"])
	}
	c, _ = reply(t, `{"result":{}}`)
	if _, err := c.GetBlockTemplateValue(ctx); err == nil {
		t.Fatal("missing coinbasevalue accepted")
	}
	c, _ = reply(t, `{"result":"x"}`)
	if _, err := c.GetBlockTemplateValue(ctx); err == nil {
		t.Fatal("non-object template accepted")
	}
	c, _ = reply(t, `{"error":{"code":-1}}`)
	if _, err := c.GetBlockTemplateValue(ctx); err == nil {
		t.Fatal("rpc error accepted")
	}
}

func TestScalarGetters(t *testing.T) {
	ctx := context.Background()

	c, last := reply(t, `{"result":968432}`)
	if n, err := c.GetBlockCount(ctx); err != nil || n != 968432 {
		t.Fatalf("GetBlockCount = %d, %v", n, err)
	}
	if (*last)["method"] != "getblockcount" {
		t.Fatalf("method = %v", (*last)["method"])
	}
	c, _ = reply(t, `{"result":"x"}`)
	if _, err := c.GetBlockCount(ctx); err == nil {
		t.Fatal("GetBlockCount accepted a string")
	}
	c, _ = reply(t, `{"error":{"code":-1}}`)
	if _, err := c.GetBlockCount(ctx); err == nil {
		t.Fatal("GetBlockCount accepted an rpc error")
	}

	c, _ = reply(t, `{"result":123456.5}`)
	if d, err := c.GetDifficulty(ctx); err != nil || d != 123456.5 {
		t.Fatalf("GetDifficulty = %v, %v", d, err)
	}
	c, _ = reply(t, `{"result":"x"}`)
	if _, err := c.GetDifficulty(ctx); err == nil {
		t.Fatal("GetDifficulty accepted a string")
	}
	c, _ = reply(t, `{"error":{"code":-1}}`)
	if _, err := c.GetDifficulty(ctx); err == nil {
		t.Fatal("GetDifficulty accepted an rpc error")
	}

	c, last = reply(t, `{"result":"00ab"}`)
	if h, err := c.GetBlockHash(ctx, 42); err != nil || h != "00ab" {
		t.Fatalf("GetBlockHash = %q, %v", h, err)
	}
	if p, _ := (*last)["params"].([]any); len(p) != 1 || p[0] != float64(42) {
		t.Fatalf("params = %v", (*last)["params"])
	}
	c, _ = reply(t, `{"result":5}`)
	if _, err := c.GetBlockHash(ctx, 1); err == nil {
		t.Fatal("GetBlockHash accepted a number")
	}
	c, _ = reply(t, `{"error":{"code":-1}}`)
	if _, err := c.GetBlockHash(ctx, 1); err == nil {
		t.Fatal("GetBlockHash accepted an rpc error")
	}
}

func TestGetBlockCoinbase(t *testing.T) {
	ctx := context.Background()
	body := `{"result":{"tx":[{"vin":[{"coinbase":"03aabb"}],"vout":[
		{"value":3.125,"n":0,"scriptPubKey":{"address":"bitcoincash:qaaa"}}]}]}}`
	c, last := reply(t, body)
	cb, err := c.GetBlockCoinbase(ctx, "hash1")
	if err != nil {
		t.Fatal(err)
	}
	if cb.ScriptSig != "03aabb" || len(cb.Outputs) != 1 || cb.Outputs[0].Sats != 312500000 {
		t.Fatalf("coinbase = %+v", cb)
	}
	if p, _ := (*last)["params"].([]any); len(p) != 2 || p[0] != "hash1" || p[1] != float64(2) {
		t.Fatalf("params = %v", (*last)["params"])
	}
	c, _ = reply(t, `{"error":{"code":-5}}`)
	if _, err := c.GetBlockCoinbase(ctx, "h"); err == nil {
		t.Fatal("rpc error accepted")
	}
}

func TestParseBlockCoinbase_Errors(t *testing.T) {
	for name, raw := range map[string]string{
		"not json":         `{`,
		"bad value":        `{"tx":[{"vout":[{"value":1.000000001,"n":0}]}]}`,
		"non-numeric":      `{"tx":[{"vout":[{"value":"x","n":0}]}]}`,
		"wrong tx type":    `{"tx":"x"}`,
		"truncated number": `{"tx":[{"vout":[{"value":1e,"n":0}]}]}`,
	} {
		if _, err := parseBlockCoinbase([]byte(raw)); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	// A coinbase with no inputs leaves the script empty.
	cb, err := parseBlockCoinbase([]byte(`{"tx":[{"vin":[],"vout":[]}]}`))
	if err != nil || cb.ScriptSig != "" || len(cb.Outputs) != 0 {
		t.Fatalf("= %+v, %v", cb, err)
	}
}

func TestCoinToSats_BadInput(t *testing.T) {
	if _, err := coinToSats("abc"); err == nil {
		t.Fatal("garbage accepted")
	}
}
