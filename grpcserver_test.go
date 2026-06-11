package almanac

import (
	"context"
	"testing"

	cwbv1 "github.com/CarriedWorldUniverse/cwb-proto/gen/go/cwb/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// mdCtx builds an incoming-metadata context as interchange would inject it.
func mdCtx(sub, org, scopes string) context.Context {
	md := metadata.New(map[string]string{
		"cwb-subject": sub,
		"cwb-org":     org,
		"cwb-scopes":  scopes,
	})
	return metadata.NewIncomingContext(context.Background(), md)
}

func codeOf(err error) codes.Code { return status.Code(err) }

func TestGRPC_NoIdentity_Unauthenticated(t *testing.T) {
	svc := newTestService(t)
	cs := NewConfigServer(svc)
	_, err := cs.GetConfig(context.Background(), &cwbv1.GetConfigRequest{Path: "keel/x"})
	if codeOf(err) != codes.Unauthenticated {
		t.Fatalf("code = %v, want Unauthenticated", codeOf(err))
	}
}

func TestGRPC_ConfigScopeMatrix(t *testing.T) {
	svc := newTestService(t)
	cs := NewConfigServer(svc)

	// Write denied without config:write.
	_, err := cs.SetConfig(mdCtx("keel", "cw", "config:read"),
		&cwbv1.SetConfigRequest{Path: "keel/x", Value: "v"})
	if codeOf(err) != codes.PermissionDenied {
		t.Fatalf("SetConfig w/o write: code = %v", codeOf(err))
	}
	// Write allowed with config:write.
	if _, err := cs.SetConfig(mdCtx("keel", "cw", "config:write"),
		&cwbv1.SetConfigRequest{Path: "keel/x", Value: "v"}); err != nil {
		t.Fatalf("SetConfig w/ write: %v", err)
	}
	// Read denied without config:read.
	if _, err := cs.GetConfig(mdCtx("keel", "cw", "secret:read"),
		&cwbv1.GetConfigRequest{Path: "keel/x"}); codeOf(err) != codes.PermissionDenied {
		t.Fatalf("GetConfig w/o read: code = %v", codeOf(err))
	}
	// Read allowed with config:read.
	got, err := cs.GetConfig(mdCtx("keel", "cw", "config:read"),
		&cwbv1.GetConfigRequest{Path: "keel/x"})
	if err != nil || got.Item.Value != "v" {
		t.Fatalf("GetConfig w/ read: %v / %+v", err, got)
	}
}

func TestGRPC_SecretScopeMatrix(t *testing.T) {
	svc := newTestService(t)
	ss := NewSecretServer(svc)

	// Set denied without secret:write.
	if _, err := ss.SetSecret(mdCtx("keel", "cw", "secret:read"),
		&cwbv1.SetSecretRequest{Path: "keel/tok", Value: "s"}); codeOf(err) != codes.PermissionDenied {
		t.Fatalf("SetSecret w/o write: %v", codeOf(err))
	}
	// Set allowed with secret:write.
	if _, err := ss.SetSecret(mdCtx("keel", "cw", "secret:write"),
		&cwbv1.SetSecretRequest{Path: "keel/tok", Value: "s"}); err != nil {
		t.Fatalf("SetSecret w/ write: %v", err)
	}
	// Get denied without secret:read (config:read is NOT enough for secrets).
	if _, err := ss.GetSecret(mdCtx("keel", "cw", "config:read"),
		&cwbv1.GetSecretRequest{Path: "keel/tok"}); codeOf(err) != codes.PermissionDenied {
		t.Fatalf("GetSecret w/ only config:read: %v", codeOf(err))
	}
	// Get allowed with secret:read.
	got, err := ss.GetSecret(mdCtx("keel", "cw", "secret:read"),
		&cwbv1.GetSecretRequest{Path: "keel/tok"})
	if err != nil || got.Item.Value != "s" {
		t.Fatalf("GetSecret w/ read: %v / %+v", err, got)
	}
}

func TestGRPC_AdminWriteIsSuperset(t *testing.T) {
	svc := newTestService(t)
	cs := NewConfigServer(svc)
	ss := NewSecretServer(svc)

	// admin:write satisfies config:write and secret:write.
	if _, err := cs.SetConfig(mdCtx("keel", "cw", "admin:write"),
		&cwbv1.SetConfigRequest{Path: "keel/x", Value: "v"}); err != nil {
		t.Fatalf("admin:write SetConfig: %v", err)
	}
	if _, err := ss.SetSecret(mdCtx("keel", "cw", "admin:write"),
		&cwbv1.SetSecretRequest{Path: "keel/tok", Value: "s"}); err != nil {
		t.Fatalf("admin:write SetSecret: %v", err)
	}
	// admin:write also satisfies reads.
	if _, err := cs.GetConfig(mdCtx("keel", "cw", "admin:write"),
		&cwbv1.GetConfigRequest{Path: "keel/x"}); err != nil {
		t.Fatalf("admin:write GetConfig: %v", err)
	}
}

func TestGRPC_AdminWriteIsNotPurge(t *testing.T) {
	svc := newTestService(t)
	as := NewAdminServer(svc)

	// admin:write must NOT satisfy almanac:purge.
	if _, err := as.PurgeOrg(mdCtx("keel", "cw", "admin:write"),
		&cwbv1.AlmanacAdminServicePurgeOrgRequest{}); codeOf(err) != codes.PermissionDenied {
		t.Fatalf("admin:write Purge: code = %v, want PermissionDenied", codeOf(err))
	}
	// almanac:purge is accepted.
	if _, err := as.PurgeOrg(mdCtx("keel", "cw", "almanac:purge"),
		&cwbv1.AlmanacAdminServicePurgeOrgRequest{}); err != nil {
		t.Fatalf("almanac:purge Purge: %v", err)
	}
}

func TestGRPC_OrgIsolation(t *testing.T) {
	svc := newTestService(t)
	cs := NewConfigServer(svc)

	_, err := cs.SetConfig(mdCtx("keel", "orgA", "config:write"),
		&cwbv1.SetConfigRequest{Path: "keel/x", Value: "A"})
	if err != nil {
		t.Fatalf("orgA set: %v", err)
	}
	// orgB identity cannot read orgA's item.
	if _, err := cs.GetConfig(mdCtx("keel", "orgB", "config:read"),
		&cwbv1.GetConfigRequest{Path: "keel/x"}); codeOf(err) != codes.NotFound {
		t.Fatalf("orgB read of orgA: code = %v, want NotFound", codeOf(err))
	}
}

func TestGRPC_ResolveIncludesSecretsOnlyWithSecretRead(t *testing.T) {
	svc := newTestService(t)
	cs := NewConfigServer(svc)
	ss := NewSecretServer(svc)

	_, _ = cs.SetConfig(mdCtx("keel", "cw", "config:write"),
		&cwbv1.SetConfigRequest{Path: "keel/provider", Value: "ollama"})
	_, _ = ss.SetSecret(mdCtx("keel", "cw", "secret:write"),
		&cwbv1.SetSecretRequest{Path: "keel/prod/tok", Value: "t"})

	// config:read only → no secrets in resolve.
	resp, err := cs.ResolveConfig(mdCtx("keel", "cw", "config:read"),
		&cwbv1.ResolveConfigRequest{Service: "keel", Env: "prod"})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	for _, it := range resp.Items {
		if it.IsSecret {
			t.Fatalf("secret leaked to config:read-only caller: %+v", it)
		}
	}

	// config:read + secret:read → secret present, decrypted.
	resp2, err := cs.ResolveConfig(mdCtx("keel", "cw", "config:read secret:read"),
		&cwbv1.ResolveConfigRequest{Service: "keel", Env: "prod"})
	if err != nil {
		t.Fatalf("resolve+secret: %v", err)
	}
	var found bool
	for _, it := range resp2.Items {
		if it.Path == "tok" && it.IsSecret && it.Value == "t" {
			found = true
		}
	}
	if !found {
		t.Fatalf("authorized resolve missing decrypted secret: %+v", resp2.Items)
	}
}
