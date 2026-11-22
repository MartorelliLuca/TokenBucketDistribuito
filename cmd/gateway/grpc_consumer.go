package main

import (
	"context"

	tokenbucketpb "github.com/MartorelliLuca/TokenBucketDistribuito/api/proto"
	"github.com/MartorelliLuca/TokenBucketDistribuito/internal/gateway"
)

type grpcTokenConsumer struct {
	client tokenbucketpb.TokenBucketServiceClient
}

func (c *grpcTokenConsumer) Consume(
	ctx context.Context,
	clientID string,
	cost float64,
) (gateway.ConsumeResult, error) {

	response, err := c.client.ConsumeTokens(ctx, &tokenbucketpb.ConsumeRequest{
		ClientId: clientID,
		Cost:     cost,
	})

	if err != nil {
		return gateway.ConsumeResult{}, err
	}

	return gateway.ConsumeResult{
		Allowed:         response.GetAllowed(),
		RemainingTokens: response.GetRemainingTokens(),
		RetryAfterMs:    response.GetRetryAfterMs(),
	}, nil
}
