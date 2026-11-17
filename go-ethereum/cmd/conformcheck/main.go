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

// conformcheck is the Phase 2 cross-client conformance checker: an
// independent EIP-8141/EIP-8250 implementation written from the wire spec
// (hand-rolled RLP, no go-ethereum rlp/types imports for the decode path).
// For every replayable vector in evidence/golden-vectors.json it:
//
//  1. decodes the raw type-0x06 tx with the independent decoder,
//  2. re-encodes it canonically and requires byte-identity with the payload
//     (structural agreement with the reference encoder),
//  3. independently computes keccak256(0x06 || payload) and requires equality
//     with the recorded txHash,
//  4. runs spec receipt-semantics rules on the vector's expected outcomes
//     (frame statuses, skipped-frame zero gas, payer shape, keyed-nonce
//     sentinel rules),
//  5. for vectors mined on hegota-20118, fetches the live receipt over RPC
//     and compares block-anchored fields (status, gasUsed, frameReceipts,
//     payer) — accepted only at depth >= 24 confirmations.
//
// Any delta is a spec-clarification candidate for the EIP-8141 draft pin,
// not something to patch around silently.
//
// Usage: go run ./cmd/conformcheck -vectors ../../evidence/golden-vectors.json -rpc http://127.0.0.1:8711
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"os"
	"strings"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

// ---------------------------------------------------------------------------
// Minimal independent RLP (ERC-2718 payload level; canonical encoding rules).
// ---------------------------------------------------------------------------

type rlpItem struct {
	str   []byte   // non-nil for string
	list  []*rlpItem
	isList bool
}

func rlpDecode(b []byte) (*rlpItem, error) {
	it, n, err := rlpDecodeAt(b)
	if err != nil {
		return nil, err
	}
	if n != len(b) {
		return nil, fmt.Errorf("trailing %d bytes after RLP value", len(b)-n)
	}
	return it, nil
}

func rlpDecodeAt(b []byte) (*rlpItem, int, error) {
	if len(b) == 0 {
		return nil, 0, io.ErrUnexpectedEOF
	}
	prefix := b[0]
	switch {
	case prefix <= 0x7f:
		return &rlpItem{str: []byte{prefix}}, 1, nil
	case prefix <= 0xb7: // short string
		l := int(prefix - 0x80)
		if len(b) < 1+l {
			return nil, 0, io.ErrUnexpectedEOF
		}
		if l == 1 && b[1] <= 0x7f {
			return nil, 0, fmt.Errorf("non-canonical single byte 0x%x", b[1])
		}
		return &rlpItem{str: b[1 : 1+l]}, 1 + l, nil
	case prefix <= 0xbf: // long string
		ll := int(prefix - 0xb7)
		if len(b) < 1+ll {
			return nil, 0, io.ErrUnexpectedEOF
		}
		l := 0
		for _, by := range b[1 : 1+ll] {
			l = l<<8 | int(by)
		}
		if l < 56 {
			return nil, 0, fmt.Errorf("non-canonical long string for len %d", l)
		}
		if len(b) < 1+ll+l {
			return nil, 0, io.ErrUnexpectedEOF
		}
		return &rlpItem{str: b[1+ll : 1+ll+l]}, 1 + ll + l, nil
	case prefix <= 0xf7: // short list
		l := int(prefix - 0xc0)
		return rlpDecodeList(b, 1, l)
	case prefix <= 0xff: // long list
		ll := int(prefix - 0xf7)
		if len(b) < 1+ll {
			return nil, 0, io.ErrUnexpectedEOF
		}
		l := 0
		for _, by := range b[1 : 1+ll] {
			l = l<<8 | int(by)
		}
		if l < 56 {
			return nil, 0, fmt.Errorf("non-canonical long list for len %d", l)
		}
		return rlpDecodeList(b, 1+ll, l)
	}
	return nil, 0, fmt.Errorf("unreachable")
}

