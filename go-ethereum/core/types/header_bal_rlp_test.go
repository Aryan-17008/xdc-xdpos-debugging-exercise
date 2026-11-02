package types

import (
	"bytes"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/rlp"
)

// Regression test for the stale gen_header_rlp.go bug: BlockAccessListHash
// was added to Header but the generated RLP encoder was not regenerated, so
// every encode silently dropped the field (hegota-20118 multi-sealer run,
// 2026-10-31: minted blocks carried the hash in memory but wire/DB copies
// lost it -> "block access list hash not set in header" on import).
func TestHeaderRLPBlockAccessListHashRoundTrip(t *testing.T) {
	balHash := common.HexToHash("0x93d9228a48170fe61b0c1eaceea78d0abcfa79d6271bff6a1")
	mkHeader := func() *Header {
		zero64 := uint64(0)
		return &Header{
			ParentHash:    common.HexToHash("0x01"),
			UncleHash:     EmptyUncleHash,
			Coinbase:      common.HexToAddress("0x02"),
			Root:          common.HexToHash("0x03"),
			TxHash:        EmptyTxsHash,
			ReceiptHash:   EmptyReceiptsHash,
			Difficulty:    big.NewInt(1),
			Number:        big.NewInt(1),
			GasLimit:      1000,
			GasUsed:       500,
			Time:          12345,
			Extra:         []byte{0x01},
			MixDigest:     common.HexToHash("0x04"),
			Nonce:         EncodeNonce(0),
			BaseFee:       big.NewInt(1),
			BlobGasUsed:   &zero64,
			ExcessBlobGas: &zero64,
		}
	}

	// Amsterdam header: field must survive encode -> decode.
	h := mkHeader()
	h.BlockAccessListHash = &balHash
	var buf bytes.Buffer
	if err := rlp.Encode(&buf, h); err != nil {
		t.Fatalf("encode: %v", err)
	}
	var dec Header
	if err := rlp.DecodeBytes(buf.Bytes(), &dec); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if dec.BlockAccessListHash == nil {
		t.Fatal("BlockAccessListHash lost in RLP round trip")
	}
	if *dec.BlockAccessListHash != balHash {
		t.Fatalf("hash mismatch: got %x want %x", *dec.BlockAccessListHash, balHash)
	}

	// Legacy header (nil field): encoding must truncate the trailing optional
	// and decoding must leave the field nil (backwards compatibility).
	legacy := mkHeader()
	var lbuf bytes.Buffer
	if err := rlp.Encode(&lbuf, legacy); err != nil {
		t.Fatalf("legacy encode: %v", err)
	}
	if bytes.Contains(lbuf.Bytes(), balHash.Bytes()) {
		t.Fatal("legacy encoding unexpectedly contains a BAL hash")
	}
	var ldec Header
	if err := rlp.DecodeBytes(lbuf.Bytes(), &ldec); err != nil {
		t.Fatalf("legacy decode: %v", err)
	}
	if ldec.BlockAccessListHash != nil {
		t.Fatal("legacy header unexpectedly decoded with BlockAccessListHash")
	}
}
