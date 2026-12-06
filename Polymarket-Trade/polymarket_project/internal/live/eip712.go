package live

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/decred/dcrd/dcrec/secp256k1/v4"
	secp_ecdsa "github.com/decred/dcrd/dcrec/secp256k1/v4/ecdsa"
	"github.com/shopspring/decimal"
	"golang.org/x/crypto/sha3"
)

const (
	PolygonChainID = 137

	// CLOB V2 Exchange Contracts (Polygon Mainnet)
	CTFExchangeV2        = "0xE111180000d2663C0091e4f400237545B87B996B"
	NegRiskCTFExchangeV2 = "0xe2222d279d744050d28e00520010520000310F59"

	// CLOB V1 Legacy Exchange Contracts (Polygon Mainnet)
	CTFExchangeV1        = "0x4bFb41d5B3570DeFd03C39a9A4D8dE6Bd8B8982E"
	NegRiskCTFExchangeV1 = "0xC5d563A36AE78145C45a50134d48A1215220f80a"

	ZeroAddress = "0x0000000000000000000000000000000000000000"
	ZeroBytes32 = "0x0000000000000000000000000000000000000000000000000000000000000000"
)

var (
	domainTypeHash = keccak256([]byte("EIP712Domain(string name,string version,uint256 chainId,address verifyingContract)"))
	orderV2Type    = keccak256([]byte("Order(uint256 salt,address maker,address signer,uint256 tokenId,uint256 makerAmount,uint256 takerAmount,uint8 side,uint8 signatureType,uint256 timestamp,bytes32 metadata,bytes32 builder)"))
	orderV1Type    = keccak256([]byte("Order(uint256 salt,address maker,address signer,address taker,uint256 tokenId,uint256 makerAmount,uint256 takerAmount,uint256 expiration,uint256 nonce,uint256 feeRateBps,uint8 side,uint8 signatureType)"))
	nameHash       = keccak256([]byte("Polymarket CTF Exchange"))
	scale1e6       = decimal.NewFromInt(1_000_000)
)

// Signer holds a parsed Polygon secp256k1 private key and derived Ethereum address.
type Signer struct {
	privKey *secp256k1.PrivateKey
	address string // lowercase 0x...
}

// NewSigner parses a 32-byte hex private key (with or without 0x prefix).
func NewSigner(privHex string) (*Signer, error) {
	clean := strings.TrimPrefix(strings.TrimSpace(privHex), "0x")
	clean = strings.TrimPrefix(clean, "0X")
	raw, err := hex.DecodeString(clean)
	if err != nil || len(raw) != 32 {
		return nil, errors.New("invalid 32-byte hex private key")
	}
	pk := secp256k1.PrivKeyFromBytes(raw)
	addr := pubKeyToAddress(pk.PubKey())
	return &Signer{privKey: pk, address: addr}, nil
}

func (s *Signer) Address() string { return s.address }

// SignedOrder represents a signed Polymarket CLOB order ready for POST /order or POST /orders.
type SignedOrder struct {
	Salt          string `json:"salt"`
	Maker         string `json:"maker"`
	Signer        string `json:"signer"`
	Taker         string `json:"taker,omitempty"`
	TokenID       string `json:"tokenId"`
	MakerAmount   string `json:"makerAmount"`
	TakerAmount   string `json:"takerAmount"`
	Expiration    string `json:"expiration,omitempty"`
	Nonce         string `json:"nonce,omitempty"`
	FeeRateBps    string `json:"feeRateBps,omitempty"`
	Side          uint8  `json:"side"` // 0=BUY, 1=SELL
	SignatureType uint8  `json:"signatureType"`
	Timestamp     string `json:"timestamp,omitempty"`
	Metadata      string `json:"metadata,omitempty"`
	Builder       string `json:"builder,omitempty"`
	Signature     string `json:"signature"`
}

