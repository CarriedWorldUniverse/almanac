package almanac

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Error sentinels mapped to gRPC codes by toStatus (grpcserver.go).
var (
	ErrNotFound    = errors.New("almanac: not found")
	ErrInvalidPath = errors.New("almanac: invalid path")
	ErrNoSeed      = errors.New("almanac: org seed unavailable")
)

// ConfigItem is the internal representation of one resolved key.
type ConfigItem struct {
	Path        string
	Value       string
	IsSecret    bool
	Version     int64
	SourceLayer string
	CreatedAt   string
	UpdatedAt   string
}

// SecretMeta describes a secret without its plaintext.
type SecretMeta struct {
	Path      string
	Version   int64
	CreatedAt string
	UpdatedAt string
	Writer    string
}

// writeTxOpts forces read-modify-write transactions to begin as IMMEDIATE
// (write-locking) transactions. With the ncruces sqlite driver a serializable
// isolation level maps to BEGIN IMMEDIATE, so concurrent writers serialize on
// the write lock (honouring the DSN's _busy_timeout) instead of deferring the
// lock acquisition and failing with "database is locked" on upgrade.
var writeTxOpts = &sql.TxOptions{Isolation: sql.LevelSerializable}

func nowRFC3339() string { return time.Now().UTC().Format(time.RFC3339) }

// normalizePath trims surrounding slashes and whitespace and rejects empties.
// Paths are stored slash-free at the edges (e.g. "_global/gemma_base_url",
// "keel/prod/provider") so prefix logic and layer-merging are consistent.
func normalizePath(path string) (string, error) {
	p := strings.Trim(strings.TrimSpace(path), "/")
	if p == "" {
		return "", ErrInvalidPath
	}
	return p, nil
}

// --- plain config ---

// SetConfig creates or updates a plain parameter, bumping its version and
// appending a history row. Org comes from the auth context.
func (s *Service) SetConfig(ctx context.Context, path, value string) (*ConfigItem, error) {
	claims := AuthFromContext(ctx)
	if claims == nil {
		return nil, fmt.Errorf("almanac: SetConfig: no auth in context")
	}
	p, err := normalizePath(path)
	if err != nil {
		return nil, err
	}
	now := nowRFC3339()

	tx, err := s.db.BeginTx(ctx, writeTxOpts)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var version int64
	var createdAt string
	err = tx.QueryRowContext(ctx,
		`SELECT version, created_at FROM config_items WHERE org = ? AND path = ?`,
		claims.Org, p).Scan(&version, &createdAt)
	switch {
	case err == sql.ErrNoRows:
		// history is append-only and survives delete: a re-created path must
		// continue its version sequence, not collide with old history rows
		if err := tx.QueryRowContext(ctx,
			`SELECT COALESCE(MAX(version), 0) + 1 FROM config_history WHERE org = ? AND path = ?`,
			claims.Org, p).Scan(&version); err != nil {
			return nil, err
		}
		createdAt = now
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO config_items (org, path, value, is_secret, version, created_at, updated_at, writer)
			 VALUES (?, ?, ?, 0, ?, ?, ?, ?)`,
			claims.Org, p, value, version, createdAt, now, claims.Sub); err != nil {
			return nil, err
		}
	case err != nil:
		return nil, err
	default:
		version++
		if _, err := tx.ExecContext(ctx,
			`UPDATE config_items SET value = ?, version = ?, updated_at = ?, writer = ?
			 WHERE org = ? AND path = ?`,
			value, version, now, claims.Sub, claims.Org, p); err != nil {
			return nil, err
		}
	}

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO config_history (org, path, version, value, writer, at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		claims.Org, p, version, value, claims.Sub, now); err != nil {
		return nil, err
	}
	s.auditTx(ctx, tx, claims, "config.set", p, "ok", "")
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &ConfigItem{
		Path: p, Value: value, Version: version,
		CreatedAt: createdAt, UpdatedAt: now,
	}, nil
}

// GetConfig fetches a single plain parameter by exact path.
func (s *Service) GetConfig(ctx context.Context, path string) (*ConfigItem, error) {
	claims := AuthFromContext(ctx)
	if claims == nil {
		return nil, fmt.Errorf("almanac: GetConfig: no auth in context")
	}
	p, err := normalizePath(path)
	if err != nil {
		return nil, err
	}
	var it ConfigItem
	it.Path = p
	err = s.db.QueryRowContext(ctx,
		`SELECT value, version, created_at, updated_at FROM config_items
		 WHERE org = ? AND path = ?`, claims.Org, p).
		Scan(&it.Value, &it.Version, &it.CreatedAt, &it.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &it, nil
}

// ListConfig lists plain parameters under prefix (empty prefix = whole org).
func (s *Service) ListConfig(ctx context.Context, prefix string) ([]ConfigItem, error) {
	claims := AuthFromContext(ctx)
	if claims == nil {
		return nil, fmt.Errorf("almanac: ListConfig: no auth in context")
	}
	pfx := strings.Trim(strings.TrimSpace(prefix), "/")
	rows, err := s.queryByPrefix(ctx, "config_items",
		"path, value, version, created_at, updated_at", claims.Org, pfx)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ConfigItem
	for rows.Next() {
		var it ConfigItem
		if err := rows.Scan(&it.Path, &it.Value, &it.Version, &it.CreatedAt, &it.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// DeleteConfig removes a plain parameter. Returns ErrNotFound if absent.
func (s *Service) DeleteConfig(ctx context.Context, path string) error {
	claims := AuthFromContext(ctx)
	if claims == nil {
		return fmt.Errorf("almanac: DeleteConfig: no auth in context")
	}
	p, err := normalizePath(path)
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM config_items WHERE org = ? AND path = ?`, claims.Org, p)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	s.audit(ctx, claims, "config.delete", p, "ok", "")
	return nil
}

