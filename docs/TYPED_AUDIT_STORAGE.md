# Typed RustDesk connection-audit actions

PostgreSQL stores connection-audit action as `smallint`: 0 historical empty, 1 close, 2 new. The Go/JSON labels, externally visible lexical order and CSV filter labels are unchanged. Codes follow label order, including the historical empty value; they are permanent once published. The migration verifies the source default collation gives this order before any conversion. Unusual explicit collations are rejected for review. The nonmaterialized `audit_conn_action_readable` view decodes the value, uses invoker permissions, and is not granted to PUBLIC or application users.

The startup migration is transactional with the schema checkpoint. Stop old-version writers before promotion. It refuses unknown historical action values or live conversions over 100,000 rows; arrange an explicitly reviewed migration rather than dropping history. Test the exact release before deployment.

Login-log IP remains text. Two paired tests of the 150,000-row fixture found that native inet plus exact legacy lexical rendering made the 30k-owner list p95 13.6% and 14.4% slower (0.86 and 1.01 ms). Keeping existing sorting and avoiding a new write index outweigh the modest combined footprint reduction. Wire IP fields, historical values and other auth behavior are unchanged.
