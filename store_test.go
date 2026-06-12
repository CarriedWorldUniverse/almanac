package almanac

import (
	"errors"
	"fmt"
	"sync"
	"testing"
)

func TestConfig_RoundTrip_VersionAndHistory(t *testing.T) {
	svc := newTestService(t)
	ctx := authCtx("keel", "cw")

	it, err := svc.SetConfig(ctx, "keel/provider", "ollama")
	if err != nil {
		t.Fatalf("SetConfig: %v", err)
	}
	if it.Version != 1 {
		t.Fatalf("first version = %d, want 1", it.Version)
	}

	got, err := svc.GetConfig(ctx, "keel/provider")
	if err != nil {
		t.Fatalf("GetConfig: %v", err)
	}
	if got.Value != "ollama" {
		t.Fatalf("value = %q, want ollama", got.Value)
	}

	// Second write bumps version and appends history.
	it2, err := svc.SetConfig(ctx, "keel/provider", "claude")
	if err != nil {
		t.Fatalf("SetConfig 2: %v", err)
	}
	if it2.Version != 2 {
		t.Fatalf("second version = %d, want 2", it2.Version)
	}
	got2, _ := svc.GetConfig(ctx, "keel/provider")
	if got2.Value != "claude" || got2.Version != 2 {
		t.Fatalf("after update: value=%q version=%d", got2.Value, got2.Version)
	}

	// History has both versions.
	var n int
	if err := svc.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM config_history WHERE org='cw' AND path='keel/provider'`).Scan(&n); err != nil {
		t.Fatalf("count history: %v", err)
	}
	if n != 2 {
		t.Fatalf("history rows = %d, want 2", n)
	}
}

func TestConfig_GetMissing_NotFound(t *testing.T) {
	svc := newTestService(t)
	_, err := svc.GetConfig(authCtx("keel", "cw"), "nope/x")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestConfig_List_PrefixScoped(t *testing.T) {
	svc := newTestService(t)
	ctx := authCtx("keel", "cw")
	_, _ = svc.SetConfig(ctx, "keel/provider", "a")
	_, _ = svc.SetConfig(ctx, "keel/prod/provider", "b")
	_, _ = svc.SetConfig(ctx, "keelish/x", "c") // sibling sharing the prefix string
	_, _ = svc.SetConfig(ctx, "maren/y", "d")

	items, err := svc.ListConfig(ctx, "keel")
	if err != nil {
		t.Fatalf("ListConfig: %v", err)
	}
	got := map[string]bool{}
	for _, it := range items {
		got[it.Path] = true
	}
	if !got["keel/provider"] || !got["keel/prod/provider"] {
		t.Fatalf("missing keel paths: %v", got)
	}
	if got["keelish/x"] {
		t.Fatalf("prefix bled into sibling keelish/x: %v", got)
	}
	if got["maren/y"] {
		t.Fatalf("unrelated path leaked: %v", got)
	}
}

func TestConfig_Delete(t *testing.T) {
	svc := newTestService(t)
	ctx := authCtx("keel", "cw")
	_, _ = svc.SetConfig(ctx, "keel/x", "v")
	if err := svc.DeleteConfig(ctx, "keel/x"); err != nil {
		t.Fatalf("DeleteConfig: %v", err)
	}
	if _, err := svc.GetConfig(ctx, "keel/x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("after delete err = %v, want ErrNotFound", err)
	}
	if err := svc.DeleteConfig(ctx, "keel/x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete missing err = %v, want ErrNotFound", err)
	}
}

func TestPath_Normalization(t *testing.T) {
	svc := newTestService(t)
	ctx := authCtx("keel", "cw")
	// Leading/trailing slashes normalize to the same key.
	if _, err := svc.SetConfig(ctx, "/keel/x/", "v"); err != nil {
		t.Fatalf("SetConfig with slashes: %v", err)
	}
	got, err := svc.GetConfig(ctx, "keel/x")
	if err != nil {
		t.Fatalf("GetConfig: %v", err)
	}
	if got.Path != "keel/x" || got.Value != "v" {
		t.Fatalf("normalized path/value: %q=%q", got.Path, got.Value)
	}
	if _, err := svc.SetConfig(ctx, "   ", "v"); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("empty path err = %v, want ErrInvalidPath", err)
	}
}

func TestOrgIsolation_Store(t *testing.T) {
	svc := newTestService(t)
	ctxA := authCtx("keel", "orgA")
	ctxB := authCtx("keel", "orgB")

	_, _ = svc.SetConfig(ctxA, "keel/secret_url", "A-value")
	// Org B cannot read org A's key.
	if _, err := svc.GetConfig(ctxB, "keel/secret_url"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("orgB read of orgA key err = %v, want ErrNotFound", err)
	}
	// Org B's list is empty.
	items, _ := svc.ListConfig(ctxB, "")
	if len(items) != 0 {
		t.Fatalf("orgB sees %d items, want 0", len(items))
	}
	// Org A still sees its own.
	if got, err := svc.GetConfig(ctxA, "keel/secret_url"); err != nil || got.Value != "A-value" {
		t.Fatalf("orgA read: %v / %q", err, got.Value)
	}
}

func TestPurgeOrg_Store(t *testing.T) {
	svc := newTestService(t)
	ctx := authCtx("keel", "cw")
	_, _ = svc.SetConfig(ctx, "keel/x", "v")
	_, _ = svc.SetSecret(ctx, "keel/tok", "shh")
	if err := svc.PurgeOrg(ctx, "cw"); err != nil {
		t.Fatalf("PurgeOrg: %v", err)
	}
	cfg, _ := svc.ListConfig(ctx, "")
	sec, _ := svc.ListSecrets(ctx, "")
	if len(cfg) != 0 || len(sec) != 0 {
		t.Fatalf("after purge: %d config, %d secrets", len(cfg), len(sec))
	}
}

// auditCount returns the number of audit_log rows for (org, event) optionally
// filtered to a specific path ("" = any path).
func auditCount(t *testing.T, svc *Service, org, event, path string) int {
	t.Helper()
	var n int
	var err error
	if path == "" {
		err = svc.db.QueryRow(
			`SELECT COUNT(*) FROM audit_log WHERE org=? AND event=?`, org, event).Scan(&n)
	} else {
		err = svc.db.QueryRow(
			`SELECT COUNT(*) FROM audit_log WHERE org=? AND event=? AND path=?`,
			org, event, path).Scan(&n)
	}
	if err != nil {
		t.Fatalf("auditCount: %v", err)
	}
	return n
}

// I1: SetSecret must commit its write and audit row atomically. After N
// concurrent SetSecret on the same path, the secret round-trips cleanly, the
// version reflects every commit, and the secret.set audit count matches the
// number of successful writes (no torn write-without-audit or vice versa).
func TestSetSecret_Transactional_Concurrent(t *testing.T) {
	svc := newTestService(t)
	ctx := authCtx("keel", "cw")

	const n = 16
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if _, err := svc.SetSecret(ctx, "keel/tok", fmt.Sprintf("v-%d", i)); err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent SetSecret: %v", err)
	}

	// The secret still decrypts to some valid written value.
	got, err := svc.GetSecret(ctx, "keel/tok")
	if err != nil {
		t.Fatalf("GetSecret after concurrent writes: %v", err)
	}
	if got.Value == "" {
		t.Fatal("secret value empty after concurrent writes")
	}

	// Exactly one row exists, and its version equals the number of writes.
	metas, err := svc.ListSecrets(ctx, "keel/tok")
	if err != nil {
		t.Fatalf("ListSecrets: %v", err)
	}
	if len(metas) != 1 {
		t.Fatalf("want 1 secret row, got %d", len(metas))
	}
	if metas[0].Version != n {
		t.Fatalf("version = %d, want %d (one bump per committed write)", metas[0].Version, n)
	}

	// One audit row per write — write and audit committed together.
	if c := auditCount(t, svc, "cw", "secret.set", "keel/tok"); c != n {
		t.Fatalf("secret.set audit rows = %d, want %d (audit must commit with the write)", c, n)
	}
}

// I3: ResolveConfig with includeSecrets must leave an audit trail naming each
// decrypted secret path (secure-reads emit events), just as GetSecret does.
func TestResolveConfig_AuditsDecryptedSecrets(t *testing.T) {
	svc := newTestService(t)
	ctx := authCtx("keel", "cw")

	_, _ = svc.SetConfig(ctx, "keel/prod/provider", "ollama")
	_, _ = svc.SetSecret(ctx, "_global/api_key", "global-key")
	_, _ = svc.SetSecret(ctx, "keel/token", "svc-token")
	_, _ = svc.SetSecret(ctx, "keel/prod/db_password", "env-pw")

	before := auditCount(t, svc, "cw", "secret.read", "")

	items, err := svc.ResolveConfig(ctx, "keel", "prod", true)
	if err != nil {
		t.Fatalf("ResolveConfig+secrets: %v", err)
	}

	// Collect the source paths of the secrets that came back.
	var gotSecret bool
	for _, it := range items {
		if it.IsSecret {
			gotSecret = true
		}
	}
	if !gotSecret {
		t.Fatal("expected at least one secret in resolve result")
	}

	// An audit row must name each decrypted secret's stored path.
	for _, p := range []string{"_global/api_key", "keel/token", "keel/prod/db_password"} {
		if c := auditCount(t, svc, "cw", "secret.read", p); c < 1 {
			t.Fatalf("no secret.read audit row for resolved path %q", p)
		}
	}

	// And the total count grew by the number of decrypted secrets.
	after := auditCount(t, svc, "cw", "secret.read", "")
	if after-before < 3 {
		t.Fatalf("secret.read audit rows grew by %d, want >=3", after-before)
	}
}

// I3: a resolve WITHOUT secrets writes no secret.read rows.
func TestResolveConfig_NoSecrets_NoSecretAudit(t *testing.T) {
	svc := newTestService(t)
	ctx := authCtx("keel", "cw")
	_, _ = svc.SetSecret(ctx, "keel/token", "svc-token")

	before := auditCount(t, svc, "cw", "secret.read", "")
	if _, err := svc.ResolveConfig(ctx, "keel", "prod", false); err != nil {
		t.Fatalf("ResolveConfig: %v", err)
	}
	if after := auditCount(t, svc, "cw", "secret.read", ""); after != before {
		t.Fatalf("resolve without secrets wrote %d secret.read rows", after-before)
	}
}

func TestConfig_RecreateAfterDelete_ContinuesVersions(t *testing.T) {
	svc := newTestService(t)
	ctx := authCtx("keel", "cw")

	if _, err := svc.SetConfig(ctx, "keel/recreate", "v1"); err != nil {
		t.Fatalf("SetConfig: %v", err)
	}
	if _, err := svc.SetConfig(ctx, "keel/recreate", "v2"); err != nil {
		t.Fatalf("SetConfig 2: %v", err)
	}
	if err := svc.DeleteConfig(ctx, "keel/recreate"); err != nil {
		t.Fatalf("DeleteConfig: %v", err)
	}
	// history is append-only; a re-created path must continue the sequence,
	// not collide with the surviving history rows
	it, err := svc.SetConfig(ctx, "keel/recreate", "v3")
	if err != nil {
		t.Fatalf("SetConfig after delete: %v", err)
	}
	if it.Version != 3 {
		t.Fatalf("recreated version = %d, want 3", it.Version)
	}
}
