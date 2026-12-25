package api

import (
	"context"

	"github.com/Hinkal-Protocol/hinkal-go/internal/constants"
	"github.com/Hinkal-Protocol/hinkal-go/internal/types"
)

func GetNearIntentsQuote(ctx context.Context, req types.NearIntentsQuoteRequest) (types.NearIntentsQuoteResponse, error) {
	var resp types.NearIntentsQuoteResponse
	url := constants.GetServerURL() + constants.ServerConfig.CallNearIntentsQuote
	if err := Post(ctx, url, req, &resp); err != nil {
		return types.NearIntentsQuoteResponse{}, err
	}
	return resp, nil
}

func GetNearIntentsTokens(ctx context.Context) ([]types.NearIntentsToken, error) {
	var resp []types.NearIntentsToken
	url := constants.GetServerURL() + constants.ServerConfig.CallNearIntentsTokens
	if err := Get(ctx, url, &resp); err != nil {
		return nil, err
	}
	return resp, nil
}

func GenerateOneClickIntent(ctx context.Context, req types.OneClickGenerateIntentRequest) (types.OneClickGenerateIntentResponse, error) {
	var resp types.OneClickGenerateIntentResponse
	url := constants.GetServerURL() + constants.ServerConfig.CallOneClickGenerateIntent
	if err := Post(ctx, url, req, &resp); err != nil {
		return types.OneClickGenerateIntentResponse{}, err
	}
	return resp, nil
}

func SubmitOneClickIntent(ctx context.Context, req types.OneClickSubmitIntentRequest) (types.OneClickSubmitIntentResponse, error) {
	var resp types.OneClickSubmitIntentResponse
	url := constants.GetServerURL() + constants.ServerConfig.CallOneClickSubmitIntent
	if err := Post(ctx, url, req, &resp); err != nil {
		return types.OneClickSubmitIntentResponse{}, err
	}
	return resp, nil
}

func GetOneClickStatus(ctx context.Context, depositAddress string) (types.OneClickStatusResponse, error) {
	var resp types.OneClickStatusResponse
	url := constants.GetServerURL() + constants.ServerConfig.CallOneClickStatus(depositAddress)
	if err := Get(ctx, url, &resp); err != nil {
		return types.OneClickStatusResponse{}, err
	}
	return resp, nil
}
