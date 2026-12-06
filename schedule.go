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
