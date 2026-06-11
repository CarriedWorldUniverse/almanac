package almanac

import (
	"context"
	"strings"

	"google.golang.org/grpc/metadata"
)

// identityFromMD reads the cwb-* gRPC metadata keys injected by interchange and
// returns AuthClaims + scopes. Returns (nil, nil, false) if either cwb-subject
// or cwb-org is absent (the gateway always sets both for authed requests; their
// absence means the request didn't transit the gateway).
func identityFromMD(ctx context.Context) (claims *AuthClaims, scopes []string, ok bool) {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return nil, nil, false
	}
	get := func(k string) string {
		v := md.Get(k)
		if len(v) == 0 {
			return ""
		}
		return v[0]
	}
	sub := get("cwb-subject")
	org := get("cwb-org")
	if sub == "" || org == "" {
		return nil, nil, false
	}
	c := &AuthClaims{Sub: sub, Org: org}
	sc := strings.Fields(get("cwb-scopes"))
	return c, sc, true
}

// almanac scope vocabulary.
//
//	config:read  → GetConfig / ListConfig / ResolveConfig
//	config:write → SetConfig / DeleteConfig
//	secret:read  → GetSecret / ListSecrets
//	secret:write → SetSecret / DeleteSecret
//	admin:write  → superset of config:* and secret:* (NOT almanac:purge)
//	almanac:purge → PurgeOrg (destructive; must be held explicitly)
const (
	scopeConfigRead  = "config:read"
	scopeConfigWrite = "config:write"
	scopeSecretRead  = "secret:read"
	scopeSecretWrite = "secret:write"
	scopeAdminWrite  = "admin:write"
	scopePurge       = "almanac:purge"
)

// hasScope reports whether the caller holds the required scope. admin:write is
// a superset for the ordinary config:* / secret:* scopes, but NOT for
// almanac:purge (the destructive org-wipe scope, which must be held explicitly).
func hasScope(have []string, need string) bool {
	for _, s := range have {
		if s == need {
			return true
		}
		if s == scopeAdminWrite && need != scopePurge {
			return true
		}
	}
	return false
}
