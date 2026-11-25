package manager

import (
	"context"

	tokenbucketpb "github.com/MartorelliLuca/TokenBucketDistribuito/api/proto"
)

type GRPCServer struct {
	tokenbucketpb.UnimplementedTokenBucketServiceServer

	manager *Manager
}

// NewGRPCServer crea un server gRPC associato a un Manager.
func NewGRPCServer(manager *Manager) *GRPCServer {
	return &GRPCServer{
		manager: manager,
	}
}

func (s *GRPCServer) CreateBucket(
	ctx context.Context,
	req *tokenbucketpb.CreateBucketRequest,
) (*tokenbucketpb.CreateBucketResponse, error) {

	err := s.manager.CreateBucket(
		req.GetClientId(),
		req.GetCapacity(),
		req.GetRefillRate(),
	)

	if err != nil {
		return nil, err
	}

	return &tokenbucketpb.CreateBucketResponse{
		Created: true,
	}, nil
}

func (s *GRPCServer) ConsumeTokens(
	ctx context.Context,
	req *tokenbucketpb.ConsumeRequest,
) (*tokenbucketpb.ConsumeResponse, error) {

	allowed, remaining, retryAfter, err := s.manager.Consume(
		req.GetClientId(),
		req.GetCost(),
	)

	if err != nil {
		return nil, err
	}

	retryAfterMs := int64(0)

	if retryAfter < 0 {
		retryAfterMs = -1
	} else {
		retryAfterMs = retryAfter.Milliseconds()
	}

	return &tokenbucketpb.ConsumeResponse{
		Allowed:         allowed,
		RemainingTokens: remaining,
		RetryAfterMs:    retryAfterMs,
	}, nil
}

// UpdateBucket aggiorna capacità e refill rate del bucket di un client.
func (s *GRPCServer) UpdateBucket(
	ctx context.Context,
	req *tokenbucketpb.UpdateBucketRequest,
) (*tokenbucketpb.UpdateBucketResponse, error) {

	err := s.manager.UpdateBucket(
		req.GetClientId(),
		req.GetCapacity(),
		req.GetRefillRate(),
	)

	if err != nil {
		return nil, err
	}

	return &tokenbucketpb.UpdateBucketResponse{
		Updated: true,
	}, nil
}

// DeleteBucket elimina il bucket associato a un client.
func (s *GRPCServer) DeleteBucket(
	ctx context.Context,
	req *tokenbucketpb.DeleteBucketRequest,
) (*tokenbucketpb.DeleteBucketResponse, error) {

	err := s.manager.DeleteBucket(req.GetClientId())

	if err != nil {
		return nil, err
	}

	return &tokenbucketpb.DeleteBucketResponse{
		Deleted: true,
	}, nil
}
