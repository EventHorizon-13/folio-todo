// SPDX-License-Identifier: MPL-2.0
package engine

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	todo "folio/internal/todotxt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const Version = "0.2.0"
const Inbox = "00000000000000000000000000000001"
const maxEvent = 12 << 20

var keyRE = regexp.MustCompile("^[a-f0-9]{32}$")
var hashRE = regexp.MustCompile("^[a-f0-9]{64}$")
var revRE = regexp.MustCompile("^[a-f0-9]{64}:[0-9]{1,6}$")

type Step struct {
	Text string
	Done bool
}
type Record struct {
	ID        string
	Kind      string
	Title     string
	List      string          `json:",omitempty"`
	Notes     string          `json:",omitempty"`
	Due       string          `json:",omitempty"`
	Reminder  string          `json:",omitempty"`
	Completed string          `json:",omitempty"`
	Created   string          `json:",omitempty"`
	Priority  string          `json:",omitempty"`
	Day       string          `json:",omitempty"`
	DaySkip   string          `json:",omitempty"`
	Done      bool            `json:",omitempty"`
	Archived  bool            `json:",omitempty"`
	Tags      []string        `json:",omitempty"`
	Steps     []Step          `json:",omitempty"`
	Source    json.RawMessage `json:",omitempty"`
}
type Change struct {
	Data    Record
	Parents []string `json:",omitempty"`
}
type Event struct {
	Schema  int
	Nonce   string
	At      string
	Changes []Change
}
type Versioned struct {
	Record
	Rev      string
	At       string
	Conflict bool
}
type Store struct {
	Dir      string
	mu       sync.Mutex
	versions map[string]Versioned
	refs     map[string]bool
	blobs    map[string]bool
}

func ID() string {
	var b [16]byte
	if _, e := rand.Read(b[:]); e != nil {
		panic(e)
	}
	return hex.EncodeToString(b[:])
}
func Stable(parts ...string) string {
	v := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(v[:16])
}
func Digest(b []byte) string { x := sha256.Sum256(b); return hex.EncodeToString(x[:]) }
func Now() string            { return time.Now().UTC().Format(time.RFC3339Nano) }
func Open(dir string) (*Store, error) {
	s := &Store{Dir: dir, versions: map[string]Versioned{}, refs: map[string]bool{}, blobs: map[string]bool{}}
	if e := os.MkdirAll(s.logdir(), 0700); e != nil {
		return nil, e
	}
	fs, e := os.ReadDir(s.logdir())
	if e != nil {
		return nil, e
	}
	for _, f := range fs {
		if !strings.HasSuffix(f.Name(), ".json") {
			continue
		}
		h := strings.TrimSuffix(f.Name(), ".json")
		b, e := readLimited(filepath.Join(s.logdir(), f.Name()), maxEvent)
		if e != nil {
			return nil, e
		}
		ev, e := parse(h, b)
		if e != nil {
			return nil, fmt.Errorf("记录 %s 损坏（原文件未变更）：%w", f.Name(), e)
		}
		s.apply(h, ev)
	}
	return s, nil
}
func readLimited(p string, n int64) ([]byte, error) {
	fi, e := os.Stat(p)
	if e != nil {
		return nil, e
	}
	if !fi.Mode().IsRegular() || fi.Size() > n {
		return nil, errors.New("文件过大或不是普通文件")
	}
	return os.ReadFile(p)
}
func (s *Store) logdir() string { return filepath.Join(s.Dir, "events") }
func parse(h string, b []byte) (Event, error) {
	var ev Event
	if len(b) > maxEvent || !hashRE.MatchString(h) || h != Digest(b) {
		return ev, errors.New("文件校验失败")
	}
	e := json.Unmarshal(b, &ev)
	if e != nil {
		return ev, e
	}
	if ev.Schema != 1 || !keyRE.MatchString(ev.Nonce) || len(ev.Changes) == 0 || len(ev.Changes) > 50000 {
		return ev, errors.New("未知或空记录")
	}
	if _, e = time.Parse(time.RFC3339Nano, ev.At); e != nil {
		return ev, e
	}
	ids := map[string]bool{}
	for _, c := range ev.Changes {
		r := c.Data
		if !keyRE.MatchString(r.ID) || ids[r.ID] || (r.Kind != "task" && r.Kind != "list") || strings.TrimSpace(r.Title) == "" || (r.Kind == "task" && !keyRE.MatchString(r.List)) {
			return ev, errors.New("无效的条目或列表")
		}
		ids[r.ID] = true
		for _, p := range c.Parents {
			if !revRE.MatchString(p) {
				return ev, errors.New("无效修订号")
			}
		}
	}
	return ev, nil
}
func (s *Store) apply(h string, ev Event) {
	if s.blobs[h] {
		return
	}
	s.blobs[h] = true
	for i, c := range ev.Changes {
		rev := fmt.Sprintf("%s:%d", h, i)
		if !s.refs[c.Data.ID+"|"+rev] {
			s.versions[rev] = Versioned{Record: c.Data, Rev: rev, At: ev.At}
		}
		for _, p := range c.Parents {
			s.refs[c.Data.ID+"|"+p] = true
			if old, ok := s.versions[p]; ok && old.ID == c.Data.ID {
				delete(s.versions, p)
			}
		}
	}
}

