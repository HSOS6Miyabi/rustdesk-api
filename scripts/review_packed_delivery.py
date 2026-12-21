#!/usr/bin/env python3
"""Review-only evidence; never relax observed no-regression gates."""
import json,math,sys
from pathlib import Path
r=[json.loads(l.split("DELIVERY_PACKED_RECEIPT ",1)[1]) for l in Path(sys.argv[1]).read_text().splitlines() if "DELIVERY_PACKED_RECEIPT " in l]
ORDER=[False,True,True,False,True,False,False,True]
assert len(r)==3*8*2,len(r)
def p95(x):
    assert x
    return sorted(x)[math.ceil(.95*len(x))-1]
out={}
for rate in (0,10,50):
  for table in ("push_deliveries","notification_deliveries"):
    rows=[x for x in r if x["rate"]==rate and x["table"]==table]
    assert len(rows)==8 and [x["arm"] for x in rows]==list(range(8)) and [x["packed"] for x in rows]==ORDER
    for field in ("result_digest","read_digest","indexes"):
        assert len({x[field] for x in rows})==1,(rate,table,field)
    assert all(len(x["writes"])==800 and len(x["manual"])==40 and len(x["reads"]["id"])==24 and len(x["reads"]["last_error"])==24 and x["cost"]["Calls"]==840 and x["read_cost"]["Calls"]==96 for x in rows)
    def lane(mode):
      rs=[x for x in rows if x["packed"]==mode]
      return {
        "write_p95_ms":p95([v for x in rs for v in x["writes"]]),
        "manual_retry_p95_ms":p95([v for x in rs for v in x["manual"]]),
        "list_id_p95_ms":p95([v for x in rs for v in x["reads"]["id"]]),
        "list_error_p95_ms":p95([v for x in rs for v in x["reads"]["last_error"]]),
        "write_PG_exec_ms":sum(x["cost"]["Exec"] for x in rs),
        "read_PG_exec_ms":sum(x["read_cost"]["Exec"] for x in rs),
        "write_WAL_bytes":sum(x["cost"]["WAL"] for x in rs),
        "read_WAL_bytes":sum(x["read_cost"]["WAL"] for x in rs),
        "total_WAL_bytes":sum(x["cost"]["WAL"]+x["read_cost"]["WAL"] for x in rs),
        "table_index_toast_bytes":sum(x["bytes"] for x in rs),
        "write_blocks_hit":sum(x["cost"]["Hit"] for x in rs),
        "write_blocks_read":sum(x["cost"]["Read"] for x in rs),
        "read_blocks_hit":sum(x["read_cost"]["Hit"] for x in rs),
        "read_blocks_read":sum(x["read_cost"]["Read"] for x in rs),
      }
    a,b=lane(False),lane(True)
    gate={k:b[k]<=a[k] for k in a if "blocks" not in k}
    out[f"{table}:{rate}"]={"base":a,"packed":b,"gate":gate,"all_equal_digest":True}
success=all(all(x["gate"].values()) for x in out.values())
report={"scope":"isolated PG18 Timescale GORM, synthetic only; old named SQL reads preserved, old direct writes intentionally incompatible","cases":out,"gate":success}
print(json.dumps(report),flush=True)
if not success:raise SystemExit("HOLD: observed performance or storage regression")
