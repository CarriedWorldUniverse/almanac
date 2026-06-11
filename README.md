# almanac

**The configuration & internal-secrets pillar of [Carried World](https://github.com/CarriedWorldUniverse) — the config engine every consumer reads to *be itself*.**

> **Status:** design (2026-06-12). Spec in [`docs/`](docs/2026-06-12-almanac-config-pillar-design.md); implementation not yet begun.

Configuration on the platform was scattered across env vars, kubectl secrets, values files, sqld columns, and init-containers — with no single plane owning *"what does this consumer need to know, and which parts are secret."* almanac is that plane.

Modeled on AWS SSM **Parameter Store** + **Secrets Manager**:

- **Hierarchical paths** — `/<org>/<service>/<env>/<key>`; the path is the namespace.
- **Two tiers** — `Parameter` (cleartext config) and `SecureParameter` (casket-sealed secret), same path model.
- **Layered resolution** — `_global ← org ← service ← env`, most-specific-wins, each resolved key tagged with its source layer (always answer *why* a value is what it is).
- **Live-reload** — consumers `Watch` their subtree and pick up changes without restarting; `cw config set …` is an instant control surface.
- **Versioned + audited** — every write is a new version; writes and secret-reads emit [ledger](https://github.com/CarriedWorldUniverse/ledger) events.

## Where it sits

A CWB pillar, sibling to herald/ledger/commonplace/cairn/custodian, on the shared crypto+identity substrate:

- **[casket](https://github.com/CarriedWorldUniverse/casket-go)** seals `SecureParameter` values — each under a key derived from the org seed *and its path* (`KDF(org_seed, path)`, path-bound AAD), so a secret only decrypts at its own path in its own org.
- **[herald](https://github.com/CarriedWorldUniverse/herald)** scopes access — read/write grants on path subtrees (IAM-for-config); the org seed derives from herald's org base key (one derivation tree, no second root).
- **[custodian](https://github.com/CarriedWorldUniverse/custodian)** is the *sibling*, not the same thing: custodian brokers *external* credentials (acting as a user on someone else's service, per-use, human-unlock); almanac serves the platform's *own* internal config + secrets (high-read, machine, live). custodian itself reads its config from almanac.

## Faces

- **gRPC** (`AlmanacService`) — `Get` · `Resolve` · `Set` · `Delete` · `History` · `Watch`, over mTLS behind interchange.
- **`cw config`** — the CLI (`get|set|resolve|ls|history|watch`); the substrate every other client wraps.
- **MCP** — aspects read/manage their own config subtree from within a turn.
- **Sidecar / init-container** — materializes config → env/files for pods that can't speak gRPC live (replaces the hand-written secret/env pattern), with an optional Watch sidecar for live rewrite-and-signal.

## License

[Apache-2.0](LICENSE).