// --- secrets ---

// SetSecret seals and stores a secret, bumping its version. Org from context.
func (s *Service) SetSecret(ctx context.Context, path, plaintext string) (*SecretMeta, error) {
	claims := AuthFromContext(ctx)
	if claims == nil {
		return nil, fmt.Errorf("almanac: SetSecret: no auth in context")
	}
	p, err := normalizePath(path)
	if err != nil {
		return nil, err
	}
	seed, err := s.seeds.OrgSeed(ctx, claims.Org)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNoSeed, err)
	}
	env, keyRef, err := sealSecret(seed, claims.Org, p, []byte(plaintext))
	if err != nil {
		return nil, err
	}
	now := nowRFC3339()
	sealedB64 := base64.StdEncoding.EncodeToString(env)
	keyRefB64 := base64.StdEncoding.EncodeToString(keyRef[:])

	tx, err := s.db.BeginTx(ctx, writeTxOpts)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var version int64
	var createdAt string
	err = tx.QueryRowContext(ctx,
		`SELECT version, created_at FROM secret_items WHERE org = ? AND path = ?`,
		claims.Org, p).Scan(&version, &createdAt)
	switch {
	case err == sql.ErrNoRows:
		version = 1
		createdAt = now
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO secret_items (org, path, sealed_value_b64, keyref_b64, version, created_at, updated_at, writer)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			claims.Org, p, sealedB64, keyRefB64, version, createdAt, now, claims.Sub); err != nil {
			return nil, err
		}
	case err != nil:
		return nil, err
	default:
		version++
		if _, err := tx.ExecContext(ctx,
			`UPDATE secret_items SET sealed_value_b64 = ?, keyref_b64 = ?, version = ?, updated_at = ?, writer = ?
			 WHERE org = ? AND path = ?`,
			sealedB64, keyRefB64, version, now, claims.Sub, claims.Org, p); err != nil {
			return nil, err
		}
	}
	s.auditTx(ctx, tx, claims, "secret.set", p, "ok", "")
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &SecretMeta{
		Path: p, Version: version, CreatedAt: createdAt, UpdatedAt: now, Writer: claims.Sub,
	}, nil
}

// GetSecret fetches and decrypts a single secret, returning plaintext in Value.
func (s *Service) GetSecret(ctx context.Context, path string) (*ConfigItem, error) {
	claims := AuthFromContext(ctx)
	if claims == nil {
		return nil, fmt.Errorf("almanac: GetSecret: no auth in context")
	}
	p, err := normalizePath(path)
	if err != nil {
		return nil, err
	}
	var sealedB64 string
	var it ConfigItem
	it.Path = p
	it.IsSecret = true
	err = s.db.QueryRowContext(ctx,
		`SELECT sealed_value_b64, version, created_at, updated_at FROM secret_items
		 WHERE org = ? AND path = ?`, claims.Org, p).
		Scan(&sealedB64, &it.Version, &it.CreatedAt, &it.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	sealedBytes, err := base64.StdEncoding.DecodeString(sealedB64)
	if err != nil {
		return nil, fmt.Errorf("almanac: GetSecret: decode envelope: %w", err)
	}
	seed, err := s.seeds.OrgSeed(ctx, claims.Org)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNoSeed, err)
	}
	plaintext, err := openSecret(seed, claims.Org, p, sealedBytes)
	if err != nil {
		return nil, err
	}
	it.Value = string(plaintext)
	s.audit(ctx, claims, "secret.read", p, "ok", "")
	return &it, nil
}

