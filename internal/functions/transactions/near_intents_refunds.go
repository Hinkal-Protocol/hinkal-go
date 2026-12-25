package transactions

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/mr-tron/base58"
	"golang.org/x/sync/errgroup"

	"github.com/Hinkal-Protocol/hinkal-go/internal/api"
	"github.com/Hinkal-Protocol/hinkal-go/internal/constants"
	cryptokeys "github.com/Hinkal-Protocol/hinkal-go/internal/data-structures/crypto-keys"
	"github.com/Hinkal-Protocol/hinkal-go/internal/functions/integrations"
	"github.com/Hinkal-Protocol/hinkal-go/internal/types"
)

type nearCallFunctionResponse struct {
	Result *struct {
		Result []int  `json:"result"`
		Error  string `json:"error"`
	} `json:"result"`
	Error json.RawMessage `json:"error"`
}

type nearRPCHTTPError struct {
	status int
}

func (e nearRPCHTTPError) Error() string {
	return fmt.Sprintf("Request failed with status code %d", e.status)
}

func isRetryableNearRPCError(err error) bool {
	var httpErr nearRPCHTTPError
	return !errors.As(err, &httpErr) || slices.Contains(constants.NearRPCRetryStatuses, httpErr.status)
}

func postNearRPCRequest(ctx context.Context, body any) (nearCallFunctionResponse, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return nearCallFunctionResponse{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, constants.NearRPCURL, bytes.NewReader(payload))
	if err != nil {
		return nearCallFunctionResponse{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := api.Client.Do(req)
	if err != nil {
		return nearCallFunctionResponse{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nearCallFunctionResponse{}, nearRPCHTTPError{status: resp.StatusCode}
	}
	var response nearCallFunctionResponse
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return nearCallFunctionResponse{}, err
	}
	return response, nil
}

func postNearRPC(ctx context.Context, body any, attempt int) (nearCallFunctionResponse, error) {
	response, err := postNearRPCRequest(ctx, body)
	if err == nil {
		return response, nil
	}
	if attempt >= constants.NearRPCMaxRetryAttempts || !isRetryableNearRPCError(err) {
		return nearCallFunctionResponse{}, err
	}
	if err := wait(ctx, time.Duration(constants.NearRPCRetryDelayMS*math.Pow(constants.NearRPCRetryBackoff, float64(attempt-1)))*time.Millisecond); err != nil {
		return nearCallFunctionResponse{}, err
	}
	return postNearRPC(ctx, body, attempt+1)
}

func wait(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func callFunction[T any](ctx context.Context, contractID string, method string, args any) (*T, error) {
	encodedArgs, err := json.Marshal(args)
	if err != nil {
		return nil, err
	}
	response, err := postNearRPC(ctx, map[string]any{
		"jsonrpc": "2.0",
		"id":      "dontcare",
		"method":  "query",
		"params": map[string]any{
			"request_type": "call_function",
			"finality":     "optimistic",
			"account_id":   contractID,
			"method_name":  method,
			"args_base64":  base64.StdEncoding.EncodeToString(encodedArgs),
		},
	}, 1)
	if err != nil {
		return nil, err
	}
	hasError := len(response.Error) > 0 && string(response.Error) != "null"
	if hasError || response.Result == nil || response.Result.Error != "" || response.Result.Result == nil {
		return nil, fmt.Errorf("NEAR RPC call %s failed", method)
	}
	if len(response.Result.Result) == 0 {
		return nil, nil
	}
	raw := make([]byte, len(response.Result.Result))
	for i, value := range response.Result.Result {
		raw[i] = byte(value)
	}
	var value T
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, err
	}
	return &value, nil
}

var (
	errNearNoDepositAddress            = errors.New("NEAR Intents quote returned no deposit address")
	errOneClickUnexpectedRefundIntent  = errors.New("1Click returned an unexpected refund intent")
	errOneClickRefundClaimNotCompleted = errors.New("1Click refund claim not completed")
)

func decodeNearSecretKey(keyPairString string) (ed25519.PrivateKey, error) {
	encodedSecretKey, ok := strings.CutPrefix(keyPairString, "ed25519:")
	if !ok {
		return nil, errors.New("key pair string must start with ed25519:")
	}
	secretKey, err := base58.Decode(encodedSecretKey)
	if err != nil {
		return nil, err
	}
	if len(secretKey) != ed25519.PrivateKeySize {
		return nil, errors.New("bad secret key size")
	}
	return secretKey, nil
}

func borshU32(value uint32) []byte {
	return binary.LittleEndian.AppendUint32(nil, value)
}

func borshString(value string) []byte {
	return append(borshU32(uint32(len(value))), value...)
}

func hashNearNep413Payload(payload types.NearNep413Payload) ([]byte, error) {
	nonce, err := base64.StdEncoding.DecodeString(payload.Nonce)
	if err != nil {
		return nil, err
	}
	data := borshU32(constants.NearNEP413Tag)
	data = append(data, borshString(payload.Message)...)
	data = append(data, nonce...)
	data = append(data, borshString(payload.Recipient)...)
	data = append(data, constants.BorshOptionNone)
	hash := sha256.Sum256(data)
	return hash[:], nil
}

func signNearNep413Payload(payload types.NearNep413Payload, secretKey ed25519.PrivateKey) (types.OneClickSignedData, error) {
	hash, err := hashNearNep413Payload(payload)
	if err != nil {
		return types.OneClickSignedData{}, err
	}
	return types.OneClickSignedData{
		Standard:  "nep413",
		Payload:   payload,
		PublicKey: "ed25519:" + base58.Encode(secretKey[32:]),
		Signature: "ed25519:" + base58.Encode(ed25519.Sign(secretKey, hash)),
	}, nil
}

func isExpectedRefundIntent(
	payload types.NearNep413Payload,
	accountID string,
	depositAddress string,
	assetID string,
	amount *big.Int,
) bool {
	var message types.NearIntentsTransferMessage
	if err := json.Unmarshal([]byte(payload.Message), &message); err != nil {
		return false
	}
	nonce, err := base64.StdEncoding.DecodeString(payload.Nonce)
	if err != nil || len(message.Intents) != 1 {
		return false
	}
	transfer := message.Intents[0]

	return payload.Recipient == constants.NearIntentsContractID &&
		(payload.CallbackURL == nil || *payload.CallbackURL == "") &&
		len(nonce) == constants.NearNEP413NonceByteLength &&
		message.SignerID == accountID &&
		transfer.Intent == "transfer" &&
		transfer.ReceiverID == depositAddress &&
		len(transfer.Tokens) == 1 &&
		transfer.Tokens[assetID] == amount.String()
}

func pollOneClickFinalStatus(ctx context.Context, depositAddress string) (string, error) {
	maxAttempts := constants.OneClickStatusTimeoutMS/constants.OneClickStatusPollIntervalMS + 1
	for attempt := 0; attempt < maxAttempts; attempt++ {
		statusResp, err := api.GetOneClickStatus(ctx, depositAddress)
		if err == nil && slices.Contains(constants.OneClickFinalStatuses, statusResp.Status) {
			return statusResp.Status, nil
		}
		if attempt < maxAttempts-1 {
			if err := wait(ctx, constants.OneClickStatusPollIntervalMS*time.Millisecond); err != nil {
				return "", err
			}
		}
	}
	return "", nil
}

type nearBatchBalanceOfArgs struct {
	AccountID string   `json:"account_id"`
	TokenIDs  []string `json:"token_ids"`
}

func fetchAccountRefundBalances(
	ctx context.Context,
	accountID string,
	tokens []types.NearIntentsToken,
	isLegacy bool,
) ([]types.NearIntentsRefundBalance, error) {
	tokenIDs := make([]string, len(tokens))
	for i, token := range tokens {
		tokenIDs[i] = token.AssetID
	}
	if len(tokenIDs) == 0 {
		return nil, nil
	}

	rawBalances, err := callFunction[[]string](ctx, constants.NearIntentsContractID, "mt_batch_balance_of", nearBatchBalanceOfArgs{
		AccountID: accountID,
		TokenIDs:  tokenIDs,
	})
	if err != nil {
		return nil, err
	}
	if rawBalances == nil {
		return nil, nil
	}

	refundCandidates := make([]*types.NearIntentsRefundBalance, len(*rawBalances))
	group, groupCtx := errgroup.WithContext(ctx)
	for index, rawBalance := range *rawBalances {
		index, rawBalance := index, rawBalance
		group.Go(func() error {
			balance, ok := new(big.Int).SetString(rawBalance, 10)
			if !ok {
				return fmt.Errorf("Cannot convert %s to a BigInt", rawBalance)
			}
			if balance.Sign() <= 0 {
				return nil
			}

			token, err := integrations.GetErc20TokenForNearAsset(groupCtx, tokens[index])
			if err != nil {
				return err
			}
			if token == nil {
				return nil
			}

			refundCandidates[index] = &types.NearIntentsRefundBalance{
				TokenBalanceWithUsdValue: types.TokenBalanceWithUsdValue{Token: *token, Balance: balance},
				AssetID:                  tokens[index].AssetID,
				IsLegacy:                 isLegacy,
			}
			return nil
		})
	}
	if err := group.Wait(); err != nil {
		return nil, err
	}

	refunds := make([]types.NearIntentsRefundBalance, 0, len(refundCandidates))
	for _, refund := range refundCandidates {
		if refund != nil {
			refunds = append(refunds, *refund)
		}
	}
	return refunds, nil
}

// fetchNearIntentsRefundBalances reads the cross-chain bridge refunds resting in the user's NEAR Intents account. Refunds land here
// (refundType INTENTS, see hinkalNearDepositAndBridge) when a bridge leg fails, instead of leaking
// the user's public main wallet. Checks both the current and legacy (old nk-derived) account and
// tags each balance so claimNearIntentsRefund signs with the matching key set.
func fetchNearIntentsRefundBalances(ctx context.Context, userKeys *cryptokeys.UserKeys) ([]types.NearIntentsRefundBalance, error) {
	tokens, err := api.GetNearIntentsTokens(ctx)
	if err != nil {
		return nil, err
	}

	currentAccountID, err := userKeys.GetNearIntentsAccountID()
	if err != nil {
		return nil, err
	}
	legacyAccountID, err := userKeys.GetLegacyNearIntentsAccountID()
	if err != nil {
		return nil, err
	}

	var current, legacy []types.NearIntentsRefundBalance
	group, groupCtx := errgroup.WithContext(ctx)
	group.Go(func() (err error) {
		current, err = fetchAccountRefundBalances(groupCtx, currentAccountID, tokens, false)
		return err
	})
	group.Go(func() (err error) {
		legacy, err = fetchAccountRefundBalances(groupCtx, legacyAccountID, tokens, true)
		return err
	})
	if err := group.Wait(); err != nil {
		return nil, err
	}

	return append(current, legacy...), nil
}

type claimNearIntentsRefundParams struct {
	UserKeys           *cryptokeys.UserKeys
	AssetID            string
	Amount             *big.Int
	DestinationAddress string
	IsLegacy           bool
}

// startNearIntentsRefundClaim claims a refund out of the user's NEAR Intents account to a destination wallet on its origin chain.
// Signs the NEP-413 transfer intent of a 1Click quote with the shielded-derived key (no wallet popup, no
// user gas), then waits for 1Click to settle and release the real tokens. The returned wait resolves once the withdrawal has
// finalized or is still settling when the wait times out, so a balance refetch afterwards reflects the
// now-zero Intents balance. It fails if 1Click refunds or fails it. Fee is deducted from the amount.
// The intent is published before returning; the wait is returned so a caller holding a lock can release it first.
func startNearIntentsRefundClaim(ctx context.Context, params claimNearIntentsRefundParams) (func(context.Context) error, error) {
	var accountID, keyPairString string
	var err error
	if params.IsLegacy {
		accountID, err = params.UserKeys.GetLegacyNearIntentsAccountID()
	} else {
		accountID, err = params.UserKeys.GetNearIntentsAccountID()
	}
	if err != nil {
		return nil, err
	}
	if params.IsLegacy {
		keyPairString, err = params.UserKeys.GetLegacyNearIntentsKeyPairString()
	} else {
		keyPairString, err = params.UserKeys.GetNearIntentsKeyPairString()
	}
	if err != nil {
		return nil, err
	}
	secretKey, err := decodeNearSecretKey(keyPairString)
	if err != nil {
		return nil, err
	}

	quoteResp, err := api.GetNearIntentsQuote(ctx, types.NearIntentsQuoteRequest{
		Dry:               false,
		SwapType:          "EXACT_INPUT",
		SlippageTolerance: constants.NearBridgeSlippageBPS,
		OriginAsset:       params.AssetID,
		DepositType:       "INTENTS",
		DestinationAsset:  params.AssetID,
		Amount:            params.Amount.String(),
		Recipient:         params.DestinationAddress,
		RecipientType:     "DESTINATION_CHAIN",
		RefundTo:          accountID,
		RefundType:        "INTENTS",
		Deadline:          nearBridgeDeadline(time.Now().UnixMilli()),
	})
	if err != nil {
		return nil, err
	}
	depositAddress := quoteResp.Quote.DepositAddress
	if depositAddress == "" {
		return nil, errNearNoDepositAddress
	}

	intentResp, err := api.GenerateOneClickIntent(ctx, types.OneClickGenerateIntentRequest{
		Type:           "swap_transfer",
		Standard:       "nep413",
		SignerID:       accountID,
		DepositAddress: depositAddress,
	})
	if err != nil {
		return nil, err
	}
	payload := intentResp.Intent.Payload
	if !isExpectedRefundIntent(payload, accountID, depositAddress, params.AssetID, params.Amount) {
		return nil, errOneClickUnexpectedRefundIntent
	}

	signedData, err := signNearNep413Payload(payload, secretKey)
	if err != nil {
		return nil, err
	}
	if _, err := api.SubmitOneClickIntent(ctx, types.OneClickSubmitIntentRequest{
		Type:       "swap_transfer",
		SignedData: signedData,
	}); err != nil {
		return nil, err
	}

	return func(ctx context.Context) error {
		status, err := pollOneClickFinalStatus(ctx, depositAddress)
		if err != nil {
			return err
		}
		if status != "" && status != "SUCCESS" {
			return errOneClickRefundClaimNotCompleted
		}
		return nil
	}, nil
}
