package notify

import (
	"testing"
	"time"
)

func TestMoney(t *testing.T) {
	for n, want := range map[int64]string{0: "৳0", 999: "৳999", 1000: "৳1,000", 1234567: "৳1,234,567", -300: "−৳300"} {
		if got := Money(n, "৳"); got != want {
			t.Errorf("Money(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestValidLink(t *testing.T) {
	for link, ok := range map[string]bool{
		"": true, "/budgets": true, "/debts?x=1": true,
		"//evil.com": false, "https://evil.com": false, "budgets": false, "/a b": false, "/\\evil": false,
	} {
		if ValidLink(link) != ok {
			t.Errorf("ValidLink(%q) = %v", link, !ok)
		}
	}
}

func TestNextRun(t *testing.T) {
	dhaka := time.FixedZone("BDT", 6*3600)
	at := func(h, m int) time.Time { return time.Date(2026, 12, 10, h, m, 0, 0, dhaka) }
	cases := []struct {
		now, want time.Time
	}{
		{at(8, 0), at(9, 0)},
		{at(9, 0), at(9, 0).AddDate(0, 0, 1)},
		{at(23, 30), at(9, 0).AddDate(0, 0, 1)},
		// 02:30 UTC is 08:30 in Dhaka: today's 09:00, not tomorrow's.
		{time.Date(2026, 12, 10, 2, 30, 0, 0, time.UTC), at(9, 0)},
	}
	for _, c := range cases {
		got, err := NextRun(c.now, "09:00", dhaka)
		if err != nil || !got.Equal(c.want) {
			t.Errorf("NextRun(%v) = %v, %v; want %v", c.now, got, err, c.want)
		}
	}
	if _, err := NextRun(at(1, 0), "9am", dhaka); err == nil {
		t.Error("bad time accepted")
	}
}

func TestMonthLabel(t *testing.T) {
	if got := monthLabel("2026-12"); got != "December 2026" {
		t.Fatal(got)
	}
}