// OrderBuildParams specifies logical order economics before 6-decimal fixed-point encoding & EIP-712 signing.
type OrderBuildParams struct {
	TokenID         string
	Side            string // "buy" or "sell"
	Price           decimal.Decimal
	Shares          decimal.Decimal
	NegRisk         bool
	ExchangeVersion string // "2" or "1"
	FunderAddress   string
	SignatureType   uint8
	FeeRateBps      uint64 // V1 only
	Salt            *big.Int
	TimestampMS     int64
}

// BuildAndSignOrder constructs an exact 6-decimal Polymarket CLOB order and signs its EIP-712 digest.
func (s *Signer) BuildAndSignOrder(p OrderBuildParams) (SignedOrder, [32]byte, error) {
	var zeroHash [32]byte
	if !p.Price.IsPositive() || !p.Shares.IsPositive() {
		return SignedOrder{}, zeroHash, errors.New("price and shares must be positive")
	}
	tokenInt, ok := new(big.Int).SetString(strings.TrimSpace(p.TokenID), 10)
	if !ok || tokenInt.Sign() <= 0 {
		return SignedOrder{}, zeroHash, fmt.Errorf("invalid uint256 tokenId %q", p.TokenID)
	}

	var sideCode uint8
	var makerAmtDec, takerAmtDec decimal.Decimal
	switch strings.ToLower(p.Side) {
	case "buy":
		sideCode = 0
		// BUY: maker provides USDC (shares * price), receives outcome tokens (shares).
		makerAmtDec = p.Shares.Mul(p.Price).Mul(scale1e6).Round(0)
		takerAmtDec = p.Shares.Mul(scale1e6).Round(0)
	case "sell":
		sideCode = 1
		// SELL: maker provides outcome tokens (shares), receives USDC (shares * price).
		makerAmtDec = p.Shares.Mul(scale1e6).Round(0)
		takerAmtDec = p.Shares.Mul(p.Price).Mul(scale1e6).Round(0)
	default:
		return SignedOrder{}, zeroHash, fmt.Errorf("invalid side %q", p.Side)
	}

	makerInt := makerAmtDec.BigInt()
	takerInt := takerAmtDec.BigInt()
	salt := p.Salt
	if salt == nil {
		salt = randomSalt()
	}
	makerAddr := p.FunderAddress
	if makerAddr == "" {
		makerAddr = s.address
	}
	tsMS := p.TimestampMS
	if tsMS <= 0 {
		tsMS = time.Now().UnixMilli()
	}
	ver := p.ExchangeVersion
	if ver != "1" {
		ver = "2"
	}

	contract := verifyingContract(ver, p.NegRisk)
	domainSep, err := buildDomainSeparator(ver, contract)
	if err != nil {
		return SignedOrder{}, zeroHash, err
	}

	var structHash [32]byte
	var order SignedOrder
	if ver == "2" {
		metaBytes, _ := hex32(ZeroBytes32)
		builderBytes, _ := hex32(ZeroBytes32)
		structHash, err = hashOrderV2(salt, makerAddr, s.address, tokenInt, makerInt, takerInt,
			sideCode, p.SignatureType, big.NewInt(tsMS), metaBytes, builderBytes)
		if err != nil {
			return SignedOrder{}, zeroHash, err
		}
		order = SignedOrder{
			Salt:          salt.String(),
			Maker:         makerAddr,
			Signer:        s.address,
			TokenID:       tokenInt.String(),
			MakerAmount:   makerInt.String(),
			TakerAmount:   takerInt.String(),
			Side:          sideCode,
			SignatureType: p.SignatureType,
			Timestamp:     fmt.Sprintf("%d", tsMS),
			Metadata:      ZeroBytes32,
			Builder:       ZeroBytes32,
		}
	} else {
		structHash, err = hashOrderV1(salt, makerAddr, s.address, ZeroAddress, tokenInt, makerInt, takerInt,
			big.NewInt(0), big.NewInt(0), big.NewInt(int64(p.FeeRateBps)), sideCode, p.SignatureType)
		if err != nil {
			return SignedOrder{}, zeroHash, err
		}
		order = SignedOrder{
			Salt:          salt.String(),
			Maker:         makerAddr,
			Signer:        s.address,
			Taker:         ZeroAddress,
			TokenID:       tokenInt.String(),
			MakerAmount:   makerInt.String(),
			TakerAmount:   takerInt.String(),
			Expiration:    "0",
			Nonce:         "0",
			FeeRateBps:    fmt.Sprintf("%d", p.FeeRateBps),
			Side:          sideCode,
			SignatureType: p.SignatureType,
		}
	}

	// EIP-712 final digest: keccak256("\x19\x01" || domainSeparator || structHash)
	buf := make([]byte, 2+32+32)
	buf[0], buf[1] = 0x19, 0x01
	copy(buf[2:34], domainSep[:])
	copy(buf[34:66], structHash[:])
	digest := keccak256(buf)

	sigHex, err := s.SignDigest(digest)
	if err != nil {
		return SignedOrder{}, zeroHash, err
	}
	order.Signature = sigHex
	return order, digest, nil
}

