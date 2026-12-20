package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/hex"
	"io"
	"sort"
	"testing"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/sirupsen/logrus"
)

// TestRuntimeTimescaleClientBuildDigestReadCost measures only the persisted
// checksum lookup + validation shape, not hashing/streaming the installer.
func TestRuntimeTimescaleClientBuildDigestReadCost(t *testing.T) {
	cfg := timescaleTestConfig(t, "RUSTDESK_TEST_TIMESCALE_DSN", "rustdesk_gate_timescale")
	logger := logrus.New()
	logger.SetOutput(io.Discard)
	store, err := openRuntimeDatabase(cfg, logger)
	if err != nil {
		t.Fatal(err)
	}
	db, err := store.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	const seed = 32768
	for _, statement := range []string{
		`CREATE TEMP TABLE client_digest_text (id bigint primary key, sha256 varchar(64) not null, filename text not null)`,
		`CREATE TEMP TABLE client_digest_binary (id bigint primary key, sha256 bytea not null, filename text not null)`,
		`INSERT INTO client_digest_text SELECT i,lpad(to_hex(i),64,'0'),'synthetic-installer.exe' FROM generate_series(1,32768) i`,
		`INSERT INTO client_digest_binary SELECT id,decode(sha256,'hex'),filename FROM client_digest_text`,
		`ANALYZE client_digest_text`,
		`ANALYZE client_digest_binary`,
	} {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}

	textQuery, err := tx.PrepareContext(ctx, "SELECT sha256,filename FROM client_digest_text WHERE id=$1")
	if err != nil {
		t.Fatal(err)
	}
	defer textQuery.Close()
	binaryQuery, err := tx.PrepareContext(ctx, "SELECT sha256,filename FROM client_digest_binary WHERE id=$1")
	if err != nil {
		t.Fatal(err)
	}
	defer binaryQuery.Close()

	read := func(query *sql.Stmt, id int, text bool) ([]byte, time.Duration) {
		t.Helper()
		clock := time.Now()
		var bin []byte
		var name string
		if text {
			var value string
			if err := query.QueryRowContext(ctx, id).Scan(&value, &name); err != nil {
				t.Fatal(err)
			}
			var err error
			bin, err = hex.DecodeString(value)
			if err != nil {
				t.Fatal(err)
			}
		} else {
			var digest model.ClientBuildDigest
			if err := query.QueryRowContext(ctx, id).Scan(&digest, &name); err != nil {
				t.Fatal(err)
			}
			bin = digest
		}
		if len(bin) != 32 || name != "synthetic-installer.exe" {
			t.Fatal("lookup returned mismatched digest bytes or attachment metadata")
		}
		return bin, time.Since(clock)
	}

	const samples = 640
	old, binary := make([]time.Duration, 0, samples), make([]time.Duration, 0, samples)
	for i := 0; i < samples+64; i++ {
		id := (i*1009)%seed + 1
		var a, b []byte
		var x, y time.Duration
		if i%2 == 0 {
			a, x = read(textQuery, id, true)
			b, y = read(binaryQuery, id, false)
		} else {
			b, y = read(binaryQuery, id, false)
			a, x = read(textQuery, id, true)
		}
		if !bytes.Equal(a, b) {
			t.Fatal("old/new digest lookup results differed")
		}
		if i >= 64 {
			old, binary = append(old, x), append(binary, y)
		}
	}
	report := func(label string, values []time.Duration) {
		sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
		t.Logf("%s N=%d p50=%s p95=%s", label, len(values), values[(len(values)*50+99)/100-1], values[(len(values)*95+99)/100-1])
	}
	report("text+decode", old)
	report("binary", binary)
	t.Log("client build digest native sample parity passed")
}
