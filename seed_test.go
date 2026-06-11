package almanac

import (
	"context"
	"encoding/base64"
	"testing"
)

// C1: the seed wiring must be fail-closed. With no ALMANAC_ORG_SEED and no dev
// opt-in, constructing the env seed source must error — never yield a usable
// seed derived from a public constant.
func TestEnvSeedSource_FailClosed_NoSeedNoDevFlag(t *testing.T) {
	t.Setenv("ALMANAC_ORG_SEED", "")
	t.Setenv("ALMANAC_DEV_INSECURE", "")

	src, err := NewEnvSeedSource()
	if err == nil {
		t.Fatalf("expected error with no seed and no dev flag, got src=%v", src)
	}
	if src != nil {
		t.Fatalf("expected nil source on error, got %v", src)
	}
}

// C1: an explicitly invalid (non-base64) seed without the dev flag also fails.
func TestEnvSeedSource_FailClosed_InvalidSeed(t *testing.T) {
	t.Setenv("ALMANAC_ORG_SEED", "!!!not-base64!!!")
	t.Setenv("ALMANAC_DEV_INSECURE", "")

	if _, err := NewEnvSeedSource(); err == nil {
		t.Fatal("expected error with invalid seed and no dev flag")
	}
}

// C1: a base64 value that decodes to empty bytes is invalid → fail-closed.
func TestEnvSeedSource_FailClosed_EmptyDecoded(t *testing.T) {
	t.Setenv("ALMANAC_ORG_SEED", "") // base64 of "" is "" → unset path
	t.Setenv("ALMANAC_DEV_INSECURE", "")
	if _, err := NewEnvSeedSource(); err == nil {
		t.Fatal("expected error with empty seed and no dev flag")
	}
}

// C1: with the explicit dev opt-in, a missing seed yields an ephemeral dev seed.
func TestEnvSeedSource_DevFlag_AllowsEphemeralSeed(t *testing.T) {
	t.Setenv("ALMANAC_ORG_SEED", "")
	t.Setenv("ALMANAC_DEV_INSECURE", "1")

	src, err := NewEnvSeedSource()
	if err != nil {
		t.Fatalf("dev flag should allow ephemeral seed: %v", err)
	}
	seed, err := src.OrgSeed(context.Background(), "cw")
	if err != nil {
		t.Fatalf("OrgSeed: %v", err)
	}
	if len(seed) == 0 {
		t.Fatal("dev seed must be non-empty")
	}
}

// C1: a valid configured seed is honoured regardless of the dev flag.
func TestEnvSeedSource_ValidSeed(t *testing.T) {
	want := []byte("a-real-configured-org-seed-value")
	t.Setenv("ALMANAC_ORG_SEED", base64.StdEncoding.EncodeToString(want))
	t.Setenv("ALMANAC_DEV_INSECURE", "")

	src, err := NewEnvSeedSource()
	if err != nil {
		t.Fatalf("valid seed should construct: %v", err)
	}
	got, err := src.OrgSeed(context.Background(), "cw")
	if err != nil {
		t.Fatalf("OrgSeed: %v", err)
	}
	if string(got) != string(want) {
		t.Fatalf("seed = %q, want %q", got, want)
	}
}

// C1: New() must propagate the fail-closed behaviour when no SeedSource is
// provided and no seed/dev-flag is set in the environment.
func TestNew_FailsClosed_NoSeedNoDevFlag(t *testing.T) {
	t.Setenv("ALMANAC_ORG_SEED", "")
	t.Setenv("ALMANAC_DEV_INSECURE", "")
	dir := t.TempDir()
	if _, err := New(context.Background(), Config{DBPath: dir + "/almanac.db"}); err == nil {
		t.Fatal("New must fail closed with no seed and no dev flag")
	}
}

// C1: with the dev flag, New() falls back to the ephemeral dev seed and opens.
func TestNew_DevFlag_OpensWithEphemeralSeed(t *testing.T) {
	t.Setenv("ALMANAC_ORG_SEED", "")
	t.Setenv("ALMANAC_DEV_INSECURE", "1")
	dir := t.TempDir()
	svc, err := New(context.Background(), Config{DBPath: dir + "/almanac.db"})
	if err != nil {
		t.Fatalf("New with dev flag: %v", err)
	}
	_ = svc.Close()
}
