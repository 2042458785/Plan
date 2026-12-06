package live

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"time"

	"github.com/shopspring/decimal"
)

const (
	PolygonUSDCeAddress    = "0x2791Bca1f2de4661ED88A30C99A7a9449Aa84174"
	GnosisCTFAddress       = "0x4D97DCd97eC945f40cF65F87097ACe5EA0476045"
	NegRiskAdapterAddress  = "0xd91E80cF2E7be2e162c6513ceD06f1dD0dA35296"
)

// Function selectors computed via Keccak-256 of canonical Solidity signatures:
//   mergePositions(address,bytes32,bytes32,uint256[],uint256)
//   convertPositions(bytes32,uint256,uint256)
//   mergePositions(bytes32,uint256)
var (
	selCTFMerge        = fnSelector("mergePositions(address,bytes32,bytes32,uint256[],uint256)")
	selNegRiskConvert  = fnSelector("convertPositions(bytes32,uint256,uint256)")
	selNegRiskMerge    = fnSelector("mergePositions(bytes32,uint256)")
)

func fnSelector(sig string) [4]byte {
	h := keccak256([]byte(sig))
	var sel [4]byte
	copy(sel[:], h[:4])
	return sel
}

// EncodeCTFMergePositions builds exact Polygon ABI calldata for Gnosis CTF mergePositions (Yes + No -> USDC.e).
func EncodeCTFMergePositions(conditionIDHex string, shares decimal.Decimal) ([]byte, error) {
	cond, err := hex32(conditionIDHex)
	if err != nil {
		return nil, err
	}
	usdcW, err := encodeAddressWord(PolygonUSDCeAddress)
	if err != nil {
		return nil, err
	}
	amount := shares.Mul(scale1e6).Round(0).BigInt()

	// ABI layout:
	//   [0] collateralToken (address)
	//   [1] parentCollectionId (bytes32 = 0)
	//   [2] conditionId (bytes32)
	//   [3] offset to partition dynamic uint256[] = 5 * 32 = 160 (0xa0)
	//   [4] amount (uint256)
	//   [5] partition.length = 2
	//   [6] partition[0] = 1 (Yes bitmask)
	//   [7] partition[1] = 2 (No bitmask)
	out := make([]byte, 0, 4+8*32)
	out = append(out, selCTFMerge[:]...)
	out = append(out, usdcW...)
	out = append(out, make([]byte, 32)...) // parentCollectionId = 0x0
	out = append(out, cond[:]...)
	out = append(out, encodeUint256Word(big.NewInt(160))...)
	out = append(out, encodeUint256Word(amount)...)
	out = append(out, encodeUint256Word(big.NewInt(2))...)
	out = append(out, encodeUint256Word(big.NewInt(1))...)
	out = append(out, encodeUint256Word(big.NewInt(2))...)
	return out, nil
}

// EncodeNegRiskConvertPositions builds exact Polygon ABI calldata for NegRiskAdapter.convertPositions.
// _indexSet is a bitmask of the NO token indices to burn into complementary YES tokens + (k-1) USDC.
func EncodeNegRiskConvertPositions(negRiskMarketIDHex string, indexSet *big.Int, shares decimal.Decimal) ([]byte, error) {
	mktID, err := hex32(negRiskMarketIDHex)
	if err != nil {
		return nil, err
	}
	amount := shares.Mul(scale1e6).Round(0).BigInt()

	out := make([]byte, 0, 4+3*32)
	out = append(out, selNegRiskConvert[:]...)
	out = append(out, mktID[:]...)
	out = append(out, encodeUint256Word(indexSet)...)
	out = append(out, encodeUint256Word(amount)...)
	return out, nil
}

// EncodeNegRiskMergePositions builds exact Polygon ABI calldata for NegRiskAdapter.mergePositions(bytes32,uint256).
func EncodeNegRiskMergePositions(conditionIDHex string, shares decimal.Decimal) ([]byte, error) {
	cond, err := hex32(conditionIDHex)
	if err != nil {
		return nil, err
	}
	amount := shares.Mul(scale1e6).Round(0).BigInt()

	out := make([]byte, 0, 4+2*32)
	out = append(out, selNegRiskMerge[:]...)
	out = append(out, cond[:]...)
	out = append(out, encodeUint256Word(amount)...)
	return out, nil
}

// SimulateCall runs a read-only eth_call against Polygon RPC to verify merge/convert won't revert before spending gas.
func SimulateCall(ctx context.Context, rpcURL, from, to string, calldata []byte) error {
	payload := map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "eth_call",
		"params": []any{
			map[string]string{
				"from": from,
				"to":   to,
				"data": "0x" + hex.EncodeToString(calldata),
			},
			"latest",
		},
	}
	raw, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rpcURL, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 6 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	var rpcResp struct {
		Result string `json:"result"`
		Error  *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rpcResp); err != nil {
		return err
	}
	if rpcResp.Error != nil {
		return fmt.Errorf("polygon eth_call revert (%d): %s", rpcResp.Error.Code, rpcResp.Error.Message)
	}
	return nil
}
