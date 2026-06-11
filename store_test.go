package almanac

import (
	"errors"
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
