package almanac

import (
	"context"
	"path/filepath"
	"testing"
)

// newTestService builds an almanac Service on a temp DB with a fixed dev seed
// source so secret round-trips are deterministic in tests.
func newTestService(t *testing.T) *Service {
	t.Helper()
	dir := t.TempDir()
	svc, err := New(context.Background(), Config{
		DBPath:     filepath.Join(dir, "almanac.db"),
		SeedSource: fixedSeed("test-org-seed-0123456789abcdef"),
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = svc.Close() })
	return svc
}

// fixedSeed is a SeedSource returning the same seed for every org.
type fixedSeed string

func (f fixedSeed) OrgSeed(_ context.Context, _ string) ([]byte, error) {
	return []byte(f), nil
}

// authCtx returns a context carrying (sub, org) identity for store calls.
func authCtx(sub, org string) context.Context {
	return ContextWithAuth(context.Background(), &AuthClaims{Sub: sub, Org: org})
}

func TestNew_RequiresDBPath(t *testing.T) {
	if _, err := New(context.Background(), Config{}); err == nil {
		t.Fatal("expected error for empty DBPath")
	}
}

func TestSchema_Idempotent(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{DBPath: filepath.Join(dir, "almanac.db"), SeedSource: fixedSeed("s")}
	s1, err := New(context.Background(), cfg)
	if err != nil {
		t.Fatalf("first New: %v", err)
	}
	_ = s1.Close()
	// Re-open the same DB — applySchema runs again and must not error.
	s2, err := New(context.Background(), cfg)
	if err != nil {
		t.Fatalf("second New (idempotent schema): %v", err)
	}
	_ = s2.Close()
}
