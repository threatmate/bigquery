# ThreatMate's fork of go-gorm/bigquery

ThreatMate builds with this fork in place of `gorm.io/driver/bigquery`, through a `replace` in
its `go.mod`. This page says what the fork carries and when it can go away.

## What it carries

- **The migrator fix** (upstream PR https://github.com/go-gorm/bigquery/pull/48, open since
  2026-09-01). Upstream's `CurrentDatabase()` runs `SELECT CURRENT_DATABASE()`, which BigQuery
  does not support. Its `HasTable()` queries `INFORMATION_SCHEMA` without the dataset qualifier
  BigQuery requires.
- **`driver.NewConnector`**: a `database/sql` connector whose clients take extra client options,
  such as a token source a connection string can't carry.
- This repository's own CI, Dependabot configuration and lint fixes.

## Branches and tags

- `master` follows upstream and carries none of the above.
- `tm/consume-v1.2.1` is upstream `v1.2.1` plus the changes above. Releases are tagged from it as
  `v1.2.1-tm.N`, and the consumer's `go.mod` names a tag, never a branch.
- To take an upstream release: start a new `tm/consume-<version>` branch from upstream's tag,
  carry the changes across, and tag it `v<version>-tm.1`.

## When it can go away

Once upstream ships both the migrator fix and a way to pass client options, the consumer can drop
its `replace`. The consumer's weekly dependency check looks at each new upstream release and
reports whether it still lacks either one. It does not look at upstream commits that are not yet in
a release.