// Every edit is a new immutable content-addressed object; no existing task files are overwritten.
func (s *Store) Accept(h string, b []byte) error {
	ev, e := parse(h, b)
	if e != nil {
		return e
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.blobs[h] {
		return nil
	}
	f, e := os.CreateTemp(s.logdir(), ".saving-")
	if e != nil {
		return e
	}
	name := f.Name()
	defer os.Remove(name)
	if _, e = f.Write(b); e == nil {
		e = f.Sync()
	}
	c := f.Close()
	if e != nil {
		return e
	}
	if c != nil {
		return c
	}
	if e = os.Rename(name, filepath.Join(s.logdir(), h+".json")); e != nil {
		return e
	}
	s.apply(h, ev)
	return nil
}
func (s *Store) Save(changes ...Change) error {
	if len(changes) == 0 {
		return nil
	}
	ev := Event{1, ID(), Now(), changes}
	b, e := json.Marshal(ev)
	if e != nil {
		return e
	}
	return s.Accept(Digest(b), b)
}
func (s *Store) Has(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, v := range s.versions {
		if v.ID == id {
			return true
		}
	}
	return id == Inbox
}
func (s *Store) Heads() []Versioned {
	s.mu.Lock()
	defer s.mu.Unlock()
	vs := []Versioned{}
	counts := map[string]int{}
	for _, v := range s.versions {
		if !s.refs[v.ID+"|"+v.Rev] {
			vs = append(vs, v)
			counts[v.ID]++
		}
	}
	if counts[Inbox] == 0 {
		vs = append(vs, Versioned{Record: Record{ID: Inbox, Kind: "list", Title: "收件箱"}})
	}
	for i := range vs {
		vs[i].Conflict = counts[vs[i].ID] > 1
	}
	sort.Slice(vs, func(i, j int) bool {
		a, b := vs[i], vs[j]
		if a.Done != b.Done {
			return !a.Done
		}
		if a.Kind == b.Kind && a.Kind == "task" && a.Created != b.Created {
			return a.Created > b.Created
		}
		if a.Title != b.Title {
			return a.Title < b.Title
		}
		return a.Rev < b.Rev
	})
	return vs
}
func Edit(v Versioned) Change {
	c := Change{Data: v.Record}
	if v.Rev != "" {
		c.Parents = []string{v.Rev}
	}
	return c
}
func Toggle(v Versioned) Change {
	c := Edit(v)
	t := todo.Task{Completed: v.Done}
	if v.Done {
		t.Reopen()
		c.Data.Completed = ""
	} else {
		t.Complete()
		c.Data.Completed = t.CompletedDate.UTC().Format(time.RFC3339)
	}
	c.Data.Done = t.Completed
	return c
}
func (s *Store) Hashes() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := make([]string, 0, len(s.blobs))
	for h := range s.blobs {
		a = append(a, h)
	}
	sort.Strings(a)
	return a
}
func (s *Store) Blob(h string) ([]byte, error) {
	if !hashRE.MatchString(h) {
		return nil, errors.New("无效文件标识")
	}
	return readLimited(filepath.Join(s.logdir(), h+".json"), maxEvent)
}

type Backup struct {
	Format string                     `json:"format"`
	Data   map[string]json.RawMessage `json:"events"`
}

func (s *Store) Backup(p string) error {
	a := Backup{"folio-archive/1", map[string]json.RawMessage{}}
	for _, h := range s.Hashes() {
		b, e := s.Blob(h)
		if e != nil {
			return e
		}
		a.Data[h] = b
	}
	b, e := json.Marshal(a)
	if e != nil {
		return e
	}
	return saveNew(p, b)
}
func saveNew(p string, b []byte) error {
	f, e := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	_, e = f.Write(b)
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e != nil {
		os.Remove(p)
	}
	return e
}