func rlpDecodeList(b []byte, off, l int) (*rlpItem, int, error) {
	if len(b) < off+l {
		return nil, 0, io.ErrUnexpectedEOF
	}
	it := &rlpItem{isList: true}
	p := off
	for p < off+l {
		child, n, err := rlpDecodeAt(b[p : off+l])
		if err != nil {
			return nil, 0, err
		}
		it.list = append(it.list, child)
		p += n
	}
	if p != off+l {
		return nil, 0, fmt.Errorf("list length mismatch")
	}
	return it, off + l, nil
}

func rlpEncode(w io.Writer, it *rlpItem) {
	var body []byte
	if it.isList {
		var buf bytes.Buffer
		for _, c := range it.list {
			rlpEncode(&buf, c)
		}
		body = buf.Bytes()
	} else {
		body = it.str
	}
	if it.isList {
		writeRLPHeader(w, 0xc0, body)
	} else {
		writeRLPHeader(w, 0x80, body)
	}
}

func writeRLPHeader(w io.Writer, base byte, body []byte) {
	if len(body) == 1 && !isListBase(base) && body[0] <= 0x7f {
		w.Write(body)
		return
	}
	if len(body) < 56 {
		w.Write([]byte{base + byte(len(body))})
	} else {
		lb := lenBytes(len(body))
		w.Write([]byte{base + 55 + byte(len(lb))})
		w.Write(lb)
	}
	w.Write(body)
}

func isListBase(b byte) bool { return b == 0xc0 }

func lenBytes(n int) []byte {
	var out []byte
	for n > 0 {
		out = append([]byte{byte(n)}, out...)
		n >>= 8
	}
	return out
}

func strItem(b []byte) *rlpItem            { return &rlpItem{str: b} }
func uintItem(n *big.Int) *rlpItem {
	if n == nil || n.Sign() == 0 {
		return &rlpItem{str: []byte{}}
	}
	return &rlpItem{str: n.Bytes()}
}
func listItem(items ...*rlpItem) *rlpItem  { return &rlpItem{isList: true, list: items} }

func (it *rlpItem) asUint() (*big.Int, error) {
	if it.isList {
		return nil, fmt.Errorf("expected string, got list")
	}
	return new(big.Int).SetBytes(it.str), nil
}

func (it *rlpItem) asBytes() ([]byte, error) {
	if it.isList {
		return nil, fmt.Errorf("expected string, got list")
	}
	return it.str, nil
}

func (it *rlpItem) asAddr() (common.Address, error) {
	b, err := it.asBytes()
	if err != nil {
		return common.Address{}, err
	}
	if len(b) != 20 {
		return common.Address{}, fmt.Errorf("address length %d", len(b))
	}
	return common.BytesToAddress(b), nil
}

func (it *rlpItem) expectList(n int, what string) ([]*rlpItem, error) {
	if !it.isList {
		return nil, fmt.Errorf("%s: expected list", what)
	}
	if n >= 0 && len(it.list) != n {
		return nil, fmt.Errorf("%s: %d elements, want %d", what, len(it.list), n)
	}
	return it.list, nil
}

// ---------------------------------------------------------------------------
// Independent EIP-8141 type-0x06 decode (spec-as-implemented wire order).
// ---------------------------------------------------------------------------

type iFrame struct {
	Mode     uint64
	Flags    uint64
	Target   *common.Address
	GasLimit uint64
	Value    *big.Int
	Data     []byte
}

type iSig struct {
	Scheme    uint64
	Signer    common.Address
	Msg       []byte
	Signature []byte
}

type iFrameTx struct {
	ChainID        *big.Int
	NonceKeys      []*big.Int
	NonceSeq       uint64
	Sender         common.Address
	Frames         []iFrame
	Signatures     []iSig
	GasTipCap      *big.Int
	GasFeeCap      *big.Int
	BlobFeeCap     *big.Int
	BlobHashes     []common.Hash
	RecentRootRefs [][3]interface{} // sourceID hash, slot uint, root hash
}

