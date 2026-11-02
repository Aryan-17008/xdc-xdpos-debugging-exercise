// rawtxfetch prints the exact RLP raw form of an on-chain transaction.
// Used to backfill rawTx fields into evidence/golden-vectors.json from
// already-mined txs (the phase3e2e driver did not print them).
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Println("usage: rawtxfetch <rpc-url> <tx-hash>")
		os.Exit(1)
	}
	body, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "eth_getTransactionByHash",
		"params": []any{os.Args[2]},
	})
	resp, err := http.Post(os.Args[1], "application/json", bytes.NewReader(body))
	if err != nil {
		fmt.Println("FAIL:", err)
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
	if out.Error != nil || len(out.Result) <= 4 {
		fmt.Println("FAIL: tx not found")
		os.Exit(1)
	}
	// The fork's frame-tx JSON omits chainId; inject it before decoding.
	var fields map[string]any
	json.Unmarshal(out.Result, &fields)
	if _, ok := fields["chainId"]; !ok {
		cbody, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "eth_chainId", "params": []any{}})
		cresp, err := http.Post(os.Args[1], "application/json", bytes.NewReader(cbody))
		if err != nil {
			fmt.Println("FAIL chainId:", err)
			os.Exit(1)
		}
		var cout struct {
			Result string `json:"result"`
		}
		json.NewDecoder(cresp.Body).Decode(&cout)
		cresp.Body.Close()
		fields["chainId"] = cout.Result
		out.Result, _ = json.Marshal(fields)
	}
	var tx types.Transaction
	if err := tx.UnmarshalJSON(out.Result); err != nil {
		fmt.Println("FAIL unmarshal:", err)
		os.Exit(1)
	}
	raw, err := tx.MarshalBinary()
	if err != nil {
		fmt.Println("FAIL marshal:", err)
		os.Exit(1)
	}
	fmt.Println("0x" + common.Bytes2Hex(raw))
}
