package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func inst(t *testing.T) *Store {
	t.Helper()
	s, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	return s
}
func save(t *testing.T, s *Store, c Change) {
	t.Helper()
	if e := s.Save(c); e != nil {
		t.Fatal(e)
	}
}
func task(title string) Change {
	return Change{Data: Record{ID: ID(), Kind: "task", Title: title, List: Inbox, Created: Now()}}
}
func heads(s *Store, id string) []Versioned {
	var a []Versioned
	for _, v := range s.Heads() {
		if v.ID == id {
			a = append(a, v)
		}
	}
	return a
}

const graphExample = `{"format":"folio-ms-todo/1","lists":[{"id":"demo-list","displayName":"销售甲","tasks":[{"id":"demo-task","title":"确认尺寸","status":"completed","importance":"high","body":{"content":"保留这段说明","contentType":"text"},"dueDateTime":{"dateTime":"2026-12-30T10:00:00","timeZone":"China Standard Time"},"isReminderOn":true,"reminderDateTime":{"dateTime":"2026-12-30T09:00:00","timeZone":"China Standard Time"},"completedDateTime":{"dateTime":"2026-12-25T12:00:00","timeZone":"UTC"},"categories":["销售"],"checklistItems":[{"displayName":"试算","isChecked":true}],"recurrence":{"pattern":{"type":"weekly"}}}]}]}`