func decodeFrameTxIndependent(raw []byte) (*iFrameTx, []byte, error) {
	if len(raw) < 2 || raw[0] != 0x06 {
		return nil, nil, fmt.Errorf("not a type-0x06 raw tx (first byte 0x%x)", raw[0])
	}
	payload, err := rlpDecode(raw[1:])
	if err != nil {
		return nil, nil, fmt.Errorf("payload rlp: %w", err)
	}
	fields, err := payload.expectList(11, "frameTx payload")
	if err != nil {
		return nil, nil, err
	}
	tx := &iFrameTx{}

	if tx.ChainID, err = fields[0].asUint(); err != nil {
		return nil, nil, fmt.Errorf("chainId: %w", err)
	}
	nk, err := fields[1].expectList(-1, "nonceKeys")
	if err != nil {
		return nil, nil, err
	}
	for i, k := range nk {
		v, err := k.asUint()
		if err != nil {
			return nil, nil, fmt.Errorf("nonceKeys[%d]: %w", i, err)
		}
		tx.NonceKeys = append(tx.NonceKeys, v)
	}
	ns, err := fields[2].asUint()
	if err != nil {
		return nil, nil, fmt.Errorf("nonceSeq: %w", err)
	}
	tx.NonceSeq = ns.Uint64()

	if tx.Sender, err = fields[3].asAddr(); err != nil {
		return nil, nil, fmt.Errorf("sender: %w", err)
	}

	frames, err := fields[4].expectList(-1, "frames")
	if err != nil {
		return nil, nil, err
	}
	for i, f := range frames {
		ff, err := f.expectList(6, fmt.Sprintf("frame %d", i))
		if err != nil {
			return nil, nil, err
		}
		fr := iFrame{}
		m, err := ff[0].asUint()
		if err != nil {
			return nil, nil, fmt.Errorf("frame %d mode: %w", i, err)
		}
		fr.Mode = m.Uint64()
		fl, err := ff[1].asUint()
		if err != nil {
			return nil, nil, fmt.Errorf("frame %d flags: %w", i, err)
		}
		fr.Flags = fl.Uint64()
		tb, err := ff[2].asBytes()
		if err != nil {
			return nil, nil, fmt.Errorf("frame %d target: %w", i, err)
		}
		if len(tb) > 0 {
			if len(tb) != 20 {
				return nil, nil, fmt.Errorf("frame %d target length %d", i, len(tb))
			}
			a := common.BytesToAddress(tb)
			fr.Target = &a
		}
		gl, err := ff[3].asUint()
		if err != nil {
			return nil, nil, fmt.Errorf("frame %d gasLimit: %w", i, err)
		}
		fr.GasLimit = gl.Uint64()
		if fr.Value, err = ff[4].asUint(); err != nil {
			return nil, nil, fmt.Errorf("frame %d value: %w", i, err)
		}
		if fr.Data, err = ff[5].asBytes(); err != nil {
			return nil, nil, fmt.Errorf("frame %d data: %w", i, err)
		}
		tx.Frames = append(tx.Frames, fr)
	}

	sigs, err := fields[5].expectList(-1, "signatures")
	if err != nil {
		return nil, nil, err
	}
	for i, s := range sigs {
		ss, err := s.expectList(4, fmt.Sprintf("signature %d", i))
		if err != nil {
			return nil, nil, err
		}
		var sg iSig
		sc, err := ss[0].asUint()
		if err != nil {
			return nil, nil, fmt.Errorf("sig %d scheme: %w", i, err)
		}
		sg.Scheme = sc.Uint64()
		sb, err := ss[1].asBytes()
		if err != nil {
			return nil, nil, fmt.Errorf("sig %d signer: %w", i, err)
		}
		if len(sb) != 0 && len(sb) != 20 {
			return nil, nil, fmt.Errorf("sig %d signer length %d", i, len(sb))
		}
		sg.Signer = common.BytesToAddress(sb)
		if sg.Msg, err = ss[2].asBytes(); err != nil {
			return nil, nil, fmt.Errorf("sig %d msg: %w", i, err)
		}
		if sg.Signature, err = ss[3].asBytes(); err != nil {
			return nil, nil, fmt.Errorf("sig %d signature: %w", i, err)
		}
		tx.Signatures = append(tx.Signatures, sg)
	}

	if tx.GasTipCap, err = fields[6].asUint(); err != nil {
		return nil, nil, fmt.Errorf("gasTipCap: %w", err)
	}
	if tx.GasFeeCap, err = fields[7].asUint(); err != nil {
		return nil, nil, fmt.Errorf("gasFeeCap: %w", err)
	}
	if tx.BlobFeeCap, err = fields[8].asUint(); err != nil {
		return nil, nil, fmt.Errorf("blobFeeCap: %w", err)
	}
	bh, err := fields[9].expectList(-1, "blobHashes")
	if err != nil {
		return nil, nil, err
	}
	for i, h := range bh {
		hb, err := h.asBytes()
		if err != nil {
			return nil, nil, fmt.Errorf("blobHash %d: %w", i, err)
		}
		if len(hb) != 32 {
			return nil, nil, fmt.Errorf("blobHash %d length %d", i, len(hb))
		}
		tx.BlobHashes = append(tx.BlobHashes, common.BytesToHash(hb))
	}
	rr, err := fields[10].expectList(-1, "recentRootRefs")
	if err != nil {
		return nil, nil, err
	}
	for i, r := range rr {
		rf, err := r.expectList(3, fmt.Sprintf("recentRootRef %d", i))
		if err != nil {
			return nil, nil, err
		}
		src, err := rf[0].asBytes()
		if err != nil || len(src) != 32 {
			return nil, nil, fmt.Errorf("recentRootRef %d sourceID", i)
		}
		slot, err := rf[1].asUint()
		if err != nil {
			return nil, nil, fmt.Errorf("recentRootRef %d slot", i)
		}
		root, err := rf[2].asBytes()
		if err != nil || len(root) != 32 {
			return nil, nil, fmt.Errorf("recentRootRef %d root", i)
		}
		tx.RecentRootRefs = append(tx.RecentRootRefs, [3]interface{}{common.BytesToHash(src), slot.Uint64(), common.BytesToHash(root)})
	}

	// Canonical re-encode from the independent decode.
	re := listItem(
		uintItem(tx.ChainID),
		func() *rlpItem {
			items := make([]*rlpItem, len(tx.NonceKeys))
			for i, k := range tx.NonceKeys {
				items[i] = uintItem(k)
			}
			return listItem(items...)
		}(),
		uintItem(new(big.Int).SetUint64(tx.NonceSeq)),
		strItem(tx.Sender.Bytes()),
		func() *rlpItem {
			items := make([]*rlpItem, len(tx.Frames))
			for i, fr := range tx.Frames {
				var tb []byte
				if fr.Target != nil {
					tb = fr.Target.Bytes()
				}
				items[i] = listItem(
					uintItem(new(big.Int).SetUint64(fr.Mode)),
					uintItem(new(big.Int).SetUint64(fr.Flags)),
					strItem(tb),
					uintItem(new(big.Int).SetUint64(fr.GasLimit)),
					uintItem(fr.Value),
					strItem(fr.Data),
				)
			}
			return listItem(items...)
		}(),
		func() *rlpItem {
			items := make([]*rlpItem, len(tx.Signatures))
			for i, sg := range tx.Signatures {
				var sb []byte
				if sg.Signer != (common.Address{}) {
					sb = sg.Signer.Bytes()
				}
				items[i] = listItem(
					uintItem(new(big.Int).SetUint64(sg.Scheme)),
					strItem(sb),
					strItem(sg.Msg),
					strItem(sg.Signature),
				)
			}
			return listItem(items...)
		}(),
		uintItem(tx.GasTipCap),
		uintItem(tx.GasFeeCap),
		uintItem(tx.BlobFeeCap),
		func() *rlpItem {
			items := make([]*rlpItem, len(tx.BlobHashes))
			for i, h := range tx.BlobHashes {
				items[i] = strItem(h.Bytes())
			}
			return listItem(items...)
		}(),
		func() *rlpItem {
			items := make([]*rlpItem, len(tx.RecentRootRefs))
			for i, r := range tx.RecentRootRefs {
				items[i] = listItem(
					strItem(r[0].(common.Hash).Bytes()),
					uintItem(new(big.Int).SetUint64(r[1].(uint64))),
					strItem(r[2].(common.Hash).Bytes()),
				)
			}
			return listItem(items...)
		}(),
	)
	var reBuf bytes.Buffer
	rlpEncode(&reBuf, re)

	return tx, reBuf.Bytes(), nil
}

