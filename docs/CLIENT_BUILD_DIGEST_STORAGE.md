# Client installer checksum storage

The installer task is queried by its existing task ID and listed using existing task indexes. This change adds no checksum lookup index or permission.

- PostgreSQL / TimescaleDB stores `client_build_tasks.sha256` as a nullable `bytea`. A present value is exactly 32 bytes, and a ready installer must have a value. Pending retries have no checksum.
- The admin API still returns `sha256` as a lowercase 64-character hexadecimal string, or an empty string when no digest is present. Existing building/failed status, claims, task IDs and permissions are unchanged.
- New downloads still verify the size and hash of the **opened** installer descriptor and serve that same descriptor. A rejected checksum or failed publication never creates a ready task.
- Upgrades hold the existing RustDesk schema migration lock and explicitly decode validated historical values before automatic schema work. Empty historical unready values map to SQL NULL. Malformed historical digests and ready tasks without a digest stop the upgrade with a row count; no raw digest is logged, and the transaction leaves rows and the migration checkpoint unchanged.
- Stop old application writers before migrating. An offline legacy conversion which carries the older textual schema is upgraded through this same startup migration. An application built for the old text column must not be restarted on the new schema.
- This isolated candidate uses migration version 296 after the released API .159 schema 295. The action/RustDesk audit IP and outbound reason proposals are not included. Do not deploy the preview head or run it concurrently with old writers.

The native Timescale gate checks legacy rollback, recreation of the integrity constraint, numeric metadata preservation, raw and wire equivalence, and one measured point-read comparison. The comparison times a prepared task ID read plus checksum conversion/validation from a synthetic smaller record, not full installer hashing, HTTP, or provider requests. It is an observation, not a latency promise or an acceptance threshold.

Earlier native baseline: 32,768 synthetic tasks and 640 prepared point reads per arm; p95 text+decode 263.631 µs vs binary 263.163 µs. This is near neutral, not a speedup claim. Digest payload 64→32 bytes; whole table/index footprint is not inferred. No index is added.
