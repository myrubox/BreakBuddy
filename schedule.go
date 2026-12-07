package main

import "time"

const (
	Eyes    = 1
	Posture = 2
	Both    = 3
)

type schedule struct {
	eye, pose, snoozeAt time.Time
	snoozed             int
}

func (s *schedule) reset(now time.Time, e, p int) {
	*s = schedule{eye: now.Add(time.Duration(e) * time.Minute), pose: now.Add(time.Duration(p) * time.Minute)}
}
func (s *schedule) postpone(now time.Time, kind int) {
	s.snoozed |= kind
	s.snoozeAt = now.Add(5 * time.Minute)
}
func (s *schedule) next(now time.Time, e, p int) int {
	k := 0
	if !now.Before(s.eye) {
		k |= Eyes
		s.eye = advance(s.eye, now, e)
	}
	if !now.Before(s.pose) {
		k |= Posture
		s.pose = advance(s.pose, now, p)
	}
	if s.snoozed != 0 && !now.Before(s.snoozeAt) {
		k |= s.snoozed
		s.snoozed = 0
	}
	return k
}

func advance(due, now time.Time, minutes int) time.Time {
	interval := time.Duration(minutes) * time.Minute
	return due.Add((now.Sub(due)/interval + 1) * interval)
}

// workClock measures screen time, not keyboard activity. Blocked spans (locked
// session, display off, sleep or a manual pause) don't erase earlier progress.
type workClock struct {
	last    time.Time
	elapsed time.Duration
	blocked bool
}

func (w *workClock) update(now time.Time, blocked bool) {
	if !w.last.IsZero() && !blocked && !w.blocked {
		if d := now.Sub(w.last); d > 0 {
			w.elapsed += d
		}
	}
	w.last = now
	w.blocked = blocked
}

func (w *workClock) now() time.Time {
	return time.Unix(0, 0).Add(w.elapsed)
}
