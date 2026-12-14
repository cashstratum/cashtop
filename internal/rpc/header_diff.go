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

import "context"

// HeaderDiff is getblockheader with the difficulty and parent link.
type HeaderDiff struct {
	Hash         string  `json:"hash"`
	Height       int64   `json:"height"`
	Time         int64   `json:"time"`
	Difficulty   float64 `json:"difficulty"`
	PreviousHash string  `json:"previousblockhash"`
}

// BlockHeaderDiff fetches a block header including its difficulty.
func (c *Client) BlockHeaderDiff(ctx context.Context, hash string) (HeaderDiff, error) {
	var v HeaderDiff
	err := c.into(ctx, &v, "getblockheader", hash)
	return v, err
}
