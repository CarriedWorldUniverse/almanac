package almanac

import (
	"context"

	cwbv1 "github.com/CarriedWorldUniverse/cwb-proto/gen/go/cwb/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// secretServer implements cwbv1.SecretServiceServer.
type secretServer struct {
	cwbv1.UnimplementedSecretServiceServer
	svc *Service
}

// NewSecretServer wraps svc in the gRPC secret service implementation.
func NewSecretServer(svc *Service) *secretServer { return &secretServer{svc: svc} }

func (s *secretServer) GetSecret(ctx context.Context, r *cwbv1.GetSecretRequest) (*cwbv1.GetSecretResponse, error) {
	claims, scopes, ok := identityFromMD(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "missing identity")
	}
	if !hasScope(scopes, scopeSecretRead) {
		return nil, status.Error(codes.PermissionDenied, "missing scope "+scopeSecretRead)
	}
	it, err := s.svc.GetSecret(ContextWithAuth(ctx, claims), r.Path)
	if err != nil {
		return nil, toStatus(err)
	}
	return &cwbv1.GetSecretResponse{Item: toProtoConfigItem(it)}, nil
}

func (s *secretServer) ListSecrets(ctx context.Context, r *cwbv1.ListSecretsRequest) (*cwbv1.ListSecretsResponse, error) {
	claims, scopes, ok := identityFromMD(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "missing identity")
	}
	if !hasScope(scopes, scopeSecretRead) {
		return nil, status.Error(codes.PermissionDenied, "missing scope "+scopeSecretRead)
	}
	metas, err := s.svc.ListSecrets(ContextWithAuth(ctx, claims), r.Prefix)
	if err != nil {
		return nil, toStatus(err)
	}
	if metas == nil {
		metas = []SecretMeta{}
	}
	return &cwbv1.ListSecretsResponse{Items: toProtoSecretMetas(metas)}, nil
}

func (s *secretServer) SetSecret(ctx context.Context, r *cwbv1.SetSecretRequest) (*cwbv1.SetSecretResponse, error) {
	claims, scopes, ok := identityFromMD(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "missing identity")
	}
	if !hasScope(scopes, scopeSecretWrite) {
		return nil, status.Error(codes.PermissionDenied, "missing scope "+scopeSecretWrite)
	}
	m, err := s.svc.SetSecret(ContextWithAuth(ctx, claims), r.Path, r.Value)
	if err != nil {
		return nil, toStatus(err)
	}
	return &cwbv1.SetSecretResponse{Item: toProtoSecretMeta(m)}, nil
}

func (s *secretServer) DeleteSecret(ctx context.Context, r *cwbv1.DeleteSecretRequest) (*cwbv1.DeleteSecretResponse, error) {
	claims, scopes, ok := identityFromMD(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "missing identity")
	}
	if !hasScope(scopes, scopeSecretWrite) {
		return nil, status.Error(codes.PermissionDenied, "missing scope "+scopeSecretWrite)
	}
	if err := s.svc.DeleteSecret(ContextWithAuth(ctx, claims), r.Path); err != nil {
		return nil, toStatus(err)
	}
	return &cwbv1.DeleteSecretResponse{}, nil
}
