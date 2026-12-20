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

-- Paired SQL path shapes from login_log/list and audit CSV export. Same
-- primary and owner indexes; no new compensating index on the typed variant.
RESET ROLE;
CREATE TABLE old_hot (id bigint PRIMARY KEY,user_id bigint NOT NULL,peer_id text NOT NULL,ip text, action text NOT NULL, note text NOT NULL);
CREATE TABLE native_hot (id bigint PRIMARY KEY,user_id bigint NOT NULL,peer_id text NOT NULL,ip inet,action smallint NOT NULL,note text NOT NULL,ip_display_override text);
INSERT INTO old_hot SELECT id,CASE WHEN id%5=0 THEN 1 ELSE id%91+2 END,
 'peer-'||(id%400),ip,action,'sample audit detail'
FROM old_shape;
INSERT INTO native_hot SELECT id,CASE WHEN id%5=0 THEN 1 ELSE id%91+2 END,
 'peer-'||(id%400),ip,action_code,'sample audit detail',
 CASE WHEN ip IS NULL THEN '' END
FROM native_shape;
CREATE INDEX old_hot_user ON old_hot(user_id);
CREATE INDEX native_hot_user ON native_hot(user_id);
CREATE INDEX old_hot_peer ON old_hot(peer_id);
CREATE INDEX native_hot_peer ON native_hot(peer_id);
VACUUM ANALYZE old_hot,native_hot;
PREPARE old_latest(bigint) AS SELECT id,ip FROM old_hot WHERE user_id=$1 ORDER BY id DESC LIMIT 50;
PREPARE native_latest(bigint) AS SELECT id,COALESCE(ip_display_override,host(ip)) AS ip FROM native_hot WHERE user_id=$1 ORDER BY id DESC LIMIT 50;
PREPARE old_ip_sort(bigint) AS SELECT id,ip FROM old_hot WHERE user_id=$1 ORDER BY ip ASC,id ASC LIMIT 50;
PREPARE native_ip_sort(bigint) AS SELECT id,COALESCE(ip_display_override,host(ip)) AS ip FROM native_hot WHERE user_id=$1 ORDER BY COALESCE(ip_display_override,host(ip)) ASC,id ASC LIMIT 50;
PREPARE old_action_csv(text) AS SELECT id,peer_id,note FROM old_hot WHERE peer_id=$1 AND action='close' ORDER BY id DESC LIMIT 10000;
PREPARE native_action_csv(text) AS SELECT id,peer_id,note FROM native_hot WHERE peer_id=$1 AND action=2 ORDER BY id DESC LIMIT 10000;
PREPARE old_write(bigint) AS INSERT INTO old_hot VALUES($1,1,'peer-50','2001:db8::1','new','sample audit detail');
PREPARE native_write(bigint) AS INSERT INTO native_hot VALUES($1,1,'peer-50','2001:db8::1',1,'sample audit detail',NULL);
CREATE TEMP TABLE duration(kind text, variant text, ms double precision);
DO $$
DECLARE i integer;v text; k text; n bigint; argument text; t timestamptz;
BEGIN
 FOR i IN 1..90 LOOP
  FOR k IN SELECT unnest(ARRAY['latest','ip_sort','action_csv','write']) LOOP
   FOR v IN SELECT unnest(CASE WHEN i%2=0 THEN ARRAY['old','native'] ELSE ARRAY['native','old'] END) LOOP
    n:=CASE WHEN k='write' THEN 200000+i WHEN i%3=0 THEN 1 ELSE i%89+2 END;
    argument:=CASE WHEN k='action_csv' THEN quote_literal('peer-'||(i%400)) ELSE n::text END;
    t:=clock_timestamp();
    EXECUTE format('EXECUTE %I(%s)',v||'_'||k,argument);
    IF i>10 THEN INSERT INTO duration VALUES(k,v,extract(epoch FROM clock_timestamp()-t)*1000); END IF;
   END LOOP;
  END LOOP;
 END LOOP;
END $$;
CREATE TEMP VIEW p95 AS SELECT kind,variant,percentile_cont(.95) WITHIN GROUP (ORDER BY ms) AS ms FROM duration GROUP BY kind,variant;
SELECT kind,variant,round(ms::numeric,4) AS p95_ms FROM p95 ORDER BY kind,variant;
EXPLAIN (ANALYZE, BUFFERS) EXECUTE old_latest(1);
EXPLAIN (ANALYZE, BUFFERS) EXECUTE native_latest(1);
EXPLAIN (ANALYZE, BUFFERS) EXECUTE old_ip_sort(1);
EXPLAIN (ANALYZE, BUFFERS) EXECUTE native_ip_sort(1);
EXPLAIN (ANALYZE, BUFFERS) EXECUTE old_action_csv('peer-50');
EXPLAIN (ANALYZE, BUFFERS) EXECUTE native_action_csv('peer-50');
DO $$
BEGIN
 IF EXISTS(
  SELECT 1 FROM p95 a JOIN p95 b USING(kind)
  WHERE a.variant='old' AND b.variant='native' AND b.ms>a.ms*1.25 AND b.ms-a.ms>0.5
 ) THEN RAISE EXCEPTION 'material p95 debit: inspect plans before promotion'; END IF;
END $$;
