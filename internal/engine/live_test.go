package engine

import (
	"context"
	"os"
	"testing"
)

// Optional integration, opt in only on a disposable, initially empty WebDAV directory.
func TestLiveDAV(t *testing.T) {
	url := os.Getenv("FOLIO_TEST_DAV")
	if url == "" {
		t.Skip("explicit disposable server required")
	}
	r := Remote{url, os.Getenv("FOLIO_TEST_USER"), os.Getenv("FOLIO_TEST_PASSWORD")}
	a, b := inst(t), inst(t)
	x := task("示例/主任务")
	save(t, a, x)
	sync := func(s *Store) SyncResult {
		v, e := s.Sync(context.Background(), r)
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	p := sync(a)
	if p.Pushed != 1 {
		t.Fatal(p)
	}
	q := sync(b)
	if q.Pulled != 1 {
		t.Fatal(q)
	}
	v := heads(b, x.Data.ID)[0]
	if v.Title != x.Data.Title {
		t.Fatal(v)
	}
	c := Edit(heads(a, x.Data.ID)[0])
	c.Data.Notes = "机器 A 的离线更改"
	save(t, a, c)
	c = Edit(v)
	c.Data.Notes = "机器 B 的离线更改"
	save(t, b, c)
	sync(a)
	sync(b)
	sync(a)
	if len(heads(a, x.Data.ID)) != 2 || len(heads(b, x.Data.ID)) != 2 {
		t.Fatal("conflict lost")
	}
	v = heads(b, x.Data.ID)[0]
	c = Edit(v)
	c.Parents = append(c.Parents, heads(b, x.Data.ID)[1].Rev)
	save(t, b, c)
	sync(b)
	sync(a)
	if len(heads(a, x.Data.ID)) != 1 {
		t.Fatal("resolution not replicated")
	}
	t.Logf("real DAV: A->B persisted Unicode task, both divergent offline edits survived and merged across devices")
}
