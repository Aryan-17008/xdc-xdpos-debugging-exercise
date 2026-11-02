// phase3e2e drives the Hegota Phase-3 multi-sealer scenarios against a live
// XDPoS network: (A) atomic-batch failure/revert end-to-end, (B) gas and
// payment accounting, (C) sponsored payment via an approver contract.
// Stdlib-only RPC, modelled on cmd/keyede2e.
//
// Env:
//
//	PHASE3_RPC       node endpoint (default http://127.0.0.1:8711)
//	KEYED_FAUND_KEY  hex private key of a prefunded account (funds the
//	                 sender + sponsor contracts via raw signed legacy txs)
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
	"github.com/holiman/uint256"
)

var rpcURL = envOr("PHASE3_RPC", "http://127.0.0.1:8711")

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

var failures int

func fail(format string, args ...any) {
	failures++
	fmt.Printf("FAIL: "+format+"\n", args...)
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

func mustRPC(method string, paramsIn []any) json.RawMessage {
	r, err := rpc(method, paramsIn)
	if err != nil {
		fmt.Printf("FAIL %s: %v\n", method, err)
		os.Exit(1)
	}
	return r
}

type frameReceipt struct {
	Status  hexInt `json:"status"`
	GasUsed hexInt `json:"gasUsed"`
}

type txReceipt struct {
	Status          hexInt          `json:"status"`
	BlockNumber     hexInt          `json:"blockNumber"`
	GasUsed         hexInt          `json:"gasUsed"`
	EffectiveGP     hexInt          `json:"effectiveGasPrice"`
	ContractAddress common.Address  `json:"contractAddress"`
	Payer           *common.Address `json:"payer"`
	FrameReceipts   []frameReceipt  `json:"frameReceipts"`
}

func waitReceipt(hash common.Hash) *txReceipt {
	// This network reorgs deep and often: a tx's receipt can show status 0
	// in a since-replaced block and later be canonical with status 1 (seen
	// firsthand on the funding leg). Success criterion: a status-1 receipt
	// surviving 2 confirmations. Failure criterion: status-0 receipts
	// confirmed for 90s straight (a genuine revert).
	deadline := time.Now().Add(900 * time.Second)
	badSince := time.Time{}
	for {
		r, err := rpc("eth_getTransactionReceipt", []any{hash.Hex()})
		if err == nil && len(r) > 4 {
			var rec txReceipt
			json.Unmarshal(r, &rec)
			if rec.Status == 1 {
				var tipHex string
				json.Unmarshal(mustRPC("eth_blockNumber", nil), &tipHex)
				tip, _ := new(big.Int).SetString(tipHex[2:], 16)
				if tip.Uint64() >= uint64(rec.BlockNumber)+2 {
					// Re-fetch after confirmation; reorg may have replaced it.
					r2, err2 := rpc("eth_getTransactionReceipt", []any{hash.Hex()})
					if err2 == nil && len(r2) > 4 {
						var rec2 txReceipt
						json.Unmarshal(r2, &rec2)
						if rec2.Status == 1 {
							return &rec2
						}
					}
				}
			} else if rec.Status == 0 {
				if badSince.IsZero() {
					badSince = time.Now()
				} else if time.Since(badSince) > 8*time.Minute {
					fmt.Printf("FAIL: tx %s confirmed reverted (status 0) for 8m\n", hash.Hex())
					os.Exit(1)
				}
			}
		}
		if time.Now().After(deadline) {
			fmt.Printf("FAIL: no confirmed success receipt for %s after 900s\n", hash.Hex())
			os.Exit(1)
		}
		time.Sleep(3 * time.Second)
	}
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

func main() {
	// --- setup -------------------------------------------------------------
	var chainIDHex string
	json.Unmarshal(mustRPC("eth_chainId", nil), &chainIDHex)
	chainID, _ := new(big.Int).SetString(chainIDHex[2:], 16)
	fmt.Printf("chainID=%d rpc=%s\n", chainID, rpcURL)

	fkeyHex := envOr("KEYED_FAUND_KEY", "")
	if fkeyHex == "" {
		fmt.Println("FAIL: KEYED_FAUND_KEY not set")
		os.Exit(1)
	}
	fkey, err := crypto.ToECDSA(common.FromHex(strings.TrimPrefix(fkeyHex, "0x")))
	if err != nil {
		fmt.Printf("FAIL parse KEYED_FAUND_KEY: %v\n", err)
		os.Exit(1)
	}
	faucet := crypto.PubkeyToAddress(fkey.PublicKey)

	key, _ := crypto.GenerateKey()
	sender := crypto.PubkeyToAddress(key.PublicKey)
	fmt.Printf("sender %s (key %x)\n", sender.Hex(), crypto.FromECDSA(key))

	signer155 := types.NewEIP155Signer(chainID)
	legacyNonce := func(addr common.Address) uint64 {
		var nHex string
		json.Unmarshal(mustRPC("eth_getTransactionCount", []any{addr.Hex(), "latest"}), &nHex)
		n, _ := new(big.Int).SetString(nHex[2:], 16)
		return n.Uint64()
	}
	sendLegacy := func(nonce uint64, to *common.Address, value *big.Int, gas uint64, data []byte) common.Hash {
		tx := types.NewTransaction(nonce, common.Address{}, value, gas, big.NewInt(20e9), data)
		if to != nil {
			tx = types.NewTransaction(nonce, *to, value, gas, big.NewInt(20e9), data)
		}
		signed, err := types.SignTx(tx, signer155, fkey)
		if err != nil {
			fmt.Printf("FAIL sign legacy: %v\n", err)
			os.Exit(1)
		}
		raw, _ := signed.MarshalBinary()
		var h common.Hash
		json.Unmarshal(mustRPC("eth_sendRawTransaction", []any{"0x" + hex.EncodeToString(raw)}), &h)
		return h
	}

	// Fund the sender (1 ETH covers deploys + gas). Wait for the receipt —
	// a later nonce read races reorgs on this network.
	fundHash := sendLegacy(legacyNonce(faucet), &sender, big.NewInt(0).SetUint64(1e18), 250000, nil)
	if rec := waitReceipt(fundHash); rec.Status != 1 {
		fmt.Printf("FAIL: sender funding tx %s status %d\n", fundHash.Hex(), rec.Status)
		os.Exit(1)
	}
	fmt.Printf("funded sender %s\n", sender.Hex())

	// Deploy the helper contracts from the sender (initcode = runtime).
	var nonce uint64 // sender legacy nonce, local tracker
	// fund tx above was signed by the faucet, not the sender; sender nonce starts at 0.
	storeOneCode := []byte{0x60, 0x01, 0x60, 0x00, 0x55, 0x60, 0x00, 0x60, 0x00, 0xf3} // store 1 @ slot 0
	revertCode := []byte{0x60, 0x00, 0x60, 0x00, 0xfd}                                    // always revert
	approvePayCode := []byte{0x60, 0x01, 0x60, 0x00, 0x60, 0x00, 0xaa}                     // APPROVE payment scope

	// mkInit wraps a runtime in a minimal constructor that returns it
	// (PUSH len, PUSH 12, PUSH 0, CODECOPY, PUSH len, PUSH 0, RETURN).
	// Deploying the runtime bytes directly would EXECUTE them as initcode —
	// the reverter would revert and APPROVE errors outside a frame context.
	mkInit := func(runtime []byte) []byte {
		if len(runtime) > 255 {
			fmt.Println("FAIL: runtime too long for simple constructor")
			os.Exit(1)
		}
		init := []byte{0x60, byte(len(runtime)), 0x60, 0x0c, 0x60, 0x00, 0x39, 0x60, byte(len(runtime)), 0x60, 0x00, 0xf3}
		return append(init, runtime...)
	}

	deployFromSender := func(code []byte) common.Address {
		tx := types.NewContractCreation(nonce, big.NewInt(0), 500000, big.NewInt(20e9), code)
		nonce++
		signed, err := types.SignTx(tx, signer155, key)
		if err != nil {
			fmt.Printf("FAIL sign deploy: %v\n", err)
			os.Exit(1)
		}
		raw, _ := signed.MarshalBinary()
		var h common.Hash
		json.Unmarshal(mustRPC("eth_sendRawTransaction", []any{"0x" + hex.EncodeToString(raw)}), &h)
		rec := waitReceipt(h)
		if rec.Status != 1 {
			fmt.Printf("FAIL deploy tx %s status %d\n", h.Hex(), rec.Status)
			os.Exit(1)
		}
		fmt.Printf("deployed code len=%d at %s (tx %s)\n", len(code), rec.ContractAddress.Hex(), h.Hex())
		return rec.ContractAddress
	}

	storerA := deployFromSender(mkInit(storeOneCode))
	storerB := deployFromSender(mkInit(storeOneCode))
	reverter := deployFromSender(mkInit(revertCode))
	approver := deployFromSender(mkInit(approvePayCode))

	// Fund the approver contract so it can pay gas for the sponsored leg.
	// MUST be confirmed before txC: the sponsor upfront check reads the
	// approver balance at block-assembly time; if the funding tx is still
	// pending (or lost to a reorg), every miner silently skips txC forever.
	afHash := sendLegacy(legacyNonce(faucet), &approver, big.NewInt(0).SetUint64(5e17), 250000, nil)
	if rec := waitReceipt(afHash); rec.Status != 1 {
		fmt.Printf("FAIL: approver funding tx %s status %d\n", afHash.Hex(), rec.Status)
		os.Exit(1)
	}
	fmt.Printf("funded approver %s with 0.5 ETH\n", approver.Hex())

	bogota := types.NewBogotaSigner(chainID)
	// NonceKeys nil = legacy nonce domain: the pool orders against the sender
	// account nonce (NonceSeq carries it), NOT the nonce manager. A NonceKeys
	// list of [0] is a *keyed* domain whose manager slot starts at 0 and is
	// independent of the account nonce (EIP-8250).
	frameNonce := func() uint64 {
		n := legacyNonce(sender)
		fmt.Printf("sender account nonce = %d\n", n)
		return n
	}
	submitFrame := func(ftx *types.FrameTx) common.Hash {
		signed, err := types.SignFrameTx(types.NewTx(ftx), bogota, key)
		if err != nil {
			fmt.Printf("FAIL sign frame: %v\n", err)
			os.Exit(1)
		}
		raw, _ := signed.MarshalBinary()
		var h common.Hash
		json.Unmarshal(mustRPC("eth_sendRawTransaction", []any{"0x" + hex.EncodeToString(raw)}), &h)
		return h
	}
	storage0 := func(addr common.Address) common.Hash {
		var s string
		json.Unmarshal(mustRPC("eth_getStorageAt", []any{addr.Hex(), "0x0", "latest"}), &s)
		return common.HexToHash(s)
	}
	// balanceAt reads at an explicit block so accounting deltas are anchored
	// to the tx's canonical block (a "latest" read races sibling txs and
	// reorgs — measured firsthand: two txs landed in one block).
	balanceAt := func(addr common.Address, blockNum uint64) *big.Int {
		var bHex string
		json.Unmarshal(mustRPC("eth_getBalance", []any{addr.Hex(), fmt.Sprintf("0x%x", blockNum)}), &bHex)
		b, _ := new(big.Int).SetString(bHex[2:], 16)
		return b
	}

	// --- scenario A+B: atomic batch failure/revert + gas accounting --------
	fmt.Println("\n=== A: atomic batch failure/revert ===")
	txA := &types.FrameTx{
		ChainID:  uint256.MustFromBig(chainID),
		NonceSeq: frameNonce(),
		Sender:   sender,
		Frames: []types.Frame{
			// VERIFY first: sender EOA default code approves execution+payment.
			{Mode: types.FrameModeVerify, Flags: 3, Target: nil, GasLimit: 100000},
			// Atomic batch: storer then reverter — batch must roll back and
			// the trailing non-atomic frame must be skipped. Amsterdam
			// cold-SSTORE slot creation costs 3000+10000 regular +
			// 64*1530 = 97,920 state gas (~111k total), so the storer
			// frames need generous limits.
			{Mode: types.FrameModeSender, Flags: types.FrameFlagAtomicBatch, Target: &storerA, GasLimit: 250000},
			{Mode: types.FrameModeSender, Flags: types.FrameFlagAtomicBatch, Target: &reverter, GasLimit: 100000},
			{Mode: types.FrameModeSender, Target: &storerB, GasLimit: 250000},
		},
		GasTipCap:  uint256.NewInt(1e9),
		GasFeeCap:  uint256.NewInt(20e9), // sponsor upfront check = gasLimit x feeCap; keep small
		BlobFeeCap: new(uint256.Int),
	}
	hA := submitFrame(txA)
	fmt.Printf("submitted atomic-batch frame tx %s\n", hA.Hex())
	recA := waitReceipt(hA)
	fmt.Printf("mined in block %d status=%d gasUsed=%d effGP=%d payer=%v\n",
		recA.BlockNumber, recA.Status, recA.GasUsed, recA.EffectiveGP, recA.Payer)

	want := []uint8{1, 1, 0, 2} // ok, ok, failed, skipped
	if len(recA.FrameReceipts) != len(want) {
		fail("frame receipt count: got %d want %d", len(recA.FrameReceipts), len(want))
	} else {
		for i, w := range want {
			fr := recA.FrameReceipts[i]
			if uint8(fr.Status) != w {
				fail("frame %d status: got %d want %d", i, fr.Status, w)
			} else {
				fmt.Printf("frame %d status=%d gasUsed=%d\n", i, fr.Status, fr.GasUsed)
			}
			if w == 2 && fr.GasUsed != 0 {
				fail("skipped frame %d gasUsed: got %d want 0", i, fr.GasUsed)
			}
		}
	}
	if got := storage0(storerA); got != (common.Hash{}) {
		fail("storerA slot0 not rolled back: %s", got.Hex())
	} else {
		fmt.Println("storerA slot0 = 0 (atomic write rolled back) OK")
	}
	if got := storage0(storerB); got != (common.Hash{}) {
		fail("storerB slot0 executed despite skip: %s", got.Hex())
	} else {
		fmt.Println("storerB slot0 = 0 (skipped frame did not run) OK")
	}

	fmt.Println("\n=== B: gas/payment accounting ===")
	if recA.Payer == nil || *recA.Payer != sender {
		fail("payer: got %v want sender %s", recA.Payer, sender.Hex())
	} else {
		fmt.Printf("payer = sender %s OK\n", recA.Payer.Hex())
	}
	// Anchor both balance reads to the tx's own block. The delta must cover
	// EVERY tx from the sender in that block — reorgs can re-include sibling
	// txs (e.g. an earlier deploy) into the same block as the target tx.
	balBefore := balanceAt(sender, uint64(recA.BlockNumber)-1)
	balAfter := balanceAt(sender, uint64(recA.BlockNumber))
	{
		var blk struct {
			Transactions []struct {
				Hash string `json:"hash"`
				From string `json:"from"`
			} `json:"transactions"`
		}
		raw := mustRPC("eth_getBlockByNumber", []any{fmt.Sprintf("0x%x", uint64(recA.BlockNumber)), true})
		json.Unmarshal(raw, &blk)
		total := new(big.Int)
		for _, tx := range blk.Transactions {
			if !strings.EqualFold(tx.From, sender.Hex()) {
				continue
			}
			var r struct {
				GasUsed         hexInt `json:"gasUsed"`
				EffectiveGP     hexInt `json:"effectiveGasPrice"`
			}
			json.Unmarshal(mustRPC("eth_getTransactionReceipt", []any{tx.Hash}), &r)
			total.Add(total, new(big.Int).Mul(new(big.Int).SetUint64(uint64(r.GasUsed)), new(big.Int).SetUint64(uint64(r.EffectiveGP))))
		}
		delta := new(big.Int).Sub(balBefore, balAfter)
		if delta.Cmp(total) != 0 {
			fail("sender balance delta %s != sum of sender txs in block (%s)", delta, total)
		} else {
			fmt.Printf("sender paid exactly sum(sender txs in block) = %s wei OK\n", total)
		}
	}
	cost := new(big.Int).Mul(new(big.Int).SetUint64(uint64(recA.GasUsed)), new(big.Int).SetUint64(uint64(recA.EffectiveGP)))
	wantBal := new(big.Int).Sub(balBefore, cost)
	if balAfter.Cmp(wantBal) != 0 {
		// Not a hard failure if siblings were counted above; informational.
		fmt.Printf("note: tx-only delta mismatch vs block-anchored balance (sibling txs in block): got %s want %s\n", balAfter, wantBal)
	}

	// --- scenario C: sponsored payment --------------------------------------
	fmt.Println("\n=== C: sponsored payment ===")
	// Sender approves execution only (VERIFY flags=2 against its default
	// code); the approver contract approves payment scope (flags=1).
	balApproverC := balanceAt(approver, uint64(recA.BlockNumber))
	txC := &types.FrameTx{
		ChainID:  uint256.MustFromBig(chainID),
		NonceSeq: frameNonce(),
		Sender:   sender,
		Frames: []types.Frame{
			{Mode: types.FrameModeVerify, Flags: 2, Target: nil, GasLimit: 100000},
			{Mode: types.FrameModeVerify, Flags: 1, Target: &approver, GasLimit: 100000},
			{Mode: types.FrameModeSender, Target: &storerA, GasLimit: 250000},
		},
		GasTipCap:  uint256.NewInt(1e9),
		GasFeeCap:  uint256.NewInt(20e9), // sponsor upfront check = gasLimit x feeCap; keep small
		BlobFeeCap: new(uint256.Int),
	}
	hC := submitFrame(txC)
	fmt.Printf("submitted sponsored frame tx %s\n", hC.Hex())
	recC := waitReceipt(hC)
	fmt.Printf("mined in block %d status=%d gasUsed=%d effGP=%d payer=%v\n",
		recC.BlockNumber, recC.Status, recC.GasUsed, recC.EffectiveGP, recC.Payer)

	if recC.Status != 1 {
		fail("sponsored tx status: got %d want 1", recC.Status)
	}
	if recC.Payer == nil || *recC.Payer != approver {
		fail("sponsored payer: got %v want approver %s", recC.Payer, approver.Hex())
	} else {
		fmt.Printf("payer = approver %s OK\n", recC.Payer.Hex())
	}
	costC := new(big.Int).Mul(new(big.Int).SetUint64(uint64(recC.GasUsed)), new(big.Int).SetUint64(uint64(recC.EffectiveGP)))
	if d := new(big.Int).Sub(balApproverC, balanceAt(approver, uint64(recC.BlockNumber))); d.Cmp(costC) != 0 {
		fail("approver paid %s, want exactly %s", d, costC)
	} else {
		fmt.Printf("approver balance delta = %s wei (gas) OK\n", costC)
	}
	// Sender must not pay for the sponsored tx: delta across its block must
	// equal the sum of gas paid by SENDER-keyed txs in that block (the
	// sponsored tx's payer is the approver, so it contributes 0).
	{
		var blk struct {
			Transactions []struct {
				Hash string `json:"hash"`
				From string `json:"from"`
			} `json:"transactions"`
		}
		raw := mustRPC("eth_getBlockByNumber", []any{fmt.Sprintf("0x%x", uint64(recC.BlockNumber)), true})
		json.Unmarshal(raw, &blk)
		total := new(big.Int)
		for _, tx := range blk.Transactions {
			if !strings.EqualFold(tx.From, sender.Hex()) {
				continue
			}
			var r struct {
				Payer       *common.Address `json:"payer"`
				GasUsed     hexInt          `json:"gasUsed"`
				EffectiveGP hexInt          `json:"effectiveGasPrice"`
			}
			json.Unmarshal(mustRPC("eth_getTransactionReceipt", []any{tx.Hash}), &r)
			if r.Payer != nil && strings.EqualFold(r.Payer.Hex(), sender.Hex()) {
				total.Add(total, new(big.Int).Mul(new(big.Int).SetUint64(uint64(r.GasUsed)), new(big.Int).SetUint64(uint64(r.EffectiveGP))))
			}
		}
		delta := new(big.Int).Sub(balanceAt(sender, uint64(recC.BlockNumber)-1), balanceAt(sender, uint64(recC.BlockNumber)))
		if delta.Cmp(total) != 0 || total.Sign() != 0 {
			fail("sender paid %s across sponsored block (want 0)", delta)
		} else {
			fmt.Println("sender paid nothing for the sponsored tx OK")
		}
	}
	if got := storage0(storerA); got.Big().Cmp(big.NewInt(1)) != 0 {
		fail("storerA slot0 after sponsored frame: got %s want 0x01", got.Hex())
	} else {
		fmt.Println("storerA slot0 = 1 (sponsored frame executed) OK")
	}

	if failures > 0 {
		fmt.Printf("\nPHASE3 E2E FAILED (%d failures)\n", failures)
		os.Exit(1)
	}
	fmt.Println("\nPHASE3 E2E OK")
}

