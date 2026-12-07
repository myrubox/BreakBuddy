package main

import (
	"testing"
	"time"
)

func TestSchedule(t *testing.T) {
	z := time.Unix(0, 0)
	var s schedule
	s.reset(z, 20, 60)
	at := func(m int) int { return s.next(z.Add(time.Duration(m)*time.Minute), 20, 60) }
	for _, x := range []struct{ m, k int }{{19, 0}, {20, Eyes}, {20, 0}, {40, Eyes}, {59, 0}, {60, Both}} {
		if g := at(x.m); g != x.k {
			t.Fatalf("minute %d got %d want %d", x.m, g, x.k)
		}
	}
	s.postpone(z.Add(time.Hour), Both)
	if at(64) != 0 || at(65) != Both || at(65) != 0 {
		t.Fatal("snooze failed")
	}
	s.reset(z.Add(2*time.Hour), 20, 60)
	if at(139) != 0 || at(140) != Eyes {
		t.Fatal("reset after idle failed")
	}
}

func TestNoDrift(t *testing.T) {
	z := time.Unix(0, 0)
	var s schedule
	s.reset(z, 20, 60)
	if s.next(z.Add(20*time.Minute+time.Second), 20, 60) != Eyes ||
		s.next(z.Add(40*time.Minute+2*time.Second), 20, 60) != Eyes ||
		s.next(z.Add(60*time.Minute), 20, 60) != Both {
		t.Fatal("late checks must not cause reminder drift")
	}
}

func TestScreenTimeRepeatsAndKeepsProgress(t *testing.T) {
	z := time.Unix(100, 0)
	var w workClock
	var s schedule
	s.reset(w.now(), 20, 30)
	for _, x := range []struct {
		wall    int
		blocked bool
		want    int
	}{
		{0, false, 0}, {10, false, 0}, {20, false, Eyes},
		{24, false, 0}, {25, true, 0}, {80, true, 0}, {81, false, 0},
		{86, false, 0}, {87, false, Posture}, {97, false, Eyes},
		{117, false, Both}, {137, false, Eyes}, {147, false, Posture},
		{157, false, Eyes}, {177, false, Both},
	} {
		w.update(z.Add(time.Duration(x.wall)*time.Minute), x.blocked)
		if x.blocked {
			continue
		}
		if got := s.next(w.now(), 20, 30); got != x.want {
			t.Fatalf("wall minute %d: got %d, want %d", x.wall, got, x.want)
		}
	}
}

func TestSnoozeDoesNotShiftCadence(t *testing.T) {
	var w workClock
	var s schedule
	raw := time.Unix(100, 0)
	at := func(m int, blocked bool) int {
		w.update(raw.Add(time.Duration(m)*time.Minute), blocked)
		if blocked {
			return 0
		}
		return s.next(w.now(), 20, 30)
	}
	at(0, false)
	s.reset(w.now(), 20, 30)
	if at(20, false) != Eyes {
		t.Fatal("missing first reminder")
	}
	s.postpone(w.now(), Eyes)
	at(21, false)
	at(22, true)
	at(82, false)
	if at(85, false) != 0 || at(86, false) != Eyes || at(91, false) != Posture || at(101, false) != Eyes {
		t.Fatal("snooze must survive pause and leave regular cadence intact")
	}
}
