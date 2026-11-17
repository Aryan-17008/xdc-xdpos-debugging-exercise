// fundaddr sends a plain legacy funding transfer to a fixed address on a
// multi-sealer network (no unlocked faucet) and waits for a canonical,
// confirmation-deep receipt. Built for the Phase 4 dry run: fund the golden
// vector sender pre-gate so the same rawTx that was rejected pre-gate can be
// resubmitted for gate inclusion. Stdlib-only RPC.
//
// Env:
//
//	FUND_RPC    node endpoint (default http://127.0.0.1:8545)
//	FUND_KEY    hex private key of the funded account (required)
//	FUND_TO     recipient address (required)
//	FUND_WEI    amount in wei (default 1000000000000000000 = 1 ETH)
//	FUND_GAS    gas limit (default 250000; Amsterdam fresh-account creation
//	            costs 120*1530 = 183,600 state gas on top of 21k intrinsic)
package main

import (
	"bytes"
	"encoding/hex"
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
	"github.com/ethereum/go-ethereum/crypto"
)

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

var rpcURL = envOr("FUND_RPC", "http://127.0.0.1:8545")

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

// waitCanonical waits for the tx to be mined and its block to be >=2 deep,
// then RE-FETCHES the receipt (reorgs can flip status and re-include) and
// returns the canonical receipt only if status==1 survived re-fetch.
func waitCanonical(hash common.Hash) (hexInt, error) {
	deadline := time.Now().Add(300 * time.Second)
	for {
		r, err := rpc("eth_getTransactionReceipt", []any{hash.Hex()})
		if err == nil && len(r) > 4 {
			var receipt struct {
				Status      hexInt `json:"status"`
				BlockNumber hexInt `json:"blockNumber"`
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
				}
				json.Unmarshal(r2, &re)
				if re.Status == 1 {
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
	keyHex := envOr("FUND_KEY", "")
	toHex := envOr("FUND_TO", "")
	if keyHex == "" || toHex == "" {
		fmt.Println("FAIL: FUND_KEY and FUND_TO are required")
		os.Exit(1)
	}
	key, err := crypto.ToECDSA(common.FromHex(strings.TrimPrefix(keyHex, "0x")))
	if err != nil {
		fmt.Printf("FAIL parse FUND_KEY: %v\n", err)
		os.Exit(1)
	}
	from := crypto.PubkeyToAddress(key.PublicKey)
	to := common.HexToAddress(toHex)
	wei, _ := strconv.ParseUint(envOr("FUND_WEI", "1000000000000000000"), 10, 64)
	gas, _ := strconv.ParseUint(envOr("FUND_GAS", "250000"), 10, 64)

	var chainIDHex string
	json.Unmarshal(mustRPC("eth_chainId", nil), &chainIDHex)
	chainID, _ := new(big.Int).SetString(strings.TrimPrefix(chainIDHex, "0x"), 16)
	fmt.Printf("chainID=%d rpc=%s funding %s from %s\n", chainID, rpcURL, to.Hex(), from.Hex())

	var nonceHex string
	json.Unmarshal(mustRPC("eth_getTransactionCount", []any{from.Hex(), "latest"}), &nonceHex)
	nonce, _ := new(big.Int).SetString(strings.TrimPrefix(nonceHex, "0x"), 16)

	tx := types.NewTransaction(nonce.Uint64(), to, new(big.Int).SetUint64(wei), gas, big.NewInt(parseGwei(envOr("FUND_PRICE_GWEI", "20"))), nil)
	signed, err := types.SignTx(tx, types.NewEIP155Signer(chainID), key)
	if err != nil {
		fmt.Printf("FAIL sign: %v\n", err)
		os.Exit(1)
	}
	raw, _ := signed.MarshalBinary()
	var hash common.Hash
	json.Unmarshal(mustRPC("eth_sendRawTransaction", []any{"0x" + hex.EncodeToString(raw)}), &hash)
	fmt.Printf("submitted funding tx %s (nonce %d, %d wei, gas %d)\n", hash.Hex(), nonce.Uint64(), wei, gas)

	block, err := waitCanonical(hash)
	if err != nil {
		fmt.Printf("FAIL %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("FUNDING OK: %s canonical in block %d\n", hash.Hex(), block)
}

func parseGwei(s string) int64 {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 20_000_000_000
	}
	return n * 1_000_000_000
}