// ---------------------------------------------------------------------------
// Vector file + receipt-semantics rules
// ---------------------------------------------------------------------------

type frameReceipt struct {
	Status uint64 `json:"status"`
	GasUsed uint64 `json:"gasUsed"`
}

func checkReceiptSemantics(id string, expected map[string]interface{}, tx *iFrameTx) []string {
	var problems []string
	add := func(format string, a ...interface{}) {
		problems = append(problems, fmt.Sprintf("%s: %s", id, fmt.Sprintf(format, a...)))
	}

	frRaw, ok := expected["frameReceipts"].([]interface{})
	if ok {
		var priorFailure bool
		for i, frx := range frRaw {
			m, ok := frx.(map[string]interface{})
			if !ok {
				add("frameReceipts[%d] not an object", i)
				continue
			}
			st := uint64(m["status"].(float64))
			gu := uint64(m["gasUsed"].(float64))
			if st > 2 {
				add("frameReceipts[%d] status %d out of range {0,1,2}", i, st)
			}
			if st == 2 && gu != 0 {
				add("frameReceipts[%d] skipped frame burns gas (%d)", i, gu)
			}
			if st == 2 && !priorFailure {
				add("frameReceipts[%d] skipped without a prior in-batch failure", i)
			}
			if st == 0 {
				priorFailure = true
			}
		}
		if len(tx.Frames) > 0 && len(frRaw) != len(tx.Frames) {
			add("frameReceipts count %d != frames count %d", len(frRaw), len(tx.Frames))
		}
	}

	// Keyed single-use rule: sentinel sequence implies nonce-manager write.
	if len(tx.NonceKeys) > 0 && tx.NonceSeq == ^uint64(0) {
		if slot, ok := expected["nonceManagerSlotValueAfter"].(string); ok {
			sv, ok := new(big.Int).SetString(strings.TrimPrefix(slot, "0x"), 16)
			if !ok || sv.Cmp(new(big.Int).SetUint64(^uint64(0))) != 0 {
				add("single-use keyed tx: nonceManagerSlotValueAfter %s != uint64-max", slot)
			}
		}
	}

	// Sponsored shape: scenario says sponsored => payer set and != sender.
	if strings.Contains(strings.ToLower(id+fmt.Sprint(expected["payer"])), "sponsored") ||
		strings.Contains(strings.ToLower(fmt.Sprint(expected["scenario"])), "sponsored") {
		payer, _ := expected["payer"].(string)
		if payer == "" {
			add("sponsored scenario without payer in expected")
		} else if common.HexToAddress(payer) == tx.Sender {
			add("sponsored scenario: payer equals sender")
		}
	}

	// gas sanity: total gas must cover sum of frame gas limits + signatures room.
	var frameGas uint64
	for _, fr := range tx.Frames {
		frameGas += fr.GasLimit
	}
	if gu, ok := expected["gasUsed"].(float64); ok && len(frRaw) > 0 {
		var frameGasUsed uint64
		for _, frx := range frRaw {
			m := frx.(map[string]interface{})
			frameGasUsed += uint64(m["gasUsed"].(float64))
		}
		if uint64(gu) < frameGasUsed {
			add("receipt gasUsed %d < sum(frameGasUsed) %d", uint64(gu), frameGasUsed)
		}
		_ = frameGas
	}
	return problems
}