func TestGraphImportBackup(t *testing.T) {
	s := inst(t)
	p, e := s.PlanBytes("x.json", []byte(graphExample))
	if e != nil || p.Tasks != 1 || p.Lists != 1 || len(s.Hashes()) != 0 {
		t.Fatal(p, e)
	}
	if e = s.Import(p); e != nil {
		t.Fatal(e)
	}
	p, e = s.PlanBytes("x.json", []byte(graphExample))
	if e != nil || p.Duplicate != 2 || p.Tasks != 0 {
		t.Fatal(p, e)
	}
	if e = s.Import(p); e != nil || len(s.Hashes()) != 1 {
		t.Fatal(e)
	}
	v := heads(s, Stable("ms-task", "demo-list", "demo-task"))[0]
	if !v.Done || v.Notes != "保留这段说明" || len(v.Steps) != 1 || !v.Steps[0].Done || !strings.Contains(string(v.Source), "recurrence") || v.Reminder == "" || v.Completed == "" {
		t.Fatal(v)
	}
	s2, e := Open(s.Dir)
	if e != nil || len(s2.Heads()) != 3 {
		t.Fatal(e)
	}
	pfile := filepath.Join(t.TempDir(), "backup.json")
	if e = s.Backup(pfile); e != nil {
		t.Fatal(e)
	}
	if e = s.Backup(pfile); e == nil {
		t.Fatal("overwrote backup")
	}
	r := inst(t)
	imp, e := r.Plan(pfile)
	if e != nil {
		t.Fatal(e)
	}
	if e = r.Import(imp); e != nil || len(r.Heads()) != 3 {
		t.Fatal(e)
	}
	if a, b := s.Hashes(), r.Hashes(); len(a) != len(b) || a[0] != b[0] {
		t.Fatal("bad restore")
	}
}
func TestTDLAndCSVAndText(t *testing.T) {
	for _, tc := range []struct {
		file, body string
		count      int
	}{{"a.tdl", `<TODOLIST PROJECTNAME="预览"><TASK ID="1" TITLE="父"><COMMENTS>子元素备注</COMMENTS><TASK ID="2" TITLE="子" DONEDATESTRING="2026-12-29" /></TASK></TODOLIST>`, 2}, {"a.csv", "title,list,notes,done\r\n\"报价,复核\",销售甲,第一步,1\r\n", 1}, {"todo.txt", "(A) 2026-12-01 核尺寸 +销售甲 @报价 due:2026-12-30\nx 2026-12-03 完成 +销售乙", 2}} {
		t.Run(tc.file, func(t *testing.T) {
			s := inst(t)
			p, e := s.PlanBytes(tc.file, []byte(tc.body))
			if e != nil || p.Tasks != tc.count {
				t.Fatalf("%+v %v", p, e)
			}
			if e = s.Import(p); e != nil {
				t.Fatal(e)
			}
			p, e = s.PlanBytes(tc.file, []byte(tc.body))
			if e != nil || p.Tasks != 0 {
				t.Fatal(e)
			}
		})
	}
}
func TestInvalidNeverWrites(t *testing.T) {
	for _, s := range []string{"{", "{}", "[]", `{"format":"folio-archive/1","events":{"../../x":{}}}`, `{"lists":[{"id":"no-name"}]}`} {
		st := inst(t)
		if _, e := st.PlanBytes("bad.json", []byte(s)); e == nil || len(st.Hashes()) != 0 {
			t.Fatal(s, e)
		}
	}
}
func TestMalformedEvent(t *testing.T) {
	s := inst(t)
	x := task("old")
	save(t, s, x)
	h := s.Hashes()[0]
	b, _ := s.Blob(h)
	if e := s.Accept(h, append(b, 'x')); e == nil {
		t.Fatal("tamper accepted")
	}
	if e := s.Accept("../../escape", b); e == nil {
		t.Fatal("bad name accepted")
	}
	ev := Event{1, ID(), Now(), []Change{x, x}}
	b, _ = json.Marshal(ev)
	if e := s.Accept(Digest(b), b); e == nil {
		t.Fatal("duplicate event IDs")
	}
}
func TestWebDAVOfflineConflict(t *testing.T) {
	for _, kind := range []string{"edit/edit", "archive/edit"} {
		t.Run(kind, func(t *testing.T) {
			a, b := inst(t), inst(t)
			files := map[string][]byte{}
			made := false
			writes := 0
			d := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				u, p, _ := r.BasicAuth()
				if u != "unit" || p != "pass" {
					w.WriteHeader(401)
					return
				}
				root := "/dav/my/folio-events-v1/"
				if !strings.HasPrefix(r.URL.Path, root) {
					t.Errorf("unexpected path %s", r.URL.Path)
					return
				}
				k := strings.TrimPrefix(r.URL.Path, root)
				switch r.Method {
				case "MKCOL":
					made = true
					w.WriteHeader(201)
				case "PROPFIND":
					if !made {
						w.WriteHeader(404)
						return
					}
					w.WriteHeader(207)
					fmt.Fprint(w, `<d:multistatus xmlns:d="DAV:">`)
					for key := range files {
						fmt.Fprint(w, "<d:response><d:href>"+root+key+"</d:href></d:response>")
					}
					fmt.Fprint(w, "</d:multistatus>")
				case "GET":
					if bb, ok := files[k]; ok {
						w.Write(bb)
					} else {
						w.WriteHeader(404)
					}
				case "PUT":
					if r.Header.Get("If-None-Match") != "*" {
						t.Error("no condition")
					}
					if _, exists := files[k]; exists {
						w.WriteHeader(412)
						return
					}
					buf := make([]byte, r.ContentLength)
					_, _ = io.ReadFull(r.Body, buf)
					files[k] = buf
					writes++
					w.WriteHeader(201)
				default:
					t.Errorf("unexpected %s", r.Method)
				}
			}))
			defer d.Close()
			// Local fixture uses an ordinary loopback HTTP proxy frontend; no installing fake CA on the workstation.
			local := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				q, _ := http.NewRequest(r.Method, d.URL+r.URL.EscapedPath(), r.Body)
				q.Header = r.Header
				q.ContentLength = r.ContentLength
				resp, e := d.Client().Do(q)
				if e != nil {
					t.Error(e)
					return
				}
				defer resp.Body.Close()
				w.WriteHeader(resp.StatusCode)
				io.Copy(w, resp.Body)
			}))
			defer local.Close()
			remote := Remote{local.URL + "/dav/my", "unit", "pass"}
			sync := func(s *Store) {
				t.Helper()
				if _, e := s.Sync(context.Background(), remote); e != nil {
					t.Fatal(e)
				}
			}
			x := task("原始")
			save(t, a, x)
			sync(a)
			sync(b)
			u := Edit(heads(a, x.Data.ID)[0])
			v := Edit(heads(b, x.Data.ID)[0])
			if kind == "edit/edit" {
				u.Data.Title = "编辑A"
			} else {
				u.Data.Archived = true
			}
			v.Data.Title = "编辑B"
			save(t, a, u)
			save(t, b, v)
			sync(a)
			sync(b)
			sync(a)
			if len(heads(a, x.Data.ID)) != 2 || len(heads(b, x.Data.ID)) != 2 || !heads(a, x.Data.ID)[0].Conflict || writes != 3 {
				t.Fatal(a.Heads(), writes)
			}
			vv := heads(a, x.Data.ID)
			c := Edit(vv[0])
			c.Parents = append(c.Parents, vv[1].Rev)
			save(t, a, c)
			sync(a)
			sync(b)
			if len(heads(b, x.Data.ID)) != 1 {
				t.Fatal(b.Heads())
			}
			local.Close()
			if _, e := a.Sync(context.Background(), remote); e == nil {
				t.Fatal("offline reported success")
			}
			save(t, a, task("离线新建"))
			if len(a.Hashes()) != 5 {
				t.Fatal(len(a.Hashes()))
			}
		})
	}
}
func TestRollbackNeverDeletes(t *testing.T) {
	s := inst(t)
	save(t, s, task("组织"))
	for _, code := range []int{403, 500, 302} {
		h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "PROPFIND" {
				t.Fatal(r.Method)
			}
			w.WriteHeader(code)
		}))
		_, e := s.Sync(context.Background(), Remote{Base: h.URL})
		h.Close()
		if e == nil || len(s.Hashes()) != 1 {
			t.Fatal(code, e)
		}
	}
}
func TestOnlySecureRemotes(t *testing.T) {
	for _, a := range []string{"https://u:p@example.com/x", "http://example.com", "file:///tmp", "https://example.com/?q", "https://example.com/#secret"} {
		if e := (Remote{Base: a}).Validate(); e == nil {
			t.Fatal(a)
		}
	}
}
func TestTamperedDiskIsNotReset(t *testing.T) {
	s := inst(t)
	save(t, s, task("ok"))
	p := filepath.Join(s.Dir, "events", s.Hashes()[0]+".json")
	os.WriteFile(p, []byte("bad"), 0600)
	if _, e := Open(s.Dir); e == nil {
		t.Fatal("reset corrupt store")
	}
	bb, _ := os.ReadFile(p)
	if string(bb) != "bad" {
		t.Fatal("rewrote input")
	}
}
func TestOutOfOrderHistory(t *testing.T) {
	a, b := inst(t), inst(t)
	x := task("one")
	save(t, a, x)
	first := a.Hashes()[0]
	v := heads(a, x.Data.ID)[0]
	c := Toggle(v)
	save(t, a, c)
	for _, h := range a.Hashes() {
		if h != first {
			bb, _ := a.Blob(h)
			if e := b.Accept(h, bb); e != nil {
				t.Fatal(e)
			}
		}
	}
	bb, _ := a.Blob(first)
	if e := b.Accept(first, bb); e != nil {
		t.Fatal(e)
	}
	if h := heads(b, x.Data.ID); len(h) != 1 || !h[0].Done {
		t.Fatal(h)
	}
}
