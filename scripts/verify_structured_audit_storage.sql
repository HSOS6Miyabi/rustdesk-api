\set ON_ERROR_STOP on
CREATE EXTENSION IF NOT EXISTS timescaledb;
CREATE SCHEMA rd_shape_fixture;
SET search_path = rd_shape_fixture, pg_catalog;
CREATE TABLE old_shape(id bigint PRIMARY KEY, ip text NOT NULL, action text NOT NULL);
CREATE TABLE native_shape(id bigint PRIMARY KEY, ip inet CHECK (ip IS NULL OR masklen(ip)=CASE family(ip) WHEN 4 THEN 32 ELSE 128 END), action_code smallint NOT NULL CHECK (action_code IN (0,1,2)));
INSERT INTO old_shape
SELECT i, CASE i%5 WHEN 0 THEN '' WHEN 1 THEN '2001:db8::' || to_hex((i % 65535)+1)
ELSE '198.51.100.' || ((i % 254)+1)::text END,
CASE i%11 WHEN 0 THEN '' WHEN 1 THEN 'close' ELSE 'new' END FROM generate_series(1,150000) i;
INSERT INTO native_shape
SELECT id,NULLIF(ip,'')::inet, CASE action WHEN '' THEN 0 WHEN 'new' THEN 1 WHEN 'close' THEN 2 END
FROM old_shape ORDER BY id;
CREATE INDEX old_shape_action_idx ON old_shape(action,id);
CREATE INDEX native_shape_action_idx ON native_shape(action_code,id);
CREATE VIEW audit_readable WITH (security_invoker=true) AS
SELECT id,ip,action_code,CASE action_code WHEN 0 THEN '' WHEN 1 THEN 'new' WHEN 2 THEN 'close' END AS action
FROM native_shape;
REVOKE ALL ON audit_readable FROM PUBLIC;
CREATE ROLE rd_shape_reporter;
GRANT USAGE ON SCHEMA rd_shape_fixture TO rd_shape_reporter;
GRANT SELECT ON native_shape,audit_readable TO rd_shape_reporter;
DO $$
BEGIN
 IF EXISTS ((SELECT id,coalesce(host(ip),''),action FROM audit_readable EXCEPT SELECT * FROM old_shape)
 UNION ALL (SELECT * FROM old_shape EXCEPT SELECT id,coalesce(host(ip),''),action FROM audit_readable)) THEN
  RAISE EXCEPTION 'external row parity differs';
 END IF;
 IF (SELECT count(*) FROM native_shape WHERE ip <<= '198.51.100.0/24') <> 90000 THEN
  RAISE EXCEPTION 'CIDR behavior differs';
 END IF;
 BEGIN
  INSERT INTO native_shape VALUES (200001,'198.51.100.1',9);
  RAISE EXCEPTION 'unknown action accepted';
 EXCEPTION WHEN check_violation THEN NULL;
 END;
 BEGIN
  INSERT INTO native_shape VALUES (200002,'198.51.100.0/24',1);
  RAISE EXCEPTION 'network prefix stored as host identity';
 EXCEPTION WHEN check_violation THEN NULL;
 END;
 IF has_table_privilege('rd_shape_reporter','rd_shape_fixture.audit_readable','UPDATE') OR has_table_privilege('rd_shape_reporter','rd_shape_fixture.native_shape','INSERT') THEN
  RAISE EXCEPTION 'diagnostic role gained write access';
 END IF;
END $$;
VACUUM ANALYZE old_shape,native_shape;
SELECT 'text_total_bytes',pg_total_relation_size('old_shape')
UNION ALL SELECT 'native_total_bytes',pg_total_relation_size('native_shape');
SELECT 'conns_missing_ip',count(*) FROM native_shape WHERE ip IS NULL
UNION ALL SELECT 'conns_ipv4',count(*) FROM native_shape WHERE family(ip)=4
UNION ALL SELECT 'conns_ipv6',count(*) FROM native_shape WHERE family(ip)=6;
SET ROLE rd_shape_reporter;
SELECT 'read_only_label_rows',count(*) FROM audit_readable;
