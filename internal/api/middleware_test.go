package api

import (
	"testing"
	"time"
)

func TestFailureLimiterBlocksAfterLimit(t *testing.T) {
	l := newLimiters(3)
	now := time.Now()
	key := "203.0.113.9"
	if l.blocked(key, now) {
		t.Fatal("new key is blocked")
	}
	for i := 0; i < 3; i++ {
		if !l.allow(key, now) {
			t.Fatalf("attempt %d rejected", i+1)
		}
	}
	if !l.blocked(key, now) {
		t.Fatal("key should be blocked after three failures")
	}
	if l.blocked("198.51.100.4", now) {
		t.Fatal("another key must stay open")
	}
	if l.blocked(key, now.Add(61*time.Second)) {
		t.Fatal("key should unblock after the window")
	}
}

func TestLimiterLimitCanChange(t *testing.T) {
	l := newLimiters(1)
	now := time.Now()
	key := "203.0.113.10"
	if !l.allow(key, now) {
		t.Fatal("first request rejected")
	}
	if l.allow(key, now) {
		t.Fatal("second request allowed at limit 1")
	}
	l.setLimit(2)
	if !l.allow(key, now) {
		t.Fatal("second request rejected after raising limit")
	}
	if l.allow(key, now) {
		t.Fatal("third request allowed at limit 2")
	}
	l.setLimit(1)
	if l.allow(key, now) {
		t.Fatal("request allowed after lowering limit below current hits")
	}
}
