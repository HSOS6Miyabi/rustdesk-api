package service

import (
 "gorm.io/gorm"
)

// Install after AutoMigrate creates the two nullable smallint columns in the
// version transaction. No data rewrite, backfill, index, or public grant.
func EnsureDeliveryReasonSchema(db *gorm.DB) error {
 if db.Dialector.Name() != "postgres" { return nil }
 label := "CASE last_error_code WHEN 1 THEN 'dns' WHEN 2 THEN 'timeout' WHEN 3 THEN 'tls' WHEN 4 THEN 'connect' WHEN 5 THEN 'http_status' WHEN 6 THEN 'provider_rejected' WHEN 7 THEN 'smtp_status' WHEN 8 THEN 'configuration' WHEN 9 THEN 'canceled' END"
 for _, t := range []string{"push_deliveries","notification_deliveries"} {
  // t is internal static metadata, never request/config input.
  if err:=db.Exec("DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid='"+t+"'::regclass AND conname='rd_delivery_reason_code') THEN ALTER TABLE "+t+" ADD CONSTRAINT rd_delivery_reason_code CHECK(last_error_code BETWEEN 1 AND 9) NOT VALID; END IF; END $$").Error;err!=nil{return err}
  view:=t+"_reason_readable"
  if err:=db.Exec("CREATE OR REPLACE VIEW "+view+" WITH (security_invoker=true) AS SELECT id,last_error_code,"+label+" AS reason FROM "+t+" UNION ALL SELECT NULL::bigint,NULL::smallint,NULL::text WHERE false").Error;err!=nil{return err}
  if err:=db.Exec("REVOKE ALL ON "+view+" FROM PUBLIC").Error;err!=nil{return err}
 }
 return nil
}