// ListSecrets lists secret metadata under prefix — never plaintext.
func (s *Service) ListSecrets(ctx context.Context, prefix string) ([]SecretMeta, error) {
	claims := AuthFromContext(ctx)
	if claims == nil {
		return nil, fmt.Errorf("almanac: ListSecrets: no auth in context")
	}
	pfx := strings.Trim(strings.TrimSpace(prefix), "/")
	rows, err := s.queryByPrefix(ctx, "secret_items",
		"path, version, created_at, updated_at, writer", claims.Org, pfx)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SecretMeta
	for rows.Next() {
		var m SecretMeta
		if err := rows.Scan(&m.Path, &m.Version, &m.CreatedAt, &m.UpdatedAt, &m.Writer); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// DeleteSecret removes a secret. Returns ErrNotFound if absent.
func (s *Service) DeleteSecret(ctx context.Context, path string) error {
	claims := AuthFromContext(ctx)
	if claims == nil {
		return fmt.Errorf("almanac: DeleteSecret: no auth in context")
	}
	p, err := normalizePath(path)
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM secret_items WHERE org = ? AND path = ?`, claims.Org, p)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	s.audit(ctx, claims, "secret.delete", p, "ok", "")
	return nil
}

// --- layered resolution ---

// ResolveConfig merges the precedence stack for (org, service, env) and returns
// every effective key tagged with its source layer. Precedence, least- to
// most-specific:
//
//	_global  ←  <service>  ←  <service>/<env>
//
// Keys are the bare segment after the layer prefix (e.g. "_global/provider" and
// "keel/provider" both resolve to key "provider"; the keel layer wins). When
// includeSecrets is true (caller holds secret:read) secrets join the merge,
// decrypted, and are tagged is_secret.
func (s *Service) ResolveConfig(ctx context.Context, service, env string, includeSecrets bool) ([]ConfigItem, error) {
	claims := AuthFromContext(ctx)
	if claims == nil {
		return nil, fmt.Errorf("almanac: ResolveConfig: no auth in context")
	}
	service = strings.Trim(strings.TrimSpace(service), "/")
	env = strings.Trim(strings.TrimSpace(env), "/")

	// Layers in precedence order (later overrides earlier).
	type layer struct {
		name   string // source_layer tag
		prefix string // path prefix that defines the layer
	}
	layers := []layer{{name: "_global", prefix: "_global"}}
	if service != "" {
		layers = append(layers, layer{name: service, prefix: service})
		if env != "" {
			el := service + "/" + env
			layers = append(layers, layer{name: el, prefix: el})
		}
	}

	merged := map[string]ConfigItem{}

	// apply folds one layer's items into the merge. A path participates only if
	// it lives under `prefix/`; its bare key is the suffix after the prefix.
	// Because layers are walked least- to most-specific, a later layer's write
	// to the same bare key overrides an earlier one — most-specific wins.
	//
	// More-specific layers' prefixes are themselves under a parent layer's
	// prefix (e.g. "keel/prod" is under "keel"), so the service layer must skip
	// paths that actually belong to the env layer. excludeUnder carries the
	// child layer prefixes to exclude from a parent.
	apply := func(prefix, layerName string, excludeUnder []string, items []ConfigItem, isSecret bool) {
		for _, it := range items {
			if !strings.HasPrefix(it.Path, prefix+"/") {
				continue
			}
			skip := false
			for _, ex := range excludeUnder {
				if strings.HasPrefix(it.Path, ex+"/") {
					skip = true
					break
				}
			}
			if skip {
				continue
			}
			key := strings.TrimPrefix(it.Path, prefix+"/")
			it.Path = key
			it.SourceLayer = layerName
			it.IsSecret = isSecret
			merged[key] = it
		}
	}

	// Build, per layer, the set of more-specific layer prefixes to exclude.
	childPrefixes := func(idx int) []string {
		var out []string
		for j := idx + 1; j < len(layers); j++ {
			out = append(out, layers[j].prefix)
		}
		return out
	}

	for i, l := range layers {
		excl := childPrefixes(i)
		cfg, err := s.ListConfig(ctx, l.prefix)
		if err != nil {
			return nil, err
		}
		apply(l.prefix, l.name, excl, cfg, false)

		if includeSecrets {
			metas, err := s.ListSecrets(ctx, l.prefix)
			if err != nil {
				return nil, err
			}
			if len(metas) == 0 {
				continue
			}
			seed, err := s.seeds.OrgSeed(ctx, claims.Org)
			if err != nil {
				return nil, fmt.Errorf("%w: %v", ErrNoSeed, err)
			}

			// Batch-fetch every sealed value for this layer in one query
			// (avoids the per-secret N+1 round-trip).
			sealedByPath, err := s.sealedValues(ctx, claims.Org, metas)
			if err != nil {
				return nil, err
			}

			secItems := make([]ConfigItem, 0, len(metas))
			for _, m := range metas {
				sealedBytes, ok := sealedByPath[m.Path]
				if !ok {
					// Row vanished between ListSecrets and the batch fetch.
					return nil, ErrNotFound
				}
				pt, err := openSecret(seed, claims.Org, m.Path, sealedBytes)
				if err != nil {
					return nil, err
				}
				// Secure-read: every decrypted secret leaves an audit row
				// naming the accessed path (spec §3), matching GetSecret.
				s.audit(ctx, claims, "secret.read", m.Path, "ok", "resolve")
				secItems = append(secItems, ConfigItem{
					Path: m.Path, Value: string(pt), Version: m.Version,
					CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt,
				})
			}
			apply(l.prefix, l.name, excl, secItems, true)
		}
	}

	out := make([]ConfigItem, 0, len(merged))
	for _, it := range merged {
		out = append(out, it)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

// --- purge ---

// PurgeOrg removes the caller's entire org config + secret tree (and history,
// seeds, audit). Destructive; gated on almanac:purge at the handler.
func (s *Service) PurgeOrg(ctx context.Context, org string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, t := range []string{"config_items", "config_history", "secret_items", "org_seeds", "audit_log"} {
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+t+" WHERE org = ?", org); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// --- helpers ---

// queryByPrefix selects org-scoped rows whose path equals prefix exactly OR
// lives under prefix/ — so prefix "keel" matches "keel" and "keel/prod/x" but
// NOT a sibling "keelish/x". Empty prefix matches the whole org. LIKE
// metacharacters in the prefix are escaped so % and _ behave literally.
func (s *Service) queryByPrefix(ctx context.Context, table, cols, org, prefix string) (*sql.Rows, error) {
	if prefix == "" {
		return s.db.QueryContext(ctx,
			"SELECT "+cols+" FROM "+table+" WHERE org = ? ORDER BY path", org)
	}
	esc := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(prefix)
	return s.db.QueryContext(ctx,
		"SELECT "+cols+" FROM "+table+
			` WHERE org = ? AND (path = ? OR path LIKE ? ESCAPE '\') ORDER BY path`,
		org, prefix, esc+`/%`)
}

// sealedValues fetches and base64-decodes the sealed envelopes for the given
// secret metas in a single org-scoped query (IN (...)), returning path→bytes.
// This replaces the per-secret N+1 fetch in ResolveConfig.
func (s *Service) sealedValues(ctx context.Context, org string, metas []SecretMeta) (map[string][]byte, error) {
	if len(metas) == 0 {
		return map[string][]byte{}, nil
	}
	placeholders := make([]string, len(metas))
	args := make([]any, 0, len(metas)+1)
	args = append(args, org)
	for i, m := range metas {
		placeholders[i] = "?"
		args = append(args, m.Path)
	}
	q := `SELECT path, sealed_value_b64 FROM secret_items WHERE org = ? AND path IN (` +
		strings.Join(placeholders, ",") + `)`
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string][]byte, len(metas))
	for rows.Next() {
		var path, sealedB64 string
		if err := rows.Scan(&path, &sealedB64); err != nil {
			return nil, err
		}
		sealedBytes, err := base64.StdEncoding.DecodeString(sealedB64)
		if err != nil {
			return nil, fmt.Errorf("almanac: decode sealed envelope for %q: %w", path, err)
		}
		out[path] = sealedBytes
	}
	return out, rows.Err()
}

// --- audit ---

func (s *Service) audit(ctx context.Context, c *AuthClaims, event, path, status, reason string) {
	_, _ = s.db.ExecContext(ctx,
		`INSERT INTO audit_log (org, actor, event, path, status, reason, at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		c.Org, c.Sub, event, path, status, reason, nowRFC3339())
}

func (s *Service) auditTx(ctx context.Context, tx *sql.Tx, c *AuthClaims, event, path, status, reason string) {
	_, _ = tx.ExecContext(ctx,
		`INSERT INTO audit_log (org, actor, event, path, status, reason, at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		c.Org, c.Sub, event, path, status, reason, nowRFC3339())
}