// SignDigest produces a 65-byte Ethereum ECDSA signature (0x + r(32) + s(32) + v(1), v in {27, 28}).
func (s *Signer) SignDigest(digest [32]byte) (string, error) {
	// SignCompact produces [recoveryFlag(27+recID) || R(32) || S(32)] with canonical low-S.
	compact := secp_ecdsa.SignCompact(s.privKey, digest[:], false)
	if len(compact) != 65 {
		return "", errors.New("unexpected compact signature length")
	}
	ethSig := make([]byte, 65)
	copy(ethSig[0:64], compact[1:65])
	ethSig[64] = compact[0] // 27 or 28 (uncompressed flag)
	return "0x" + hex.EncodeToString(ethSig), nil
}

// RecoverAddress recovers the lowercase Ethereum signer address from an EIP-712 digest and 65-byte hex signature.
func RecoverAddress(digest [32]byte, sigHex string) (string, error) {
	clean := strings.TrimPrefix(strings.TrimSpace(sigHex), "0x")
	sig, err := hex.DecodeString(clean)
	if err != nil || len(sig) != 65 {
		return "", errors.New("invalid 65-byte signature")
	}
	v := sig[64]
	if v < 27 {
		v += 27
	}
	compact := make([]byte, 65)
	compact[0] = v
	copy(compact[1:65], sig[0:64])
	pub, _, err := secp_ecdsa.RecoverCompact(compact, digest[:])
	if err != nil {
		return "", err
	}
	return pubKeyToAddress(pub), nil
}

func verifyingContract(version string, negRisk bool) string {
	if version == "1" {
		if negRisk {
			return NegRiskCTFExchangeV1
		}
		return CTFExchangeV1
	}
	if negRisk {
		return NegRiskCTFExchangeV2
	}
	return CTFExchangeV2
}

func buildDomainSeparator(version, contract string) ([32]byte, error) {
	addrWord, err := encodeAddressWord(contract)
	if err != nil {
		return [32]byte{}, err
	}
	verHash := keccak256([]byte(version))
	buf := make([]byte, 0, 32*5)
	buf = append(buf, domainTypeHash[:]...)
	buf = append(buf, nameHash[:]...)
	buf = append(buf, verHash[:]...)
	buf = append(buf, encodeUint256Word(big.NewInt(PolygonChainID))...)
	buf = append(buf, addrWord...)
	return keccak256(buf), nil
}

