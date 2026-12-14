package manager

import (
	"context"
	"errors"
	"time"

	tokenbucketpb "github.com/MartorelliLuca/TokenBucketDistribuito/api/proto"
	"github.com/MartorelliLuca/TokenBucketDistribuito/internal/tokenbucket"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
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
		ctx,
		req.GetClientId(),
		req.GetCapacity(),
		req.GetRefillAmount(),
		time.Duration(req.GetRefillPeriodNs()),
	)

	if err != nil {
		return nil, toGRPCError(err)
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
		ctx,
		req.GetClientId(),
		req.GetCost(),
	)

	if err != nil {
		return nil, toGRPCError(err)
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
		ctx,
		req.GetClientId(),
		req.GetCapacity(),
		req.GetRefillAmount(),
		time.Duration(req.GetRefillPeriodNs()),
	)

	if err != nil {
		return nil, toGRPCError(err)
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

	err := s.manager.DeleteBucket(ctx, req.GetClientId())

	if err != nil {
		return nil, toGRPCError(err)
	}

	return &tokenbucketpb.DeleteBucketResponse{
		Deleted: true,
	}, nil
}

func toGRPCError(err error) error {
	switch {
	case errors.Is(err, ErrInvalidClientID),
		errors.Is(err, tokenbucket.ErrInvalidCapacity),
		errors.Is(err, tokenbucket.ErrInvalidRefillAmount),
		errors.Is(err, tokenbucket.ErrInvalidRefillPeriod),
		errors.Is(err, tokenbucket.ErrInvalidCost):

		return status.Error(codes.InvalidArgument, err.Error())

	case errors.Is(err, ErrBucketExists):
		return status.Error(codes.AlreadyExists, err.Error())

	case errors.Is(err, ErrBucketNotFound):
		return status.Error(codes.NotFound, err.Error())

	default:
		return status.Error(codes.Internal, "internal manager error")
	}
}
