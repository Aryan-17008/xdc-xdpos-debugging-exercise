// mempoolload submits a burst of legacy txs from a funded key and reports
// per-tx inclusion latency and pool propagation. Test harness for the
// Phase-3 "mempool load" item on the hegota-20118 devnet.
//
// Env:
//
//	LOAD_RPC   node endpoint (default http://127.0.0.1:8711)
//	LOAD_KEY   hex private key of the funded sender (required)
//	LOAD_N     number of txs (default 20)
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

var (
	rpcURL = envOr("LOAD_RPC", "http://127.0.0.1:8711")
	nTxs   = envOrInt("LOAD_N", 20)
)

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func envOrInt(k string, def int) int {
	if v := os.Getenv(k); v != "" {
		n, _ := strconv.Atoi(v)
		return n
	}
	return def
}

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

func main() {
	keyHex := strings.TrimPrefix(os.Getenv("LOAD_KEY"), "0x")
	if keyHex == "" {
		fmt.Println("FAIL: LOAD_KEY not set")
		os.Exit(1)
	}
	key, err := crypto.ToECDSA(common.FromHex(keyHex))
	if err != nil {
		fmt.Printf("FAIL parse LOAD_KEY: %v\n", err)
		os.Exit(1)
	}
	from := crypto.PubkeyToAddress(key.PublicKey)

	var chainIDHex string
	r, _ := rpc("eth_chainId", nil)
	json.Unmarshal(r, &chainIDHex)
	chainID, _ := new(big.Int).SetString(chainIDHex[2:], 16)

	var nonceHex string
	r, _ = rpc("eth_getTransactionCount", []any{from.Hex(), "latest"})
	json.Unmarshal(r, &nonceHex)
	nonce, _ := new(big.Int).SetString(nonceHex[2:], 16)

	recipient, _ := crypto.GenerateKey()
	to := crypto.PubkeyToAddress(recipient.PublicKey)
	signer := types.NewEIP155Signer(chainID)

	submitted := make([]time.Time, 0, nTxs)
	hashes := make([]common.Hash, 0, nTxs)
	t0 := time.Now()
	for i := 0; i < nTxs; i++ {
		// 250k gas: Amsterdam EIP-2780 charges 183,600 state gas to create
		// the fresh recipient account; 25k OOGs and miners silently skip.
		tx := types.NewTransaction(nonce.Uint64(), to, big.NewInt(1), 250000, big.NewInt(20e9), nil)
		nonce.Add(nonce, big.NewInt(1))
		signed, err := types.SignTx(tx, signer, key)
		if err != nil {
			fmt.Printf("FAIL sign: %v\n", err)
			os.Exit(1)
		}
		raw, _ := signed.MarshalBinary()
		var h common.Hash
		res, err := rpc("eth_sendRawTransaction", []any{"0x" + hex.EncodeToString(raw)})
		if err != nil {
			fmt.Printf("FAIL submit tx %d: %v\n", i, err)
			os.Exit(1)
		}
		json.Unmarshal(res, &h)
		hashes = append(hashes, h)
		submitted = append(submitted, time.Now())
	}
	fmt.Printf("submitted %d txs from %s to %s in %s\n", nTxs, from.Hex(), to.Hex(), time.Since(t0).Round(time.Millisecond))

	included := 0
	pending := make(map[int]bool)
	for i := range hashes {
		pending[i] = true
	}
	deadline := time.Now().Add(420 * time.Second)
	for len(pending) > 0 && time.Now().Before(deadline) {
		for i := range pending {
			res, err := rpc("eth_getTransactionReceipt", []any{hashes[i].Hex()})
			if err == nil && len(res) > 4 {
				var rec struct {
					Status      string `json:"status"`
					BlockNumber string `json:"blockNumber"`
				}
				json.Unmarshal(res, &rec)
				if rec.Status == "0x1" {
					delete(pending, i)
					included++
					fmt.Printf("tx %2d included after %s (block %s)\n", i, time.Since(submitted[i]).Round(time.Second), rec.BlockNumber)
				}
			}
		}
		if len(pending) > 0 {
			time.Sleep(4 * time.Second)
		}
	}
	fmt.Printf("\nRESULT: %d/%d included", included, nTxs)
	if len(pending) > 0 {
		fmt.Printf(" — STUCK: %d txs never included", len(pending))
	}
	fmt.Println()
	if included < nTxs {
		os.Exit(1)
	}
}

