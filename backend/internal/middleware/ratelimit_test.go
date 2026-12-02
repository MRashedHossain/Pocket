package middleware

import (
	"testing"
	"time"
)

func TestLimiterBurstThenRefill(t *testing.T) {
	l := NewLimiter(5)
	now := time.Unix(0, 0)
	l.now = func() time.Time { return now }

	for i := 0; i < 5; i++ {
		if ok, _ := l.Allow("k"); !ok {
			t.Fatalf("request %d should pass", i+1)
		}
	}
	ok, wait := l.Allow("k")
	if ok || wait <= 0 || wait > 12*time.Second {
		t.Fatalf("6th request: ok=%v wait=%v, want blocked with wait <= 12s", ok, wait)
	}
	if ok, _ := l.Allow("other"); !ok {
		t.Fatal("keys must be independent")
	}
	now = now.Add(12 * time.Second) // one token per 12s at 5/min
	if ok, _ := l.Allow("k"); !ok {
		t.Fatal("token should refill after 12s")
	}
	if ok, _ := l.Allow("k"); ok {
		t.Fatal("only one token should have refilled")
	}
}

func TestNilLimiterAllowsEverything(t *testing.T) {
	var l *Limiter = NewLimiter(0)
	for i := 0; i < 100; i++ {
		if ok, _ := l.Allow("k"); !ok {
			t.Fatal("disabled limiter blocked a request")
		}
	}
}
