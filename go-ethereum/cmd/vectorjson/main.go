// Copyright 2026 The go-ethereum Authors
// This file is part of the go-ethereum library.
//
// The go-ethereum library is free software: you can redistribute it and/or modify
// it under the terms of the GNU Lesser General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// The go-ethereum library is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
// GNU Lesser General Public License for more details.
//
// You should have received a copy of the GNU Lesser General Public License
// along with the go-ethereum library. If not, see <http://www.gnu.org/licenses/>.

// vectorjson is the Phase 2 shared-vector tool: for every replayable vector
// in evidence/golden-vectors.json it decodes the recorded raw tx, rebuilds
// the canonical eth_getTransactionByHash JSON view (pending context, so the
// output is block-independent), verifies the decoded hash against the
// recorded txHash, and pins the JSON + its sha256 into the vector file so
// every client in the matrix can diff its RPC output byte-for-byte.
//
// Usage: go run ./cmd/vectorjson -vectors ../../evidence/golden-vectors.json
package main

import (
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"math/big"
	"os"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/internal/ethapi"
	"github.com/ethereum/go-ethereum/params"
)

type vectorFile struct {
	Meta    map[string]interface{}   `json:"meta"`
	Vectors []map[string]interface{} `json:"vectors"`
}

func main() {
	path := flag.String("vectors", "", "path to golden-vectors.json (modified in place; .bak written alongside)")
	flag.Parse()
	if *path == "" {
		fmt.Fprintln(os.Stderr, "-vectors is required")
		os.Exit(1)
	}

	data, err := os.ReadFile(*path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "read:", err)
		os.Exit(1)
	}
	var vf vectorFile
	if err := json.Unmarshal(data, &vf); err != nil {
		fmt.Fprintln(os.Stderr, "parse:", err)
		os.Exit(1)
	}

	updated := 0
	for i, v := range vf.Vectors {
		rawHex, _ := v["rawTx"].(string)
		if rawHex == "" {
			continue // negative vectors without their own raw tx
		}
		wantHash, _ := v["txHash"].(string)
		var chainID int64
		if ch, ok := v["chain"].(map[string]interface{}); ok {
			if f, ok := ch["chainId"].(float64); ok {
				chainID = int64(f)
			}
		}

		var tx types.Transaction
		if err := tx.UnmarshalBinary(common.FromHex(rawHex)); err != nil {
			fmt.Fprintf(os.Stderr, "vector %s: decode raw tx: %v\n", v["id"], err)
			os.Exit(1)
		}
		if wantHash != "" && tx.Hash().Hex() != wantHash {
			fmt.Fprintf(os.Stderr, "vector %s: hash mismatch: decoded %s, file says %s\n", v["id"], tx.Hash().Hex(), wantHash)
			os.Exit(1)
		}

		config := &params.ChainConfig{
			ChainID:     big.NewInt(chainID),
			LondonBlock: big.NewInt(0),
			BogotaBlock: big.NewInt(0),
		}
		view := ethapi.NewRPCTransactionView(&tx, config)
		raw, err := json.Marshal(view)
		if err != nil {
			fmt.Fprintf(os.Stderr, "vector %s: marshal view: %v\n", v["id"], err)
			os.Exit(1)
		}
		sum := sha256.Sum256(raw)
		v["canonicalJson"] = json.RawMessage(raw)
		v["canonicalJsonSha256"] = fmt.Sprintf("0x%x", sum)
		vf.Vectors[i] = v
		updated++
		fmt.Printf("%s: tx %s canonical sha256 %x\n", v["id"], tx.Hash().Hex(), sum)
	}

	if vf.Meta == nil {
		vf.Meta = map[string]interface{}{}
	}
	vf.Meta["canonicalJsonSerialization"] = "Go encoding/json compact marshal of the internal/ethapi.RPCTransaction pending view (NewRPCTransactionView: zero block context, no base fee) as built by cmd/vectorjson; sha256 over the exact UTF-8 bytes. Cross-client conformance: reproduce the same object; byte-for-byte diff target is the reference bytes."

	out, err := json.MarshalIndent(vf, "", " ")
	if err != nil {
		fmt.Fprintln(os.Stderr, "marshal out:", err)
		os.Exit(1)
	}
	if err := os.WriteFile(*path+".bak", data, 0644); err != nil {
		fmt.Fprintln(os.Stderr, "backup:", err)
		os.Exit(1)
	}
	if err := os.WriteFile(*path, out, 0644); err != nil {
		fmt.Fprintln(os.Stderr, "write:", err)
		os.Exit(1)
	}
	fmt.Printf("updated %d vectors in %s (backup at %s.bak)\n", updated, *path, *path)
}
