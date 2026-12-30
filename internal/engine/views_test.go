// SPDX-License-Identifier: MPL-2.0
package engine

import (
	"encoding/json"
	"testing"
	"time"
)

func TestSmartViewsAndMetadata(t *testing.T) {
	day := "2026-12-30"
	v := Versioned{Record: Record{Kind: "task", List: Inbox, Title: "Fixture", Priority: "normal"}}
	if InView(v.Record, ViewToday, day, false) {
		t.Fatal("not today")
	}
	c := SetMyDay(v, day)
	if !InView(c.Data, ViewToday, day, false) || InView(c.Data, ViewToday, "2026-12-31", false) {
		t.Fatal("day scope")
	}
	v.Record = c.Data
	star := Star(v)
	if !InView(star.Data, ViewImportant, day, false) {
		t.Fatal("star")
	}
	v.Record = star.Data
	if Important(Star(v).Data) {
		t.Fatal("unstar")
	}
	v.Record.Due = day + "T12:00"
	v.Record.Day = ""
	if !InView(v.Record, ViewToday, day, false) || !InView(v.Record, ViewPlanned, day, false) {
		t.Fatal("due")
	}
	skip := SetMyDay(v, day)
	if InView(skip.Data, ViewToday, day, false) {
		t.Fatal("explicit remove from due today")
	}
	v.Record.Archived = true
	if InView(v.Record, ViewAll, day, false) {
		t.Fatal("archive")
	}
	b, e := json.Marshal(c.Data)
	if e != nil {
		t.Fatal(e)
	}
	var out Record
	if e = json.Unmarshal(b, &out); e != nil || out.Day != day {
		t.Fatalf("day metadata lost %v", e)
	}
}
func TestSyncScheduleDebounceRetryAndReconnection(t *testing.T) {
	n := time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)
	var s SyncSchedule
	s.Configure(n, false)
	s.Changed(n)
	if s.Ready(n) {
		t.Fatal("disabled")
	}
	s.Configure(n, true)
	if !s.Ready(n) || !s.Begin(n) || s.Begin(n) {
		t.Fatal("startup/single attempt")
	}
	s.Changed(n.Add(time.Second))
	s.Finish(n.Add(2*time.Second), true)
	if s.Ready(n.Add(3*time.Second)) || !s.Ready(n.Add(4*time.Second)) {
		t.Fatal("edit during sync")
	}
	n = n.Add(5 * time.Second)
	s.Begin(n)
	s.Finish(n, false)
	if s.Ready(n) || !s.Ready(n.Add(5*time.Second)) {
		t.Fatal("retry")
	}
	s.Begin(n.Add(5 * time.Second))
	s.Finish(n.Add(5*time.Second), false)
	s.Wake(n.Add(12 * time.Second))
	if !s.Ready(n.Add(12 * time.Second)) {
		t.Fatal("reconnect should wake")
	}
	s.Begin(n.Add(12 * time.Second))
	s.Finish(n.Add(12*time.Second), true)
	if s.Ready(n.Add(13*time.Second)) || !s.Ready(n.Add(72*time.Second)) {
		t.Fatal("periodic")
	}
	for i := 0; i <= 20; i++ {
		s.Changed(n.Add(time.Duration(i+13) * time.Second))
	}
	if s.Due.After(n.Add(21 * time.Second)) {
		t.Fatal("edit burst should be bounded")
	}
	s.Configure(n, false)
	if s.Enabled || s.Dirty || s.Ready(n.Add(time.Hour)) {
		t.Fatal("disable")
	}
}
