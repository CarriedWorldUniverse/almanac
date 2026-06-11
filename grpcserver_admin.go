package almanac

import (
	"context"

	cwbv1 "github.com/CarriedWorldUniverse/cwb-proto/gen/go/cwb/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// adminServer implements cwbv1.AlmanacAdminServiceServer.
type adminServer struct {
	cwbv1.UnimplementedAlmanacAdminServiceServer
	svc *Service
}

// NewAdminServer wraps svc in the gRPC admin service implementation.
func NewAdminServer(svc *Service) *adminServer { return &adminServer{svc: svc} }

// PurgeOrg removes the caller's entire org tree. Requires almanac:purge;
// admin:write does NOT satisfy it.
func (s *adminServer) PurgeOrg(ctx context.Context, _ *cwbv1.AlmanacAdminServicePurgeOrgRequest) (*cwbv1.AlmanacAdminServicePurgeOrgResponse, error) {
	claims, scopes, ok := identityFromMD(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "missing identity")
	}
	if !hasScope(scopes, scopePurge) {
		return nil, status.Error(codes.PermissionDenied, "missing scope "+scopePurge)
	}
	if err := s.svc.PurgeOrg(ContextWithAuth(ctx, claims), claims.Org); err != nil {
		return nil, toStatus(err)
	}
	return &cwbv1.AlmanacAdminServicePurgeOrgResponse{Purged: claims.Org}, nil
}
