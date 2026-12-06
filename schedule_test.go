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
