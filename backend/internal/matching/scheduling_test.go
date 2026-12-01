package matching

import (
	"fmt"
	"testing"
)

func TestPostgresMatchingPreservesBacklogProgress(t *testing.T) {
	db := matchingTestDB(t)
	ctx := t.Context()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	var version string
	if err := db.QueryRowContext(ctx, `
WITH parent AS (INSERT INTO resumes DEFAULT VALUES RETURNING id)
INSERT INTO resume_versions(id,resume_id,number,filename,mime,bytes,sha256,status)
SELECT gen_random_uuid(),id,1,'synthetic.pdf','application/pdf',1,repeat('b',64),'ready' FROM parent RETURNING id`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO resume_profiles(version_id,revision,profile,embedding)
VALUES($1,1,'{"reviewed":true,"claims":[]}',array_fill(0::real,ARRAY[128])::vector)`, version)
	service := New(db)
	if _, err := service.update(ctx, settingsInput{ProfileVersion: version, Weights: defaultWeights[:]}); err != nil {
		t.Fatal(err)
	}
	seed := func(prefix string, count, age int) {
		t.Helper()
		exec(`WITH fixtures AS MATERIALIZED (
 SELECT gen_random_uuid() AS id, $1::text || n AS key,
        now()-make_interval(secs=>($3::int+n)::double precision) AS seen
 FROM generate_series(1,$2::int) n
), inserted AS (
 INSERT INTO jobs(id,first_seen_at) SELECT id,seen FROM fixtures RETURNING id
)
INSERT INTO job_listings(source_id,source_key,job_id,company,title,location,description,source_url,apply_url,canonical_url,fingerprint,skills)
SELECT (SELECT id FROM job_sources WHERE provider='manual'),f.key,i.id,'Synthetic Scheduling',
       'Test Role','Example City','Requirements'||chr(10)||'Go',
       'https://example.org/'||f.key,'https://example.org/'||f.key,'https://example.org/'||f.key,'','[]'
FROM fixtures f JOIN inserted i USING(id)`, prefix, count, age)
	}
	matched := func() map[string]bool {
		t.Helper()
		rows, err := db.QueryContext(ctx, `SELECT l.source_key FROM matching_results m JOIN job_listings l ON l.job_id=m.job_id`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		keys := map[string]bool{}
		for rows.Next() {
			var key string
			if err := rows.Scan(&key); err != nil {
				t.Fatal(err)
			}
			keys[key] = true
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		return keys
	}
	tick := func() {
		t.Helper()
		if err := service.tick(ctx); err != nil {
			t.Fatal(err)
		}
	}
	expect := func(keys map[string]bool, prefix string, from, through int) {
		t.Helper()
		for index := from; index <= through; index++ {
			if key := fmt.Sprintf("%s%d", prefix, index); !keys[key] {
				t.Errorf("scheduled result missing for %s", key)
			}
		}
	}

	seed("backlog-", 45, 600)
	seed("fresh-", 8, 30)
	tick()
	first := matched()
	if len(first) != batchSize {
		t.Fatalf("first batch size = %d, want %d", len(first), batchSize)
	}
	expect(first, "fresh-", 1, 4)
	expect(first, "backlog-", 26, 45)

	seed("new-", 7, 0)
	tick()
	second := matched()
	if len(second) != 2*batchSize {
		t.Fatalf("result count after two batches = %d, want %d", len(second), 2*batchSize)
	}
	expect(second, "new-", 1, 4)
	expect(second, "backlog-", 6, 45)

	tick()
	if got := len(matched()); got != 60 {
		t.Fatalf("matching queue did not drain, got %d results for 60 jobs", got)
	}
}
