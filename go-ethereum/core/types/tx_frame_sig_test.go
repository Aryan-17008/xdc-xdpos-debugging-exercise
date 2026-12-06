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

package types

import (
	"bytes"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/params"
	"github.com/holiman/uint256"
)

// frameSigTestTx builds a minimal legacy-nonce frame transaction for signing
// tests: one SENDER-mode value-transfer frame to the sender itself.
func frameSigTestTx(chainID *big.Int, sender common.Address) *Transaction {
	return NewTx(&FrameTx{
		ChainID:    uint256.MustFromBig(chainID),
		NonceKeys:  nil,
		NonceSeq:   7,
		Sender:     sender,
		Frames:     []Frame{{Mode: FrameModeSender, GasLimit: 21000, Value: uint256.NewInt(1)}},
		GasTipCap:  uint256.NewInt(1),
		GasFeeCap:  uint256.NewInt(1000),
		BlobFeeCap: new(uint256.Int),
	})
}

func TestSignFrameTxAppendsValidSignature(t *testing.T) {
	key, err := crypto.GenerateKey()
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	sender := crypto.PubkeyToAddress(key.PublicKey)
	signer := NewBogotaSigner(big.NewInt(8141))

	tx := frameSigTestTx(signer.ChainID(), sender)
	signed, err := SignFrameTx(tx, signer, key)
	if err != nil {
		t.Fatalf("SignFrameTx: %v", err)
	}
	if signed.Type() != FrameTxType {
		t.Fatalf("type mismatch: got %d", signed.Type())
	}
	ftx := signed.GetFrameTx()
	if ftx == nil {
		t.Fatal("GetFrameTx returned nil")
	}
	if len(ftx.Signatures) != 1 {
		t.Fatalf("signature count: got %d want 1", len(ftx.Signatures))
	}
	sig := ftx.Signatures[0]
	if sig.Scheme != SignatureSchemeSecp256k1 {
		t.Fatalf("scheme: got %d want %d", sig.Scheme, SignatureSchemeSecp256k1)
	}
	if sig.Signer != sender {
		t.Fatalf("signer: got %s want %s", sig.Signer, sender)
	}
	if len(sig.Msg) != 0 {
		t.Fatalf("msg: got %d bytes want empty (canonical sig hash binding)", len(sig.Msg))
	}
	// The appended signature must verify against the canonical frame sig hash.
	if err := ValidateFrameTxSignatures(ftx, ftx.SigHash(signer.ChainID())); err != nil {
		t.Fatalf("ValidateFrameTxSignatures: %v", err)
	}
	// Sender recovery for frame txs returns the explicit sender.
	got, err := Sender(signer, signed)
	if err != nil {
		t.Fatalf("Sender: %v", err)
	}
	if got != sender {
		t.Fatalf("recovered sender: got %s want %s", got, sender)
	}
	// Signing must not mutate the original transaction.
	if orig := tx.GetFrameTx(); len(orig.Signatures) != 0 {
		t.Fatalf("original tx mutated: %d signatures", len(orig.Signatures))
	}
}

