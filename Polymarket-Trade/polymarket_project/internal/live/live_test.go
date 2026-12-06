package live

import (
	"encoding/hex"
	"math/big"
	"strings"
	"testing"

	"github.com/shopspring/decimal"
)

func TestEIP712OrderV2SignAndRecover(t *testing.T) {
	// Well-known Hardhat/Foundry test private key #0 (public test vector, NEVER real funds!)
	const testPrivKey = "ac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80"
	const expectedAddr = "0xf39fd6e51aad88f6f4ce6ab8827279cfffb92266"

	signer, err := NewSigner(testPrivKey)
	if err != nil {
		t.Fatalf("NewSigner failed: %v", err)
	}
	if signer.Address() != expectedAddr {
		t.Fatalf("expected address %s, got %s", expectedAddr, signer.Address())
	}

	// Sign V2 NegRisk BUY order
	order, digest, err := signer.BuildAndSignOrder(OrderBuildParams{
		TokenID:         "21742633143463906290569050155826241533067272736897614950488156847949938836455",
		Side:            "buy",
		Price:           decimal.New(48, -2),
		Shares:          decimal.NewFromInt(10),
		NegRisk:         true,
		ExchangeVersion: "2",
		Salt:            big.NewInt(123456789),
		TimestampMS:     1765000000000,
	})
	if err != nil {
		t.Fatalf("BuildAndSignOrder V2 failed: %v", err)
	}
	if order.MakerAmount != "4800000" || order.TakerAmount != "10000000" {
		t.Fatalf("expected 6-dec maker=4800000 taker=10000000, got maker=%s taker=%s", order.MakerAmount, order.TakerAmount)
	}

	recovered, err := RecoverAddress(digest, order.Signature)
	if err != nil {
		t.Fatalf("RecoverAddress failed: %v", err)
	}
	if recovered != expectedAddr {
		t.Fatalf("EIP-712 recovered signer mismatch: want %s, got %s", expectedAddr, recovered)
	}

	// Sign V1 Legacy SELL order as well
	orderV1, digestV1, err := signer.BuildAndSignOrder(OrderBuildParams{
		TokenID:         "123456789",
		Side:            "sell",
		Price:           decimal.New(65, -2),
		Shares:          decimal.NewFromInt(5),
		NegRisk:         false,
		ExchangeVersion: "1",
		Salt:            big.NewInt(987654321),
	})
	if err != nil {
		t.Fatalf("BuildAndSignOrder V1 failed: %v", err)
	}
	if orderV1.MakerAmount != "5000000" || orderV1.TakerAmount != "3250000" {
		t.Fatalf("unexpected V1 sell amounts: maker=%s taker=%s", orderV1.MakerAmount, orderV1.TakerAmount)
	}
	recV1, err := RecoverAddress(digestV1, orderV1.Signature)
	if err != nil || recV1 != expectedAddr {
		t.Fatalf("V1 recovery failed: rec=%s err=%v", recV1, err)
	}
}

func TestL2HMACHeaders(t *testing.T) {
	// Standard base64-URL secret test
	secret := "c2VjcmV0X2tleV90ZXN0XzEyMzQ1Njc4OTA="
	hdrs, err := BuildL2Headers("api-key-1", secret, "pass-1", "0xf39fd6e51aad88f6f4ce6ab8827279cfffb92266",
		"POST", "/order", `{"a":1}`, 1700000000)
	if err != nil {
		t.Fatalf("BuildL2Headers failed: %v", err)
	}
	if hdrs["POLY_TIMESTAMP"] != "1700000000" || hdrs["POLY_API_KEY"] != "api-key-1" {
		t.Fatalf("unexpected headers: %+v", hdrs)
	}
	if strings.ContainsAny(hdrs["POLY_SIGNATURE"], "+/") {
		t.Fatalf("expected Base64-URL safe signature without + or /, got %s", hdrs["POLY_SIGNATURE"])
	}
}

func TestCTFAndNegRiskABIEncoders(t *testing.T) {
	cond := "0x1111111111111111111111111111111111111111111111111111111111111111"
	mergeData, err := EncodeCTFMergePositions(cond, decimal.NewFromInt(10))
	if err != nil {
		t.Fatalf("EncodeCTFMergePositions failed: %v", err)
	}
	// 4 byte selector + 8 * 32 byte words = 260 bytes; known Gnosis CTF mergePositions selector = 0x9e7212ad
	if len(mergeData) != 260 {
		t.Fatalf("expected 260 bytes for CTF mergePositions, got %d", len(mergeData))
	}
	if got := hex.EncodeToString(mergeData[:4]); got != "9e7212ad" {
		t.Fatalf("expected canonical Gnosis CTF mergePositions selector 9e7212ad, got %s", got)
	}

	convData, err := EncodeNegRiskConvertPositions(cond, big.NewInt(0b0101), decimal.NewFromInt(5))
	if err != nil {
		t.Fatalf("EncodeNegRiskConvertPositions failed: %v", err)
	}
	if len(convData) != 4+3*32 {
		t.Fatalf("expected 100 bytes for convertPositions, got %d", len(convData))
	}
}
