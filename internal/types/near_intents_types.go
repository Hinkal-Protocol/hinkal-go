package types

import "math/big"

type NearIntentsQuoteRequest struct {
	Dry               bool   `json:"dry"`
	SwapType          string `json:"swapType"`
	SlippageTolerance int    `json:"slippageTolerance"`
	OriginAsset       string `json:"originAsset"`
	DepositType       string `json:"depositType"`
	DestinationAsset  string `json:"destinationAsset"`
	Amount            string `json:"amount"`
	Recipient         string `json:"recipient"`
	RecipientType     string `json:"recipientType"`
	RefundTo          string `json:"refundTo"`
	RefundType        string `json:"refundType"`
	Deadline          string `json:"deadline"`
}

type NearIntentsQuote struct {
	DepositAddress   string `json:"depositAddress"`
	AmountOut        string `json:"amountOut"`
	Deadline         string `json:"deadline,omitempty"`
	TimeWhenInactive string `json:"timeWhenInactive,omitempty"`
}

type NearIntentsQuoteResponse struct {
	Quote NearIntentsQuote `json:"quote"`
}

type NearIntentsToken struct {
	AssetID         string `json:"assetId"`
	Decimals        int    `json:"decimals"`
	Blockchain      string `json:"blockchain"`
	Symbol          string `json:"symbol"`
	ContractAddress string `json:"contractAddress,omitempty"`
}

type NearNep413Payload struct {
	Message     string  `json:"message"`
	Nonce       string  `json:"nonce"`
	Recipient   string  `json:"recipient"`
	CallbackURL *string `json:"callbackUrl,omitempty"`
}

type NearIntentsTransferIntent struct {
	Intent     string            `json:"intent"`
	ReceiverID string            `json:"receiver_id"`
	Tokens     map[string]string `json:"tokens"`
}

type NearIntentsTransferMessage struct {
	SignerID string                      `json:"signer_id"`
	Intents  []NearIntentsTransferIntent `json:"intents"`
}

type OneClickStatusResponse struct {
	Status string `json:"status"`
}

type OneClickGenerateIntentRequest struct {
	Type           string `json:"type"`
	Standard       string `json:"standard"`
	SignerID       string `json:"signerId"`
	DepositAddress string `json:"depositAddress"`
}

type OneClickGenerateIntentResponse struct {
	Intent struct {
		Standard string            `json:"standard"`
		Payload  NearNep413Payload `json:"payload"`
	} `json:"intent"`
}

type OneClickSignedData struct {
	Standard  string            `json:"standard"`
	Payload   NearNep413Payload `json:"payload"`
	PublicKey string            `json:"public_key"`
	Signature string            `json:"signature"`
}

type OneClickSubmitIntentRequest struct {
	Type       string             `json:"type"`
	SignedData OneClickSignedData `json:"signedData"`
}

type OneClickSubmitIntentResponse struct {
	IntentHash string `json:"intentHash"`
}

type NearBridgeParams struct {
	OriginAsset        string `json:"originAsset"`
	DestinationChainID int    `json:"destinationChainId"`
	DestinationAsset   string `json:"destinationAsset"`
	SlippageBps        *int   `json:"slippageBps,omitempty"`
}

type NearBridgeLeg struct {
	DestinationRecipient string           `json:"destinationRecipient"`
	Amount               *big.Int         `json:"amount"`
	DepositAddress       string           `json:"depositAddress"`
	Quote                NearIntentsQuote `json:"quote"`
}

type NearBridgeResult struct {
	DepositTxHash string          `json:"depositTxHash"`
	ScheduleID    string          `json:"scheduleId,omitempty"`
	Legs          []NearBridgeLeg `json:"legs"`
}

type NearIntentsRefundBalance struct {
	TokenBalanceWithUsdValue
	AssetID  string `json:"assetId"`
	IsLegacy bool   `json:"isLegacy"` // true if in the old nk-derived account; picks which key set claimNearIntentsRefund signs with
}

// StuckBridgeBalance = TemporaryWalletBalance | NearIntentsRefundBalance
type StuckBridgeBalance struct {
	TokenBalanceWithUsdValue
	Nonce               int                                `json:"nonce,omitempty"`
	EthAddress          string                             `json:"ethAddress,omitempty"`
	PrivateKey          string                             `json:"privateKey,omitempty"`
	RecoveryDestination TemporaryWalletRecoveryDestination `json:"recoveryDestination,omitempty"`
	AssetID             string                             `json:"assetId,omitempty"`
	IsLegacy            bool                               `json:"isLegacy,omitempty"`
}
