# Delivery failure reasons

Push and notification outboxes keep their existing JSON response shape and freeform historical error records. Failures classified by a live producer additionally store the stable nullable smallint reason; NULL is intentionally used on success and for unclassified or historical records. No historical messages are parsed or rewritten.

Codes: 1 DNS, 2 timeout, 3 TLS, 4 connection, 5 HTTP rejection, 6 provider rejection, 7 SMTP rejection, 8 configuration/policy, 9 canceled. Timeout wins over the combined DNS/timeout category when the actual typed failure times out. Numeric upstream statuses are safe diagnostics; raw URLs, provider response text, SMTP reply text, content, credentials, and message recipients are not copied to failure details.

The `push_deliveries_reason_readable` and `notification_deliveries_reason_readable` ordinary security-invoker views expose only IDs, codes and labels; no grant goes to PUBLIC. They cannot substitute for existing application row authorization. No index was added, no backfill is performed, and the nullable column is added without rewrite. Runtime records the marker in the already guarded current-claim update only.