func hashOrderV2(
	salt *big.Int, maker, signer string, tokenID, makerAmt, takerAmt *big.Int,
	side, sigType uint8, timestamp *big.Int, metadata, builder [32]byte,
) ([32]byte, error) {
	makerW, err := encodeAddressWord(maker)
	if err != nil {
		return [32]byte{}, err
	}
	signerW, err := encodeAddressWord(signer)
	if err != nil {
		return [32]byte{}, err
	}
	buf := make([]byte, 0, 32*12)
	buf = append(buf, orderV2Type[:]...)
	buf = append(buf, encodeUint256Word(salt)...)
	buf = append(buf, makerW...)
	buf = append(buf, signerW...)
	buf = append(buf, encodeUint256Word(tokenID)...)
	buf = append(buf, encodeUint256Word(makerAmt)...)
	buf = append(buf, encodeUint256Word(takerAmt)...)
	buf = append(buf, encodeUint256Word(big.NewInt(int64(side)))...)
	buf = append(buf, encodeUint256Word(big.NewInt(int64(sigType)))...)
	buf = append(buf, encodeUint256Word(timestamp)...)
	buf = append(buf, metadata[:]...)
	buf = append(buf, builder[:]...)
	return keccak256(buf), nil
}

func hashOrderV1(
	salt *big.Int, maker, signer, taker string, tokenID, makerAmt, takerAmt *big.Int,
	expiration, nonce, feeRateBps *big.Int, side, sigType uint8,
) ([32]byte, error) {
	makerW, err := encodeAddressWord(maker)
	if err != nil {
		return [32]byte{}, err
	}
	signerW, err := encodeAddressWord(signer)
	if err != nil {
		return [32]byte{}, err
	}
	takerW, err := encodeAddressWord(taker)
	if err != nil {
		return [32]byte{}, err
	}
	buf := make([]byte, 0, 32*13)
	buf = append(buf, orderV1Type[:]...)
	buf = append(buf, encodeUint256Word(salt)...)
	buf = append(buf, makerW...)
	buf = append(buf, signerW...)
	buf = append(buf, takerW...)
	buf = append(buf, encodeUint256Word(tokenID)...)
	buf = append(buf, encodeUint256Word(makerAmt)...)
	buf = append(buf, encodeUint256Word(takerAmt)...)
	buf = append(buf, encodeUint256Word(expiration)...)
	buf = append(buf, encodeUint256Word(nonce)...)
	buf = append(buf, encodeUint256Word(feeRateBps)...)
	buf = append(buf, encodeUint256Word(big.NewInt(int64(side)))...)
	buf = append(buf, encodeUint256Word(big.NewInt(int64(sigType)))...)
	return keccak256(buf), nil
}

func pubKeyToAddress(pub *secp256k1.PublicKey) string {
	uncompressed := pub.SerializeUncompressed() // 65 bytes: 0x04 || X(32) || Y(32)
	h := keccak256(uncompressed[1:])
	return "0x" + hex.EncodeToString(h[12:])
}

func keccak256(data []byte) [32]byte {
	h := sha3.NewLegacyKeccak256()
	_, _ = h.Write(data)
	var out [32]byte
	h.Sum(out[:0])
	return out
}

func encodeUint256Word(n *big.Int) []byte {
	word := make([]byte, 32)
	if n != nil && n.Sign() > 0 {
		b := n.Bytes()
		if len(b) > 32 {
			b = b[len(b)-32:]
		}
		copy(word[32-len(b):], b)
	}
	return word
}

func encodeAddressWord(addr string) ([]byte, error) {
	clean := strings.TrimPrefix(strings.TrimSpace(addr), "0x")
	clean = strings.TrimPrefix(clean, "0X")
	raw, err := hex.DecodeString(clean)
	if err != nil || len(raw) != 20 {
		return nil, fmt.Errorf("invalid ethereum address %q", addr)
	}
	word := make([]byte, 32)
	copy(word[12:], raw)
	return word, nil
}

func hex32(val string) ([32]byte, error) {
	var out [32]byte
	clean := strings.TrimPrefix(strings.TrimSpace(val), "0x")
	raw, err := hex.DecodeString(clean)
	if err != nil || len(raw) != 32 {
		return out, fmt.Errorf("invalid bytes32 %q", val)
	}
	copy(out[:], raw)
	return out, nil
}

func randomSalt() *big.Int {
	var b [8]byte
	_, _ = rand.Read(b[:])
	// Keep within safe 53-bit JSON integer range for broad SDK compatibility.
	b[0] &= 0x1F
	return new(big.Int).SetBytes(b[:])
}
