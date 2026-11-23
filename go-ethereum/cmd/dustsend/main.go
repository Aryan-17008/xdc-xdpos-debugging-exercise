// dustsend signs one raw legacy EIP-155 tx from a dust-funded key and sends
// it via eth_sendRawTransaction. Purpose: canary/inclusion probes on hegota
// without depending on any node's unlocked accounts.
//
// Env: DUST_KEY (hex private key, no 0x), DUST_RPC, DUST_TO, DUST_VALUE_WEI,
// DUST_NONCE, DUST_GASPRICE_WEI (defaults: 0 value, pending nonce, 13 gwei).
package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"os"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

func rpcCall(url, method string, params []any) json.RawMessage {
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	resp, err := http.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		fmt.Println("FAIL rpc:", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	var out struct {
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	json.NewDecoder(resp.Body).Decode(&out)
	if out.Error != nil {
		fmt.Println("FAIL rpc:", out.Error.Message)
		os.Exit(1)
	}
	return out.Result
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func main() {
	url := envOr("DUST_RPC", "http://127.0.0.1:8711")
	key, err := crypto.HexToECDSA(envOr("DUST_KEY", ""))
	if err != nil {
		fmt.Println("FAIL key:", err)
		os.Exit(1)
	}
	var chainHex string
	json.Unmarshal(rpcCall(url, "eth_chainId", nil), &chainHex)
	chainID, _ := new(big.Int).SetString(chainHex[2:], 16)

	from := crypto.PubkeyToAddress(key.PublicKey)
	nonceS := envOr("DUST_NONCE", "")
	if nonceS == "" {
		var n string
		json.Unmarshal(rpcCall(url, "eth_getTransactionCount", []any{from.Hex(), "latest"}), &n)
		nonceS = n
	}
	nonce, _ := new(big.Int).SetString(nonceS[2:], 16)
	gasPrice, _ := new(big.Int).SetString(envOr("DUST_GASPRICE_WEI", "13000000000"), 10)
	value, _ := new(big.Int).SetString(envOr("DUST_VALUE_WEI", "0"), 10)
	to := common.HexToAddress(envOr("DUST_TO", from.Hex()))

	tx := types.NewTransaction(nonce.Uint64(), to, value, 250000, gasPrice, nil)
	signed, err := types.SignTx(tx, types.NewEIP155Signer(chainID), key)
	if err != nil {
		fmt.Println("FAIL sign:", err)
		os.Exit(1)
	}
	raw, _ := signed.MarshalBinary()
	var h common.Hash
	json.Unmarshal(rpcCall(url, "eth_sendRawTransaction", []any{"0x" + hex.EncodeToString(raw)}), &h)
	fmt.Printf("from=%s nonce=%s tx=%s\n", from.Hex(), nonce.String(), h.Hex())
}
