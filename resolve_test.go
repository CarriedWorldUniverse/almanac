package almanac

import "testing"

// resolveMap turns a resolve result into key→item for easy assertions.
func resolveMap(items []ConfigItem) map[string]ConfigItem {
	m := map[string]ConfigItem{}
	for _, it := range items {
		m[it.Path] = it
	}
	return m
}

func TestResolve_Precedence(t *testing.T) {
	svc := newTestService(t)
	ctx := authCtx("keel", "cw")

	// Same bare key "provider" defined at three layers.
	_, _ = svc.SetConfig(ctx, "_global/provider", "global-default")
	_, _ = svc.SetConfig(ctx, "keel/provider", "service-level")
	_, _ = svc.SetConfig(ctx, "keel/prod/provider", "env-level")
	// Keys defined at only one layer.
	_, _ = svc.SetConfig(ctx, "_global/gemma_base_url", "http://gemma")
	_, _ = svc.SetConfig(ctx, "keel/idle_timeout", "30s")

	items, err := svc.ResolveConfig(ctx, "keel", "prod", false)
	if err != nil {
		t.Fatalf("ResolveConfig: %v", err)
	}
	m := resolveMap(items)

	// env layer wins for provider.
	if m["provider"].Value != "env-level" {
		t.Fatalf("provider = %q, want env-level", m["provider"].Value)
	}
	if m["provider"].SourceLayer != "keel/prod" {
		t.Fatalf("provider source = %q, want keel/prod", m["provider"].SourceLayer)
	}
	// global-only key present, tagged _global.
	if m["gemma_base_url"].Value != "http://gemma" || m["gemma_base_url"].SourceLayer != "_global" {
		t.Fatalf("gemma_base_url = %+v", m["gemma_base_url"])
	}
	// service-only key present, tagged keel.
	if m["idle_timeout"].Value != "30s" || m["idle_timeout"].SourceLayer != "keel" {
		t.Fatalf("idle_timeout = %+v", m["idle_timeout"])
	}
}

func TestResolve_ServiceOverridesGlobal_NoEnv(t *testing.T) {
	svc := newTestService(t)
	ctx := authCtx("keel", "cw")
	_, _ = svc.SetConfig(ctx, "_global/provider", "global")
	_, _ = svc.SetConfig(ctx, "keel/provider", "service")

	// Resolve WITHOUT env — service layer is the most specific.
	items, err := svc.ResolveConfig(ctx, "keel", "", false)
	if err != nil {
		t.Fatalf("ResolveConfig: %v", err)
	}
	m := resolveMap(items)
	if m["provider"].Value != "service" || m["provider"].SourceLayer != "keel" {
		t.Fatalf("provider = %+v, want service@keel", m["provider"])
	}
}

func TestResolve_MissingLayersSkipped(t *testing.T) {
	svc := newTestService(t)
	ctx := authCtx("keel", "cw")
	// Only a global key exists; service/env layers are empty.
	_, _ = svc.SetConfig(ctx, "_global/only", "g")

	items, err := svc.ResolveConfig(ctx, "keel", "prod", false)
	if err != nil {
		t.Fatalf("ResolveConfig: %v", err)
	}
	m := resolveMap(items)
	if len(m) != 1 || m["only"].SourceLayer != "_global" {
		t.Fatalf("resolve with empty layers = %+v", m)
	}
}

func TestResolve_DoesNotLeakOtherService(t *testing.T) {
	svc := newTestService(t)
	ctx := authCtx("keel", "cw")
	_, _ = svc.SetConfig(ctx, "keel/provider", "keel-val")
	_, _ = svc.SetConfig(ctx, "maren/provider", "maren-val")

	items, _ := svc.ResolveConfig(ctx, "keel", "prod", false)
	m := resolveMap(items)
	if m["provider"].Value != "keel-val" {
		t.Fatalf("provider = %q, want keel-val (maren must not leak)", m["provider"].Value)
	}
}

func TestResolve_IncludesSecretsWhenAuthorized(t *testing.T) {
	svc := newTestService(t)
	ctx := authCtx("keel", "cw")
	_, _ = svc.SetConfig(ctx, "keel/provider", "ollama")
	_, _ = svc.SetSecret(ctx, "keel/prod/api_token", "tok-123")

	// Without secrets.
	plain, _ := svc.ResolveConfig(ctx, "keel", "prod", false)
	if _, ok := resolveMap(plain)["api_token"]; ok {
		t.Fatal("secret leaked into config-only resolve")
	}

	// With secrets — decrypted and tagged is_secret + env layer.
	withSec, err := svc.ResolveConfig(ctx, "keel", "prod", true)
	if err != nil {
		t.Fatalf("ResolveConfig+secrets: %v", err)
	}
	m := resolveMap(withSec)
	if m["api_token"].Value != "tok-123" || !m["api_token"].IsSecret {
		t.Fatalf("api_token = %+v", m["api_token"])
	}
	if m["api_token"].SourceLayer != "keel/prod" {
		t.Fatalf("api_token source = %q", m["api_token"].SourceLayer)
	}
	if m["provider"].Value != "ollama" {
		t.Fatalf("plain config missing in merged resolve: %+v", m["provider"])
	}
}

func TestResolve_SecretOverridesByLayer(t *testing.T) {
	svc := newTestService(t)
	ctx := authCtx("keel", "cw")
	_, _ = svc.SetSecret(ctx, "_global/shared", "global-secret")
	_, _ = svc.SetSecret(ctx, "keel/prod/shared", "env-secret")

	items, _ := svc.ResolveConfig(ctx, "keel", "prod", true)
	m := resolveMap(items)
	if m["shared"].Value != "env-secret" || m["shared"].SourceLayer != "keel/prod" {
		t.Fatalf("shared secret = %+v, want env-secret@keel/prod", m["shared"])
	}
}