func TestSignFrameTxSponsorThenSender(t *testing.T) {
	// Two-party flow: the signature list's entries (scheme, signer, msg) and
	// empty-msg signature byte lengths are fixed before signing. Both parties
	// are registered as entries first with 65-byte placeholders, then each
	// wallet signs in any order: filling signature bytes does not change the
	// hash because empty-msg entries commit only to the byte length.
	sponsorKey, _ := crypto.GenerateKey()
	senderKey, _ := crypto.GenerateKey()
	sender := crypto.PubkeyToAddress(senderKey.PublicKey)
	sponsor := crypto.PubkeyToAddress(sponsorKey.PublicKey)
	signer := NewBogotaSigner(big.NewInt(8141))

	tx := frameSigTestTx(signer.ChainID(), sender)
	// Register both parties' entries before any signing.
	ftx := tx.GetFrameTx()
	ftx.Signatures = []TxSignature{
		{Scheme: SignatureSchemeSecp256k1, Signer: sponsor, Signature: make([]byte, signatureLengthSecp256k1)},
		{Scheme: SignatureSchemeSecp256k1, Signer: sender, Signature: make([]byte, signatureLengthSecp256k1)},
	}

	sponsored, err := SignFrameTx(tx, signer, sponsorKey)
	if err != nil {
		t.Fatalf("sponsor SignFrameTx: %v", err)
	}
	double, err := SignFrameTx(sponsored, signer, senderKey)
	if err != nil {
		t.Fatalf("sender SignFrameTx: %v", err)
	}
	got := double.GetFrameTx()
	if len(got.Signatures) != 2 {
		t.Fatalf("signature count: got %d want 2 (both placeholders filled in place)", len(got.Signatures))
	}
	// Placeholders must be filled, not duplicated: entry slots are stable.
	if got.Signatures[0].Signer != sponsor || len(got.Signatures[0].Signature) == 0 {
		t.Fatal("sponsor placeholder entry not filled in place")
	}
	if got.Signatures[1].Signer != sender || len(got.Signatures[1].Signature) == 0 {
		t.Fatal("sender placeholder entry not filled in place")
	}
	if err := ValidateFrameTxSignatures(got, got.SigHash(signer.ChainID())); err != nil {
		t.Fatalf("both signatures must verify after append: %v", err)
	}
}

func TestSignFrameTxRejectsNonFrameTx(t *testing.T) {
	key, _ := crypto.GenerateKey()
	signer := NewBogotaSigner(big.NewInt(8141))
	legacy := NewTx(&LegacyTx{Nonce: 0, GasPrice: big.NewInt(1), Gas: 21000, Value: big.NewInt(0)})
	if _, err := SignFrameTx(legacy, signer, key); err == nil {
		t.Fatal("expected error signing non-frame tx with SignFrameTx")
	}
}

func TestFrameTxSigHashCommitsEmptyMsgSignatureLength(t *testing.T) {
	chainID := big.NewInt(8141)
	key, _ := crypto.GenerateKey()
	sender := crypto.PubkeyToAddress(key.PublicKey)
	tx := frameSigTestTx(chainID, sender).GetFrameTx()
	tx.Signatures = []TxSignature{{
		Scheme:    SignatureSchemeSecp256k1,
		Signer:    sender,
		Signature: make([]byte, signatureLengthSecp256k1),
	}}

	original := tx.SigHash(chainID)
	mutated := tx.copy().(*FrameTx)
	mutated.Signatures[0].Signature = bytes.Repeat([]byte{0xff}, signatureLengthSecp256k1)
	if got := mutated.SigHash(chainID); got != original {
		t.Fatal("empty-msg signature bytes must be elided from the sig hash")
	}

	shorter := tx.copy().(*FrameTx)
	shorter.Signatures[0].Signature = make([]byte, signatureLengthSecp256k1-1)
	if got := shorter.SigHash(chainID); got == original {
		t.Fatal("empty-msg signature length must be committed to by the sig hash")
	}
}

func TestFrameTxCalldataGasPricesEmptyMsgSignatureByLength(t *testing.T) {
	tx := frameSigTestTx(big.NewInt(8141), common.Address{}).GetFrameTx()
	tx.Signatures = []TxSignature{{
		Scheme:    SignatureSchemeArbitrary,
		Signature: make([]byte, 65),
	}}

	base, err := tx.CalldataGas()
	if err != nil {
		t.Fatalf("CalldataGas: %v", err)
	}
	sameLength := tx.copy().(*FrameTx)
	sameLength.Signatures[0].Signature = bytes.Repeat([]byte{0xff}, 65)
	got, err := sameLength.CalldataGas()
	if err != nil {
		t.Fatalf("CalldataGas: %v", err)
	}
	if got != base {
		t.Fatalf("empty-msg signature byte pattern changed gas: got %d want %d", got, base)
	}

	longer := tx.copy().(*FrameTx)
	longer.Signatures[0].Signature = make([]byte, 66)
	got, err = longer.CalldataGas()
	if err != nil {
		t.Fatalf("CalldataGas: %v", err)
	}
	if want := base + params.TxCostFloorPerToken7976; got != want {
		t.Fatalf("one extra empty-msg signature byte: got %d want %d", got, want)
	}
}