// ---------------------------------------------------------------------------
// Live RPC receipt fetch (hegota vectors)
// ---------------------------------------------------------------------------

func rpcCall(endpoint, method string, params []interface{}) (json.RawMessage, error) {
	body, _ := json.Marshal(map[string]interface{}{
		"jsonrpc": "2.0", "id": 1, "method": method, "params": params,
	})
	resp, err := http.Post(endpoint, "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var out struct {
		Result json.RawMessage `json:"result"`
		Error  interface{}     `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	if out.Error != nil {
		return nil, fmt.Errorf("rpc error: %v", out.Error)
	}
	if len(out.Result) == 0 || string(out.Result) == "null" {
		return nil, fmt.Errorf("no result")
	}
	return out.Result, nil
}

func rpcGetReceipt(endpoint, hash string) (map[string]interface{}, error) {
	raw, err := rpcCall(endpoint, "eth_getTransactionReceipt", []interface{}{hash})
	if err != nil {
		return nil, err
	}
	var m map[string]interface{}
	return m, json.Unmarshal(raw, &m)
}

func rpcBlockNumber(endpoint string) (uint64, error) {
	raw, err := rpcCall(endpoint, "eth_blockNumber", nil)
	if err != nil {
		return 0, err
	}
	var h string
	if err := json.Unmarshal(raw, &h); err != nil {
		return 0, err
	}
	n, ok := new(big.Int).SetString(strings.TrimPrefix(h, "0x"), 16)
	if !ok {
		return 0, fmt.Errorf("bad block number %q", h)
	}
	return n.Uint64(), nil
}

// numEqual compares two JSON numbers where either side may be a hex string
// ("0x..."), a decimal string, or a float64.
func numEqual(a, b interface{}) bool {
	na, oka := toBig(a)
	nb, okb := toBig(b)
	return oka && okb && na.Cmp(nb) == 0
}

func toBig(v interface{}) (*big.Int, bool) {
	switch t := v.(type) {
	case float64:
		return new(big.Int).SetUint64(uint64(t)), true
	case string:
		s := strings.TrimSpace(t)
		// vector files sometimes annotate values as "0x211f4 (135668)";
		// keep only the leading token.
		if i := strings.IndexAny(s, " ("); i >= 0 {
			s = s[:i]
		}
		base := 10
		if strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X") {
			s = s[2:]
			base = 16
		}
		n, ok := new(big.Int).SetString(s, base)
		return n, ok
	case *big.Int:
		return t, true
	}
	return nil, false
}

// expectedPayerAddr resolves the vector file's payer field, which may be a
// bare address, an address embedded in a note ("approver (0x...)"), or the
// symbolic words "sender"/"approver" (sender resolves from the tx).
func expectedPayerAddr(expPayer string, tx *iFrameTx, approver common.Address) (common.Address, bool) {
	s := strings.ToLower(expPayer)
	if i := strings.Index(s, "0x"); i >= 0 {
		hex := s[i:]
		if len(hex) >= 42 {
			return common.HexToAddress(hex[:42]), true
		}
		return common.Address{}, false
	}
	if strings.Contains(s, "sender") {
		return tx.Sender, true
	}
	if strings.Contains(s, "approver") && approver != (common.Address{}) {
		return approver, true
	}
	return common.Address{}, false
}

// ---------------------------------------------------------------------------

func main() {
	vectorsPath := flag.String("vectors", "", "golden-vectors.json path")
	rpcEndpoint := flag.String("rpc", "", "hegota RPC endpoint for live receipt checks (optional)")
	flag.Parse()
	if *vectorsPath == "" {
		fmt.Fprintln(os.Stderr, "-vectors is required")
		os.Exit(1)
	}
	data, err := os.ReadFile(*vectorsPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	var vf struct {
		Meta    map[string]interface{}   `json:"meta"`
		Vectors []map[string]interface{} `json:"vectors"`
	}
	if err := json.Unmarshal(data, &vf); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	var lines []string
	heading := func(s string) {
		fmt.Println(s)
		lines = append(lines, s)
	}
	check := func(ok bool, format string, a ...interface{}) {
		mark := "PASS"
		if !ok {
			mark = "FAIL"
		}
		l := fmt.Sprintf("  [%s] %s", mark, fmt.Sprintf(format, a...))
		fmt.Println(l)
		lines = append(lines, l)
	}

	heading("# Phase 2 conformance cross-run — 2026-11-06")
	heading("")
	heading("Independent implementation: cmd/conformcheck (hand-rolled RLP + spec wire order,")
	heading("no go-ethereum rlp/types decode on the check path). Rules: byte-identical")
	heading("canonical re-encode; independent keccak256(0x06||payload) == recorded txHash;")
	heading("receipt-semantics rules on expected outcomes; live receipt diff at depth for")
	heading("hegota-20118 vectors.")

	total, failed := 0, 0
	for _, v := range vf.Vectors {
		rawHex, _ := v["rawTx"].(string)
		if rawHex == "" {
			continue
		}
		total++
		id, _ := v["id"].(string)
		heading("")
		heading("## " + id)

		raw := common.FromHex(rawHex)
		tx, reEncoded, err := decodeFrameTxIndependent(raw)
		if err != nil {
			check(false, "independent decode: %v", err)
			failed++
			continue
		}
		check(true, "independent decode ok (%d frames, %d signatures, %d nonceKeys)", len(tx.Frames), len(tx.Signatures), len(tx.NonceKeys))

		payload := raw[1:]
		check(bytes.Equal(reEncoded, payload), "canonical re-encode byte-identical to reference payload")
		if !bytes.Equal(reEncoded, payload) {
			failed++
		}

		hash := crypto.Keccak256Hash(raw)
		wantHash, _ := v["txHash"].(string)
		check(strings.EqualFold(hash.Hex(), wantHash), "independent keccak hash %s == recorded %s", hash.Hex(), wantHash)
		if !strings.EqualFold(hash.Hex(), wantHash) {
			failed++
		}

		exp, _ := v["expected"].(map[string]interface{})
		probs := checkReceiptSemantics(id, exp, tx)
		if len(probs) == 0 {
			check(true, "receipt-semantics rules")
		} else {
			for _, p := range probs {
				check(false, "%s", p)
			}
			failed++
		}

		// Live receipt diff for hegota vectors.
		chain, _ := v["chain"].(map[string]interface{})
		cid, _ := chain["chainId"].(float64)
		if *rpcEndpoint != "" && int64(cid) == 20118 {
			rcpt, err := rpcGetReceipt(*rpcEndpoint, wantHash)
			if err != nil {
				check(false, "live receipt fetch: %v", err)
				failed++
			} else {
				blkHex, _ := rcpt["blockNumber"].(string)
				blk, _ := new(big.Int).SetString(strings.TrimPrefix(blkHex, "0x"), 16)
				head, err := rpcBlockNumber(*rpcEndpoint)
				if err != nil || blk == nil {
					check(false, "live depth probe: %v", err)
					failed++
				} else if head-blk.Uint64() < 24 {
					check(false, "receipt at block %s only %d deep (<24 confirmations, waitReceipt rule) — cannot anchor", blkHex, head-blk.Uint64())
					failed++
				} else {
					stOK := numEqual(rcpt["status"], exp["receiptStatus"])
					check(stOK, "live receipt status %v == expected %v (depth %d)", rcpt["status"], exp["receiptStatus"], head-blk.Uint64())
					if !stOK {
						failed++
					}
					guOK := numEqual(rcpt["gasUsed"], exp["gasUsed"])
					check(guOK, "live gasUsed %v == expected %v", rcpt["gasUsed"], exp["gasUsed"])
					if !guOK {
						failed++
					}
					frLive, _ := rcpt["frameReceipts"].([]interface{})
					if expFR, ok := exp["frameReceipts"].([]interface{}); ok {
						match := len(frLive) == len(expFR)
						if match {
							for i := range frLive {
								lm, lok := frLive[i].(map[string]interface{})
								em, eok := expFR[i].(map[string]interface{})
								if !lok || !eok || !numEqual(lm["status"], em["status"]) {
									match = false
								}
							}
						}
						check(match, "live frameReceipts statuses match expected (%d frames)", len(expFR))
						if !match {
							failed++
						}
					}
					payer, _ := rcpt["payer"].(string)
					expPayer, _ := exp["payer"].(string)
					if expPayer != "" || payer != "" {
						paddr, ok := expectedPayerAddr(expPayer, tx, common.Address{})
						pOK := ok && strings.EqualFold(payer, paddr.Hex())
						check(pOK, "live payer %s == expected %s (%s)", payer, expPayer, paddr.Hex())
						if !pOK {
							failed++
						}
					}
				}
			}
		}
	}

	heading("")
	heading(fmt.Sprintf("Result: %d checks-groups run across %d vectors, %d groups failed", total, total, failed))
	if failed > 0 {
		os.Exit(1)
	}
}
