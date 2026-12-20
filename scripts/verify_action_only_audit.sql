\set ON_ERROR_STOP on
CREATE EXTENSION IF NOT EXISTS timescaledb;
CREATE SCHEMA rd_action_bench;
SET search_path=rd_action_bench,pg_catalog;
CREATE TABLE old_hot(id bigint PRIMARY KEY,from_user_id bigint NOT NULL,to_user_id bigint NOT NULL,peer_id text NOT NULL,conn_id bigint NOT NULL,ip text NOT NULL,created_at timestamptz NOT NULL,note text NOT NULL,action text NOT NULL);
CREATE TABLE new_hot(LIKE old_hot INCLUDING ALL);
ALTER TABLE new_hot ALTER COLUMN action TYPE smallint USING 0::smallint;
INSERT INTO old_hot SELECT i,CASE WHEN i%5=0 THEN 1 ELSE i%91+2 END,i%157+2,'peer-'||(i%400),i%30000,
 '192.0.2.'||(1+i%253),timestamp '2026-10-01'+i*interval '1 second','fixture note',CASE i%11 WHEN 0 THEN '' WHEN 1 THEN 'close' ELSE 'new' END
 FROM generate_series(1,150000) i;
INSERT INTO new_hot SELECT id,from_user_id,to_user_id,peer_id,conn_id,ip,created_at,note,
 CASE action WHEN '' THEN 0 WHEN 'close' THEN 1 WHEN 'new' THEN 2 END FROM old_hot;
CREATE INDEX ON old_hot (from_user_id);
CREATE INDEX ON new_hot (from_user_id);
CREATE INDEX ON old_hot (to_user_id);
CREATE INDEX ON new_hot (to_user_id);
CREATE INDEX ON old_hot (peer_id,conn_id);
CREATE INDEX ON new_hot (peer_id,conn_id);
VACUUM ANALYZE old_hot,new_hot;
CREATE VIEW decoded WITH (security_invoker=true) AS SELECT id,from_user_id,to_user_id,peer_id,conn_id,ip,created_at,note,
 CASE action WHEN 0 THEN '' WHEN 1 THEN 'close' WHEN 2 THEN 'new' END AS action FROM new_hot;
DO $$ BEGIN
 IF EXISTS ((SELECT * FROM old_hot EXCEPT SELECT * FROM decoded) UNION ALL (SELECT * FROM decoded EXCEPT SELECT * FROM old_hot)) THEN RAISE EXCEPTION 'action-only row labels differ'; END IF;
 IF (SELECT array(SELECT id FROM old_hot WHERE from_user_id=1 ORDER BY action,id LIMIT 50))
  IS DISTINCT FROM (SELECT array(SELECT id FROM new_hot WHERE from_user_id=1 ORDER BY action,id LIMIT 50))
 THEN RAISE EXCEPTION 'action lexical order differs'; END IF;
END $$;
SELECT 'action_only_old_bytes',pg_total_relation_size('old_hot') UNION ALL SELECT 'action_only_new_bytes',pg_total_relation_size('new_hot');
PREPARE old_latest(bigint) AS SELECT id,action,ip FROM old_hot WHERE from_user_id=$1 OR to_user_id=$1 ORDER BY id DESC LIMIT 50;
PREPARE new_latest(bigint) AS SELECT id,action,ip FROM new_hot WHERE from_user_id=$1 OR to_user_id=$1 ORDER BY id DESC LIMIT 50;
PREPARE old_csv(bigint,text) AS SELECT id,peer_id,note FROM old_hot WHERE from_user_id=$1 AND peer_id LIKE $2 AND action='close' ORDER BY id DESC LIMIT 10000;
PREPARE new_csv(bigint,text) AS SELECT id,peer_id,note FROM new_hot WHERE from_user_id=$1 AND peer_id LIKE $2 AND action=1 ORDER BY id DESC LIMIT 10000;
PREPARE old_sorted(bigint) AS SELECT id,action FROM old_hot WHERE from_user_id=$1 ORDER BY action,id LIMIT 50;
PREPARE new_sorted(bigint) AS SELECT id,action FROM new_hot WHERE from_user_id=$1 ORDER BY action,id LIMIT 50;
PREPARE old_insert(bigint) AS INSERT INTO old_hot VALUES($1,1,2,'peer-50',50,'192.0.2.1',now(),'fixture note','new');
PREPARE new_insert(bigint) AS INSERT INTO new_hot VALUES($1,1,2,'peer-50',50,'192.0.2.1',now(),'fixture note',2);
CREATE TEMP TABLE duration(kind text,variant text,stratum text,ms double precision);
DO $$
DECLARE i integer; k text; v text; args text; t timestamptz; owner_id bigint; scope text;
BEGIN
 -- Owner skew and variant order are orthogonal: each four-pair block has
 -- hot old→new, hot new→old, narrow old→new and narrow new→old.
 FOR i IN 1..180 LOOP
  scope:=CASE WHEN i%4 IN (0,1) THEN 'hot' ELSE 'narrow' END;
  owner_id:=CASE WHEN scope='hot' THEN 1 ELSE i%51+2 END;
  FOR k IN SELECT unnest(ARRAY['insert','latest','csv','sorted']) LOOP
   FOR v IN SELECT unnest(CASE WHEN i%2=0 THEN ARRAY['old','new'] ELSE ARRAY['new','old'] END) LOOP
    args := CASE k WHEN 'insert' THEN (200000+i)::text WHEN 'csv' THEN format('%s,%L',owner_id,'%peer-'||(i%41)||'%') ELSE owner_id::text END;
    t:=clock_timestamp(); EXECUTE format('EXECUTE %I(%s)',v||'_'||k,args);
    IF i>20 THEN INSERT INTO duration VALUES(k,v,CASE WHEN k='insert' THEN 'all' ELSE scope END,extract(epoch FROM clock_timestamp()-t)*1000); END IF;
   END LOOP;
  END LOOP;
 END LOOP;
END $$;
CREATE TEMP VIEW p95 AS SELECT kind,variant,stratum,count(*) AS samples,percentile_cont(.5) WITHIN GROUP (ORDER BY ms) AS median,percentile_cont(.95) WITHIN GROUP (ORDER BY ms) AS ms FROM duration GROUP BY kind,variant,stratum;
SELECT kind,stratum,variant,samples,round(median::numeric,4) AS median_ms,round(ms::numeric,4) AS p95_ms FROM p95 ORDER BY kind,stratum,variant;
EXPLAIN (ANALYZE,BUFFERS) EXECUTE old_csv(1,'%peer-50%');
EXPLAIN (ANALYZE,BUFFERS) EXECUTE new_csv(1,'%peer-50%');
EXPLAIN (ANALYZE,BUFFERS) EXECUTE old_sorted(1);
EXPLAIN (ANALYZE,BUFFERS) EXECUTE new_sorted(1);
DO $$ BEGIN
 IF EXISTS (SELECT 1 FROM p95 a JOIN p95 b USING(kind,stratum) WHERE a.variant='old' AND b.variant='new' AND b.ms>a.ms*1.1 AND b.ms-a.ms>0.20) THEN
 RAISE EXCEPTION 'material action-only p95 debit: inspect plans before promotion';
 END IF;
END $$;
