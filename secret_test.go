package almanac

import (
	"context"
	"encoding/base64"
	"errors"
	"testing"
)

func TestSecret_RoundTrip(t *testing.T) {
	svc := newTestService(t)
	ctx := authCtx("keel", "cw")

	m, err := svc.SetSecret(ctx, "keel/token", "super-secret-value")
	if err != nil {
		t.Fatalf("SetSecret: %v", err)
	}
	if m.Version != 1 {
		t.Fatalf("version = %d, want 1", m.Version)
	}

	got, err := svc.GetSecret(ctx, "keel/token")
	if err != nil {
		t.Fatalf("GetSecret: %v", err)
	}
	if got.Value != "super-secret-value" {
		t.Fatalf("decrypted = %q", got.Value)
	}
	if !got.IsSecret {
		t.Fatal("IsSecret should be true")
	}
}

func TestSecret_AtRestIsSealed(t *testing.T) {
	svc := newTestService(t)
	ctx := authCtx("keel", "cw")
	_, _ = svc.SetSecret(ctx, "keel/token", "plaintext-marker")

	var sealedB64 string
	if err := svc.db.QueryRowContext(ctx,
		`SELECT sealed_value_b64 FROM secret_items WHERE org='cw' AND path='keel/token'`).
		Scan(&sealedB64); err != nil {
		t.Fatalf("read sealed: %v", err)
	}
	raw, _ := base64.StdEncoding.DecodeString(sealedB64)
	if string(raw) == "plaintext-marker" {
		t.Fatal("at-rest value equals plaintext — not sealed")
	}
	if contains(raw, []byte("plaintext-marker")) {
		t.Fatal("plaintext leaks into sealed bytes")
	}
}

func TestSecret_WrongPathFails_AAD(t *testing.T) {
	seed := []byte("a-seed-for-aad-binding-test-xyz")
	env, _, err := sealSecret(seed, "cw", "keel/token", []byte("v"))
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	// Right org+path opens.
	if _, err := openSecret(seed, "cw", "keel/token", env); err != nil {
		t.Fatalf("open at correct path: %v", err)
	}
	// Wrong path fails (entry-swap protection).
	if _, err := openSecret(seed, "cw", "keel/other", env); err == nil {
		t.Fatal("open at WRONG path should fail")
	}
	// Wrong org fails.
	if _, err := openSecret(seed, "evil", "keel/token", env); err == nil {
		t.Fatal("open with WRONG org should fail")
	}
}

func TestSecret_DistinctKeysPerPath(t *testing.T) {
	seed := []byte("seed-distinct-keys-test-abcdefg")
	k1, err := deriveSecretKey(seed, "keel/a")
	if err != nil {
		t.Fatal(err)
	}
	k2, err := deriveSecretKey(seed, "keel/b")
	if err != nil {
		t.Fatal(err)
	}
	if string(k1) == string(k2) {
		t.Fatal("keys for different paths must differ")
	}
	if len(k1) != 32 {
		t.Fatalf("key length = %d, want 32", len(k1))
	}
}

func TestSecret_OrgIsolationViaSeed(t *testing.T) {
	// Per-org seeds make orgB unable to open orgA's secret even with the blob.
	svc := newTestService(t)
	// Swap to a per-org seed source.
	svc.seeds = orgVaryingSeed{}
	ctxA := authCtx("keel", "orgA")
	if _, err := svc.SetSecret(ctxA, "keel/tok", "A-only"); err != nil {
		t.Fatalf("SetSecret A: %v", err)
	}
	// Read back as A works.
	got, err := svc.GetSecret(ctxA, "keel/tok")
	if err != nil || got.Value != "A-only" {
		t.Fatalf("A read: %v / %q", err, got.Value)
	}
	// orgB can't even see it (org-scoped row); and if it had the blob the seed differs.
	if _, err := svc.GetSecret(authCtx("keel", "orgB"), "keel/tok"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("orgB read err = %v, want ErrNotFound", err)
	}
}

func TestListSecrets_NoPlaintext(t *testing.T) {
	svc := newTestService(t)
	ctx := authCtx("keel", "cw")
	_, _ = svc.SetSecret(ctx, "keel/token", "the-plaintext")
	metas, err := svc.ListSecrets(ctx, "keel")
	if err != nil {
		t.Fatalf("ListSecrets: %v", err)
	}
	if len(metas) != 1 {
		t.Fatalf("want 1 meta, got %d", len(metas))
	}
	// SecretMeta has no value field at all — structurally cannot carry plaintext.
	if metas[0].Path != "keel/token" || metas[0].Version != 1 {
		t.Fatalf("meta = %+v", metas[0])
	}
}

type orgVaryingSeed struct{}

func (orgVaryingSeed) OrgSeed(_ context.Context, org string) ([]byte, error) {
	return []byte("seed-for-" + org + "-padding-to-length"), nil
}

func contains(haystack, needle []byte) bool {
	if len(needle) == 0 {
		return true
	}
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if string(haystack[i:i+len(needle)]) == string(needle) {
			return true
		}
	}
	return false
}
