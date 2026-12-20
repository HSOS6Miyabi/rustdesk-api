# RustDesk storage audit (non-production experiment)

This change does not modify models, API payloads, startup migrations, production, or the existing HBBS SQLite importer. The native TimescaleDB fixture compares 150,000 synthetic rows and verifies label parity, host masking, and read-only privileges; measurements are illustrative, not production estimates.

| Candidate | Evidence and proposed handling |
| --- | --- |
| Connection audit action | `model/audit.go` and `service/audit_ownership.go` use closed new/close semantics. Reserve 0 for legacy empty values, 1 new, 2 close; reject unexpected values during migration rather than rewrite. Keep public JSON labels. |
| Login and management IP | Start only with server-observed addresses from the corresponding Gin request context; validate with Go netip, reject zones and CIDR in host fields, nullable unknown. Audit-file/client diagnostics can be untrusted or opaque; do not blanket cast these. |
| Outbox/notification state | Fixed statuses are a candidate, but every compare-and-swap flag, retry lease, partial index, receipt/response and previous status must stay equivalent. Not part of this fixture. |
| Repeated identity | Live normalized entities already use numeric user/group/role IDs. Audit event-time labels are intentional snapshots; do not substitute mutable current labels. Protocol peer IDs, callback references and bearer material are not dictionary entries. |
| HTTP routes and other strings | Prefer a stable normalized route identifier where application-controlled; retain real path only where needed for audit. OAuth providers, custom labels and raw payloads are open sets: keep them text/JSON. |

Expose compact codes and mapped labels in a read-only diagnostic view only to authorized operator/reporting identities (not PUBLIC). App users stay on existing, scoped service authorization. Never backfill an unvalidated legacy corpus or let GORM auto-migrate these production types implicitly.
