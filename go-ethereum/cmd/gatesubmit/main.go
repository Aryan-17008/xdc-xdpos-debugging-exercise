// gatesubmit runs the EIP-8141 Phase 4 gate-inclusion step against a dry-run
// net: wait for the Bogota gate height, submit a pre-gate-rejected frame-tx
// rawTx (golden vector bytes), require a canonical status-1 receipt, verify
// the keyed-nonce slot consumption, and verify single-use replay rejection.
// Companion to cmd/fundaddr (funds the sender first) and the pre-gate
// rejection evidence. Stdlib-only RPC.
//
// Env:
//
//	GATE_RPC     node endpoint (default http://127.0.0.1:8721)
//	GATE_RAW     rawTx hex of the frame tx (required)
//	GATE_HEIGHT  bogota gate block (default 1800)
//	GATE_SENDER  sender address, for the nonce-slot check (required)
//	GATE_KEY     decimal nonce key used by the tx (default 7)
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/params"
	"github.com/holiman/uint256"
)

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

var rpcURL = envOr("GATE_RPC", "http://127.0.0.1:8721")

func rpc(method string, paramsIn []any) (json.RawMessage, error) {
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": paramsIn})
	resp, err := http.Post(rpcURL, "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var out struct {
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	if out.Error != nil {
		return nil, fmt.Errorf("%s: %s", method, out.Error.Message)
	}
	return out.Result, nil
}

func mustRPC(method string, paramsIn []any) json.RawMessage {
	r, err := rpc(method, paramsIn)
	if err != nil {
		fmt.Printf("FAIL %s: %v\n", method, err)
		os.Exit(1)
	}
	return r
}

type hexInt uint64

func (h *hexInt) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	v, ok := new(big.Int).SetString(strings.TrimPrefix(s, "0x"), 16)
	if !ok {
		return fmt.Errorf("bad hex %q", s)
	}
	*h = hexInt(v.Uint64())
	return nil
}

func blockNumber() hexInt {
	var n hexInt
	json.Unmarshal(mustRPC("eth_blockNumber", nil), &n)
	return n
}

// waitCanonical mirrors the harness reorg rule: accept only a status-1 receipt
// whose block is >=2 deep, re-fetched (a reorg can flip status and re-include).
func waitCanonical(hash common.Hash) (hexInt, error) {
	deadline := time.Now().Add(300 * time.Second)
	for {
		r, err := rpc("eth_getTransactionReceipt", []any{hash.Hex()})
		if err == nil && len(r) > 4 {
			var receipt struct {
				Status      hexInt `json:"status"`
				BlockNumber hexInt `json:"blockNumber"`
				GasUsed     hexInt `json:"gasUsed"`
			}
			json.Unmarshal(r, &receipt)
			if blockNumber() >= receipt.BlockNumber+2 {
				r2, err := rpc("eth_getTransactionReceipt", []any{hash.Hex()})
				if err != nil || len(r2) <= 4 {
					continue
				}
				var re struct {
					Status      hexInt `json:"status"`
					BlockNumber hexInt `json:"blockNumber"`
					GasUsed     hexInt `json:"gasUsed"`
				}
				json.Unmarshal(r2, &re)
				if re.Status == 1 {
					fmt.Printf("canonical receipt: block %d status=1 gasUsed=%d\n", re.BlockNumber, re.GasUsed)
					return re.BlockNumber, nil
				}
				return 0, fmt.Errorf("canonical receipt status=0 (block %d)", re.BlockNumber)
			}
		}
		if time.Now().After(deadline) {
			return 0, fmt.Errorf("no canonical receipt after 300s")
		}
		time.Sleep(3 * time.Second)
	}
}

func main() {
	raw := envOr("GATE_RAW", "")
	senderHex := envOr("GATE_SENDER", "")
	if raw == "" || senderHex == "" {
		fmt.Println("FAIL: GATE_RAW and GATE_SENDER are required")
		os.Exit(1)
	}
	gateHeight, _ := strconv.ParseUint(envOr("GATE_HEIGHT", "1800"), 10, 64)
	nonceKey, _ := strconv.ParseUint(envOr("GATE_KEY", "7"), 10, 64)
	sender := common.HexToAddress(senderHex)
	fmt.Printf("rpc=%s gate=%d sender=%s\n", rpcURL, gateHeight, sender.Hex())

	// 1. Wait for the gate.
	for blockNumber() < hexInt(gateHeight) {
		time.Sleep(5 * time.Second)
	}
	fmt.Printf("gate height reached (now %d)\n", blockNumber())

	// 2. Submit the same bytes that were rejected pre-gate.
	var txHash common.Hash
	json.Unmarshal(mustRPC("eth_sendRawTransaction", []any{raw}), &txHash)
	fmt.Printf("submitted %s post-gate\n", txHash.Hex())

	// 3. Canonical receipt, status 1.
	if _, err := waitCanonical(txHash); err != nil {
		fmt.Printf("FAIL %v\n", err)
		os.Exit(1)
	}

	// 4. Keyed-nonce slot must hold the single-use sentinel.
	slot := types.NonceManagerSlot(sender, uint256.NewInt(nonceKey))
	var stored string
	json.Unmarshal(mustRPC("eth_getStorageAt", []any{params.NonceManagerAddress.Hex(), slot, "latest"}), &stored)
	fmt.Printf("nonce slot %s = %s\n", slot, stored)
	if !strings.Contains(stored, "ffffffffffffffff") {
		fmt.Println("FAIL: nonce slot does not hold the single-use sentinel")
		os.Exit(1)
	}

	// 5. Replay of the same single-use key must be rejected by the pool.
	_, replayErr := rpc("eth_sendRawTransaction", []any{raw})
	fmt.Printf("replay rejected: %v\n", replayErr)
	if replayErr == nil {
		fmt.Println("FAIL: single-use replay was accepted")
		os.Exit(1)
	}
	fmt.Println("GATE INCLUSION OK")
}
