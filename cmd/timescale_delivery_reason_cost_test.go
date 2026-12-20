package main

import (
 "context"
 "database/sql"
 "fmt"
 "math/rand"
 "sort"
 "testing"
 "time"

 "github.com/sirupsen/logrus"
 "github.com/lejianwen/rustdesk-api/v2/model"
 "github.com/lejianwen/rustdesk-api/v2/service"
)

func TestRuntimeTimescaleDeliveryReasonWriteCost(t *testing.T) {
 cfg := timescaleTestConfig(t, "RUSTDESK_TEST_TIMESCALE_REASON_COST_DSN", "rustdesk_gate_reason_cost")
 requireDisposablePublicTables(t, cfg, 0)
 app, err := openRuntimeDatabase(cfg, logrus.New())
 if err != nil { t.Fatal("runtime refused disposable Timescale fixture") }
 take := func(err error) { t.Helper(); if err != nil { t.Fatal(err) } }
 take(app.AutoMigrate(&model.PushDelivery{}, &model.NotificationDelivery{}))
 take(service.EnsureDeliveryReasonSchema(app))
 db, err := app.DB(); take(err); defer db.Close()
 ctx,cancel:=context.WithTimeout(context.Background(),90*time.Second); defer cancel()
 conn,err:=db.Conn(ctx); take(err); defer conn.Close()
 exec := func(q string){t.Helper(); _,err:=conn.ExecContext(ctx,q);take(err)}
 for _, kind:=range []string{"push","notification"} {
 t.Run(kind,func(t *testing.T){
 src:=kind+"_deliveries"
 a,b:="rd_"+kind+"_legacy","rd_"+kind+"_typed"
 exec("CREATE TABLE "+a+" (LIKE public."+src+" INCLUDING ALL)")
 exec("CREATE TABLE "+b+" (LIKE public."+src+" INCLUDING ALL)")
 exec("ALTER TABLE "+a+" DROP COLUMN last_error_code")
 // Copy the actual indexes, uniqueness, data types and TOAST-capable table shape.
 // One in 16 seeded payloads is deliberately noncompressible and large enough to toast.
 cols:="id,event_type,event_key,body,status,attempts,next_attempt_at,locked_at,last_error"
 vals:="n,'synthetic',n::text,CASE WHEN n%16=0 THEN long_body ELSE 'synthetic body' END,'sending',1,0,1234,''"
 if kind=="push" { cols+=",channel_id,user_id,title"; vals+=",1,1,'synthetic'" } else {cols+=",recipient,subject"; vals+=",'fixture@example.invalid','synthetic'"}
 exec("INSERT INTO "+a+" ("+cols+") SELECT "+vals+" FROM generate_series(1,20000) n CROSS JOIN (SELECT string_agg(md5(i::text),'' ORDER BY i) long_body FROM generate_series(1,160) i) fixture")
 exec("INSERT INTO "+b+" ("+cols+") SELECT "+cols+" FROM "+a)
 exec("ANALYZE "+a); exec("ANALYZE "+b)
 exec("SET plan_cache_mode=force_generic_plan")
 prepare:=func(table,typed string, success bool)*sql.Stmt{
   set:="attempts=$1,locked_at=0,status=$2,last_error=$3"
   if success{set+=",sent_at=$4"}else{set+=",next_attempt_at=$4"}
   set+=typed
   q,err:=conn.PrepareContext(ctx,"UPDATE "+table+" SET "+set+" WHERE id=$5 AND status='sending' AND attempts=$6 AND locked_at=$7")
   take(err); t.Cleanup(func(){q.Close()}); return q
 }
 old:=[2]*sql.Stmt{prepare(a,"",true),prepare(a,"",false)}
 typed:=[2]*sql.Stmt{prepare(b,",last_error_code=$8",true),prepare(b,",last_error_code=$8",false)}
 type outcome struct{ code any; detail string }
 channelFailure:=outcome{int16(5),"HTTP 状态 503"};if kind=="notification"{channelFailure=outcome{int16(7),"SMTP 状态 450"}}
 failures:=[]outcome{{int16(1),"DNS 解析失败"},{int16(2),"请求超时"},channelFailure,{nil,"未分类错误"}}
 rng:=rand.New(rand.NewSource(297))
 var oldN,newN, paired []time.Duration
 var oldFailure,newFailure []time.Duration
 for id:=1;id<=2100;id++{
   label,detail:="sent",""
   var code any
   idx:=0
   // Deterministic 1/8 failure mix, not a claim about production rates.
   if id%8==0{
     label="retry"; idx=1; o:=failures[(id/8)%len(failures)]; code=o.code;detail=o.detail
   }
   args:=[]any{2,label,detail,1777,id,1,1234}
   run:=func(q *sql.Stmt,args []any)time.Duration{
      start:=time.Now();res,err:=q.ExecContext(ctx,args...);elapsed:=time.Since(start)
      take(err); n,err:=res.RowsAffected(); take(err);if n!=1 { t.Fatalf("guard affected %d rows",n) };return elapsed
   }
   var x,y time.Duration
   args2:=append(append([]any(nil),args...),code)
   if rng.Intn(2)==0{x=run(old[idx],args);y=run(typed[idx],args2)}else{y=run(typed[idx],args2);x=run(old[idx],args)}
   if id>100{oldN=append(oldN,x);newN=append(newN,y);paired=append(paired,y-x);if idx==1{oldFailure=append(oldFailure,x);newFailure=append(newFailure,y)}}
 }
 var diff,bad int
 take(conn.QueryRowContext(ctx,"SELECT count(*) FROM "+a+" x JOIN "+b+" y USING(id) WHERE to_jsonb(x) IS DISTINCT FROM to_jsonb(y)-'last_error_code'").Scan(&diff))
 // Untouched and successful rows must not contain a code; the unknown cases remain NULL.
 take(conn.QueryRowContext(ctx,"SELECT count(*) FROM "+b+" WHERE last_error_code IS DISTINCT FROM CASE WHEN status='retry' THEN CASE (id/8)%4 WHEN 0 THEN 1 WHEN 1 THEN 2 WHEN 2 THEN "+fmt.Sprint(channelFailure.code)+" END END").Scan(&bad))
 if diff!=0||bad!=0{t.Fatalf("semantic parity changed: old diff=%d classification diff=%d",diff,bad)}
 p:=func(v []time.Duration,q float64)time.Duration{sort.Slice(v,func(i,j int)bool{return v[i]<v[j]});return v[int(float64(len(v)-1)*q)]}
 stat:=func(table string){
  var count,hit,read,wal,total,toast int64
  var millis float64
  take(conn.QueryRowContext(ctx,"SELECT coalesce(sum(calls),0),coalesce(sum(total_exec_time),0),coalesce(sum(shared_blks_hit),0),coalesce(sum(shared_blks_read),0),coalesce(sum(wal_bytes),0) FROM pg_stat_statements WHERE dbid=(SELECT oid FROM pg_database WHERE datname=current_database()) AND query LIKE $1","UPDATE "+table+" SET %").Scan(&count,&millis,&hit,&read,&wal))
  if count!=2100{t.Fatalf("expected exactly one update per row, got %d for %s",count,table)}
  take(conn.QueryRowContext(ctx,"SELECT pg_total_relation_size(oid),pg_total_relation_size(reltoastrelid) FROM pg_class WHERE oid=$1::regclass",table).Scan(&total,&toast))
  t.Logf("%s fixture: calls=%d DB_exec_ms=%.3f shared_hits=%d shared_reads=%d WAL_bytes=%d (synthetic fixture) relation+indexes+TOAST=%d TOAST=%d",table,count,millis,hit,read,wal,total,toast)
 }
 stat(a);stat(b)
 t.Logf("%s 2000 paired guarded updates each: p50 %s -> %s; p95 %s -> %s; paired delta p50 %s; failure-only p95 %s -> %s (n=%d)",kind,p(oldN,.5),p(newN,.5),p(oldN,.95),p(newN,.95),p(paired,.5),p(oldFailure,.95),p(newFailure,.95),len(oldFailure))
 })
 }
}
