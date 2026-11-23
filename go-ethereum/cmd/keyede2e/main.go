// keyede2e drives an end-to-end EIP-8250 keyed frame transaction against a
// local node: fund a fresh key, submit a single-use keyed frame tx, verify
// the receipt and the nonce-manager slot consumption, then verify replay
// rejection. Stdlib-only RPC.
//
// Env:
//
//	KEYED_RPC        node endpoint (default http://127.0.0.1:8545)
//	KEYED_FAUND_KEY  hex private key of a funded account; when set, the
//	                 funding leg is signed locally and sent raw (needed for
//	                 multi-node networks where the node has no unlocked
//	                 faucet). When unset, uses eth_accounts[0] via
//	                 eth_sendTransaction (geth --dev mode).
package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/params"
	"github.com/holiman/uint256"
)

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

var rpcURL = envOr("KEYED_RPC", "http://127.0.0.1:8545")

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

func main() {
	// 1. Chain id and faucet account.
	var chainIDHex string
	json.Unmarshal(mustRPC("eth_chainId", nil), &chainIDHex)
	chainID, _ := new(big.Int).SetString(chainIDHex[2:], 16)
	fmt.Printf("chainID=%d rpc=%s\n", chainID, rpcURL)

	// 2. Fresh key, fund it.
	key, _ := crypto.GenerateKey()
	sender := crypto.PubkeyToAddress(key.PublicKey)
	fmt.Printf("sender key (test vector): %x\n", crypto.FromECDSA(key))

	var fundHash common.Hash
	if fkeyHex := envOr("KEYED_FAUND_KEY", ""); fkeyHex != "" {
		// Multi-node network: no unlocked faucet on the node — sign the
		// funding transfer locally with the funded key and send it raw.
		fkey, err := crypto.ToECDSA(common.FromHex(strings.TrimPrefix(fkeyHex, "0x")))
		if err != nil {
			fmt.Printf("FAIL parse KEYED_FAUND_KEY: %v\n", err)
			os.Exit(1)
		}
		faucet := crypto.PubkeyToAddress(fkey.PublicKey)
		var nonceHex string
		json.Unmarshal(mustRPC("eth_getTransactionCount", []any{faucet.Hex(), "latest"}), &nonceHex)
		nonce, _ := new(big.Int).SetString(nonceHex[2:], 16)
		// Amsterdam/EIP-2780 charges AccountCreationSize*CostPerStateByte
		// (120*1530 = 183,600) state gas for funding a fresh account; the
		// 21000 intrinsic alone is not enough on a live-fee chain.
		// 2026-11-21: original faucet key lost; fund from an unlocked sealer
		// whose only balance is signing dust (~0.0177 XDC). 0.004 XDC covers
		// the keyed frame tx (~131k gas x 20 gwei = 0.0026) with headroom.
		fund := types.NewTransaction(nonce.Uint64(), sender, big.NewInt(0).SetUint64(4e15), 250000, big.NewInt(13e9), nil)
		signed, err := types.SignTx(fund, types.NewEIP155Signer(chainID), fkey)
		if err != nil {
			fmt.Printf("FAIL sign fund: %v\n", err)
			os.Exit(1)
		}
		raw, _ := signed.MarshalBinary()
		json.Unmarshal(mustRPC("eth_sendRawTransaction", []any{"0x" + hex.EncodeToString(raw)}), &fundHash)
		fmt.Printf("funding %s from %s (raw, tx %s)\n", sender.Hex(), faucet.Hex(), fundHash.Hex())
	} else {
		var accounts []common.Address
		json.Unmarshal(mustRPC("eth_accounts", nil), &accounts)
		if len(accounts) == 0 {
			fmt.Println("FAIL: no unlocked accounts (needs geth --dev or KEYED_FAUND_KEY)")
			os.Exit(1)
		}
		faucet := accounts[0]
		fundTo := sender.Hex()
		fundGas := "0x5208"
		fundVal := "0xde0b6b3a7640000" // 1 ETH
		json.Unmarshal(mustRPC("eth_sendTransaction", []any{map[string]string{"from": faucet.Hex(), "to": fundTo, "gas": fundGas, "value": fundVal}}), &fundHash)
		fmt.Printf("funding %s from faucet %s (tx %s)\n", sender.Hex(), faucet.Hex(), fundHash.Hex())
	}
	// Wait until the funding transaction is mined so the pool sees the balance.
	fundDeadline := time.Now().Add(300 * time.Second)
	for {
		if r, err := rpc("eth_getTransactionReceipt", []any{fundHash.Hex()}); err == nil && len(r) > 4 {
			break
		}
		if time.Now().After(fundDeadline) {
			fmt.Println("FAIL: funding tx not mined after 300s")
			os.Exit(1)
		}
		time.Sleep(3 * time.Second)
	}
	fmt.Printf("funded %s (tx %s)\n", sender.Hex(), fundHash.Hex())

	// 3. Build the single-use keyed frame tx: nonce key 7, seq 2^64-1.
	recipient := common.HexToAddress("0x00000000000000000000000000000000000beef1")
	tx := types.NewTx(&types.FrameTx{
		ChainID:   uint256.MustFromBig(chainID),
		NonceKeys: []*uint256.Int{uint256.NewInt(7)},
		NonceSeq:  ^uint64(0),
		Sender:    sender,
		Frames: []types.Frame{
			// VERIFY against the sender's EOA default code, which approves
			// execution+payment (EIP-8141 example 1); then the SENDER frame.
			{Mode: types.FrameModeVerify, Flags: 3, Target: nil, GasLimit: 100000},
			{Mode: types.FrameModeSender, Target: &recipient, GasLimit: 100000, Value: uint256.NewInt(1)},
		},
		// feeCap 13 gwei (baseFee pinned at 12.5): the pool's upfront check is
		// gasLimit x feeCap, and our only funder is a sealer with signing dust.
		GasTipCap:  uint256.NewInt(1e9),
		GasFeeCap:  uint256.NewInt(13e9),
		BlobFeeCap: new(uint256.Int),
	})
	signer := types.NewBogotaSigner(chainID)
	signed, err := types.SignFrameTx(tx, signer, key)
	if err != nil {
		fmt.Printf("FAIL sign: %v\n", err)
		os.Exit(1)
	}
	raw, _ := signed.MarshalBinary()
	fmt.Printf("raw tx (test vector): 0x%s\n", hex.EncodeToString(raw))

	var txHash common.Hash
	json.Unmarshal(mustRPC("eth_sendRawTransaction", []any{"0x" + hex.EncodeToString(raw)}), &txHash)
	fmt.Printf("submitted keyed frame tx %s\n", txHash.Hex())

	// 4. Wait for the receipt; require success.
	var receipt struct {
		Status          hexInt         `json:"status"`
		BlockNumber     hexInt         `json:"blockNumber"`
		GasUsed         hexInt         `json:"gasUsed"`
		ContractAddress common.Address `json:"contractAddress"`
	}
	deadline := time.Now().Add(300 * time.Second)
	for {
		r, err := rpc("eth_getTransactionReceipt", []any{txHash.Hex()})
		if err == nil && len(r) > 4 {
			json.Unmarshal(r, &receipt)
			break
		}
		if time.Now().After(deadline) {
			fmt.Println("FAIL: no receipt after 300s")
			os.Exit(1)
		}
		time.Sleep(3 * time.Second)
	}
	fmt.Printf("mined in block %d, status=%d, gasUsed=%d\n", receipt.BlockNumber, receipt.Status, receipt.GasUsed)
	if receipt.Status != 1 {
		fmt.Println("FAIL: keyed frame tx reverted")
		os.Exit(1)
	}

	// 5. Verify the nonce-manager slot was consumed (non-zero).
	slot := types.NonceManagerSlot(sender, uint256.NewInt(7))
	var stored string
	json.Unmarshal(mustRPC("eth_getStorageAt", []any{params.NonceManagerAddress.Hex(), slot.Hex(), "latest"}), &stored)
	fmt.Printf("nonce slot %s = %s\n", slot.Hex(), stored)
	if stored == "0x0000000000000000000000000000000000000000000000000000000000000000" {
		fmt.Println("FAIL: nonce slot not consumed")
		os.Exit(1)
	}

	// 6. Replay of the same single-use key must be rejected by the pool.
	replay, _ := types.SignFrameTx(tx, signer, key)
	replayRaw, _ := replay.MarshalBinary()
	_, replayErr := rpc("eth_sendRawTransaction", []any{"0x" + hex.EncodeToString(replayRaw)})
	fmt.Printf("replay rejected: %v\n", replayErr)
	if replayErr == nil {
		fmt.Println("FAIL: single-use replay was accepted")
		os.Exit(1)
	}
	fmt.Println("E2E KEYED FRAME TX OK")
}

type hexInt uint64

func (h *hexInt) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	v, ok := new(big.Int).SetString(s[2:], 16)
	if !ok {
		return fmt.Errorf("bad hex %q", s)
	}
	*h = hexInt(v.Uint64())
	return nil
}
