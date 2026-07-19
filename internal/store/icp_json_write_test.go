package store

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestSetCampaignICP_WritesObjectNotString(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		t.Skip("no DATABASE_URL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	st, err := OpenFromEnv(ctx)
	if err != nil || st == nil {
		t.Skip(err)
	}
	defer st.Close()
	var id string
	if err := st.pool.QueryRow(ctx, `select id::text from campaigns limit 1`).Scan(&id); err != nil {
		t.Skip(err)
	}
	// snapshot
	var before []byte
	_ = st.pool.QueryRow(ctx, `select icp from campaigns where id=$1::uuid`, id).Scan(&before)

	raw, _ := json.Marshal(map[string]any{
		"job_titles":     []string{"CFO"},
		"need_triggers":  []string{"usage-based pricing"},
		"end_markets":    []string{"SaaS with metering"},
		"industries":     []string{"B2B SaaS"},
		"regions":        []string{"United States"},
		"company_sizes":  []string{"SMB"},
		"buying_signals": []string{"job_change"},
	})
	if err := st.SetCampaignICP(ctx, id, raw,
		[]string{"B2B SaaS"}, []string{"SMB"}, []string{"United States"},
		[]string{"CFO"}, []string{"job_change"}); err != nil {
		t.Fatal(err)
	}
	var typ string
	var n int
	if err := st.pool.QueryRow(ctx, `
		select jsonb_typeof(icp),
		       jsonb_array_length(coalesce(icp->'need_triggers','[]'::jsonb))
		from campaigns where id=$1::uuid`, id).Scan(&typ, &n); err != nil {
		t.Fatal(err)
	}
	if typ != "object" {
		t.Fatalf("want object got %s", typ)
	}
	if n != 1 {
		t.Fatalf("want 1 need_trigger got %d", n)
	}
	// restore previous icp if possible
	if len(before) > 0 {
		_, _ = st.pool.Exec(ctx, `update campaigns set icp=$2::jsonb where id=$1::uuid`, id, string(unwrapICPJSON(before)))
	}
}
