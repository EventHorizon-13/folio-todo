// SPDX-License-Identifier: MPL-2.0
package engine

import "time"

// SyncSchedule is driven solely by the desktop UI's clock. A single active
// attempt is allowed. Edits during an attempt remain queued for another pass.
// Opening the app and configuring a server schedule an immediate first sync.
type SyncSchedule struct {
	Enabled, Busy, Dirty        bool
	Due, firstEdit, lastAttempt time.Time
	failures                    int
}

const SyncInterval = 60 * time.Second
const SyncDebounce = 2 * time.Second

func (s *SyncSchedule) Configure(now time.Time, enabled bool) {
	*s = SyncSchedule{Enabled: enabled}
	if enabled {
		s.Due = now
	}
}
func (s *SyncSchedule) Changed(now time.Time) {
	if !s.Enabled {
		return
	}
	s.Dirty = true
	if s.firstEdit.IsZero() {
		s.firstEdit = now
	}
	if s.Busy {
		return
	}
	d := now.Add(SyncDebounce)
	if cap := s.firstEdit.Add(8 * time.Second); d.After(cap) {
		d = cap
	}
	// Offline retry can be shortened by a fresh edit, but not spun on each key.
	if s.failures > 0 && now.Before(s.lastAttempt.Add(3*time.Second)) {
		d = s.lastAttempt.Add(3 * time.Second)
	}
	s.Due = d
}
func (s *SyncSchedule) Wake(now time.Time) {
	if !s.Enabled {
		return
	}
	if s.Busy {
		return
	}
	if s.lastAttempt.IsZero() || now.Sub(s.lastAttempt) >= 5*time.Second {
		s.Due = now
	}
}
func (s *SyncSchedule) Ready(now time.Time) bool {
	return s.Enabled && !s.Busy && !s.Due.IsZero() && !now.Before(s.Due)
}
func (s *SyncSchedule) Begin(now time.Time) bool {
	if !s.Enabled || s.Busy {
		return false
	}
	s.Busy = true
	s.Dirty = false
	s.firstEdit = time.Time{}
	s.lastAttempt = now
	s.Due = time.Time{}
	return true
}
func (s *SyncSchedule) Finish(now time.Time, success bool) {
	if !s.Busy {
		return
	}
	s.Busy = false
	if success {
		s.failures = 0
		if s.Dirty {
			s.Due = now.Add(SyncDebounce)
			s.firstEdit = now
		} else {
			s.Due = now.Add(SyncInterval)
		}
	} else {
		if s.failures < 5 {
			s.failures++
		}
		delay := time.Duration(5<<uint(s.failures-1)) * time.Second
		if delay > SyncInterval {
			delay = SyncInterval
		}
		s.Due = now.Add(delay)
		s.Dirty = true
		s.firstEdit = time.Time{}
	}
}
