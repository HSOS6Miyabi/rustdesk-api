# Client installer checksum storage

The installer task is queried by its existing task ID and listed using existing task indexes. This change adds no checksum lookup index or permission.

- PostgreSQL / TimescaleDB stores `client_build_tasks.sha256` as a nullable `bytea`. A present value is exactly 32 bytes, and a ready installer must have a value. Pending retries have no checksum.
- The admin API still returns `sha256` as a lowercase 64-character hexadecimal string, or an empty string when no digest is present. Existing building/failed status, claims, task IDs and permissions are unchanged.
- New downloads still verify the size and hash of the **opened** installer descriptor and serve that same descriptor. A rejected checksum or failed publication never creates a ready task.
- Upgrades hold the existing RustDesk schema migration lock and explicitly decode validated historical values before automatic schema work. Empty historical unready values map to SQL NULL. Malformed historical digests and ready tasks without a digest stop the upgrade with a row count; no raw digest is logged, and the transaction leaves rows and the migration checkpoint unchanged.
- Stop old application writers before migrating. An offline legacy conversion which carries the older textual schema is upgraded through this same startup migration. An application built for the old text column must not be restarted on the new schema.
- The non-main preview uses the next version on its exact .157 parent solely for isolated CI. Reconcile the migration ordinal with any other candidate before integration; do not deploy this preview.

The native Timescale gate checks legacy rollback, recreation of the integrity constraint, numeric metadata preservation, raw and wire equivalence, and one measured point-read comparison. The comparison times a prepared task ID read plus checksum conversion/validation from a synthetic smaller record, not full installer hashing, HTTP, or provider requests. It is an observation, not a latency promise or an acceptance threshold.
