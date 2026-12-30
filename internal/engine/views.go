// SPDX-License-Identifier: MPL-2.0
package engine

import (
	"strings"
	"time"
)

const (
	ViewToday     = "@today"
	ViewImportant = "@important"
	ViewAll       = "@all"
	ViewPlanned   = "@planned"
)

func IsSmart(id string) bool { return strings.HasPrefix(id, "@") }
func Important(r Record) bool {
	switch strings.ToLower(strings.TrimSpace(r.Priority)) {
	case "high", "important", "a", "9", "10":
		return true
	}
	return false
}
func Star(v Versioned) Change {
	c := Edit(v)
	if Important(v.Record) {
		c.Data.Priority = "normal"
	} else {
		c.Data.Priority = "high"
	}
	return c
}
func DateKey(t time.Time) string { return t.Format("2006-01-02") }
func MyDay(r Record, today string) bool {
	return r.Day == today || (r.DaySkip != today && !r.Done && strings.HasPrefix(r.Due, today))
}
func InView(r Record, view, today string, archived bool) bool {
	if r.Kind != "task" || r.Archived != archived {
		return false
	}
	switch view {
	case ViewToday:
		return MyDay(r, today)
	case ViewImportant:
		return Important(r)
	case ViewAll:
		return true
	case ViewPlanned:
		return r.Due != ""
	default:
		return r.List == view
	}
}
func SetMyDay(v Versioned, today string) Change {
	c := Edit(v)
	if MyDay(v.Record, today) {
		c.Data.Day = ""
		c.Data.DaySkip = today
	} else {
		c.Data.Day = today
		c.Data.DaySkip = ""
	}
	return c
}
