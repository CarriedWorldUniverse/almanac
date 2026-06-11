package almanac

import (
	"context"

	cwbv1 "github.com/CarriedWorldUniverse/cwb-proto/gen/go/cwb/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// configServer implements cwbv1.ConfigServiceServer.
type configServer struct {
	cwbv1.UnimplementedConfigServiceServer
	svc *Service
}

// NewConfigServer wraps svc in the gRPC config service implementation.
func NewConfigServer(svc *Service) *configServer { return &configServer{svc: svc} }

func (s *configServer) GetConfig(ctx context.Context, r *cwbv1.GetConfigRequest) (*cwbv1.GetConfigResponse, error) {
	claims, scopes, ok := identityFromMD(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "missing identity")
	}
	if !hasScope(scopes, scopeConfigRead) {
		return nil, status.Error(codes.PermissionDenied, "missing scope "+scopeConfigRead)
	}
	it, err := s.svc.GetConfig(ContextWithAuth(ctx, claims), r.Path)
	if err != nil {
		return nil, toStatus(err)
	}
	return &cwbv1.GetConfigResponse{Item: toProtoConfigItem(it)}, nil
}

func (s *configServer) ResolveConfig(ctx context.Context, r *cwbv1.ResolveConfigRequest) (*cwbv1.ResolveConfigResponse, error) {
	claims, scopes, ok := identityFromMD(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "missing identity")
	}
	if !hasScope(scopes, scopeConfigRead) {
		return nil, status.Error(codes.PermissionDenied, "missing scope "+scopeConfigRead)
	}
	// Secrets join the resolve only if the caller is also trusted with them.
	includeSecrets := hasScope(scopes, scopeSecretRead)
	items, err := s.svc.ResolveConfig(ContextWithAuth(ctx, claims), r.Service, r.Env, includeSecrets)
	if err != nil {
		return nil, toStatus(err)
	}
	return &cwbv1.ResolveConfigResponse{Items: toProtoConfigItems(items)}, nil
}

func (s *configServer) ListConfig(ctx context.Context, r *cwbv1.ListConfigRequest) (*cwbv1.ListConfigResponse, error) {
	claims, scopes, ok := identityFromMD(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "missing identity")
	}
	if !hasScope(scopes, scopeConfigRead) {
		return nil, status.Error(codes.PermissionDenied, "missing scope "+scopeConfigRead)
	}
	items, err := s.svc.ListConfig(ContextWithAuth(ctx, claims), r.Prefix)
	if err != nil {
		return nil, toStatus(err)
	}
	if items == nil {
		items = []ConfigItem{}
	}
	return &cwbv1.ListConfigResponse{Items: toProtoConfigItems(items)}, nil
}

func (s *configServer) SetConfig(ctx context.Context, r *cwbv1.SetConfigRequest) (*cwbv1.SetConfigResponse, error) {
	claims, scopes, ok := identityFromMD(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "missing identity")
	}
	if !hasScope(scopes, scopeConfigWrite) {
		return nil, status.Error(codes.PermissionDenied, "missing scope "+scopeConfigWrite)
	}
	it, err := s.svc.SetConfig(ContextWithAuth(ctx, claims), r.Path, r.Value)
	if err != nil {
		return nil, toStatus(err)
	}
	return &cwbv1.SetConfigResponse{Item: toProtoConfigItem(it)}, nil
}

func (s *configServer) DeleteConfig(ctx context.Context, r *cwbv1.DeleteConfigRequest) (*cwbv1.DeleteConfigResponse, error) {
	claims, scopes, ok := identityFromMD(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "missing identity")
	}
	if !hasScope(scopes, scopeConfigWrite) {
		return nil, status.Error(codes.PermissionDenied, "missing scope "+scopeConfigWrite)
	}
	if err := s.svc.DeleteConfig(ContextWithAuth(ctx, claims), r.Path); err != nil {
		return nil, toStatus(err)
	}
	return &cwbv1.DeleteConfigResponse{}, nil
}
