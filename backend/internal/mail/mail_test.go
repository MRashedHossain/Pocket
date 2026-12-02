package mail

import (
	"net/mail"
	"strings"
	"testing"
)

func TestMessageHeaders(t *testing.T) {
	from := &mail.Address{Name: "Pocket", Address: "no-reply@pocket.app"}
	msg, err := Message(from, "nayeem@example.com", "Reset your Pocket password", "Line 1\nLine 2")
	if err != nil {
		t.Fatal(err)
	}
	s := string(msg)
	for _, want := range []string{"From: \"Pocket\" <no-reply@pocket.app>\r\n", "To: <nayeem@example.com>\r\n",
		"Subject: Reset your Pocket password\r\n", "Content-Type: text/plain; charset=utf-8\r\n", "\r\n\r\nLine 1\r\nLine 2"} {
		if !strings.Contains(s, want) {
			t.Errorf("message lacks %q:\n%s", want, s)
		}
	}
	for _, bad := range [][2]string{{"a@b.co\r\nBcc: x@y.z", "s"}, {"a@b.co", "s\r\nBcc: x@y.z"}, {"not an address", "s"}} {
		if _, err := Message(from, bad[0], bad[1], "b"); err == nil {
			t.Errorf("accepted %q / %q", bad[0], bad[1])
		}
	}
}

func TestParse(t *testing.T) {
	s, err := Parse("smtps://u:p@smtp.example.com?from=Pocket%20%3Cno-reply%40example.com%3E")
	if err != nil || s.addr != "smtp.example.com:465" || !s.implicit || s.from.Address != "no-reply@example.com" || s.auth == nil {
		t.Fatalf("smtps: %+v %v", s, err)
	}
	s, err = Parse("smtp://localhost:2525?from=a%40b.co")
	if err != nil || s.addr != "localhost:2525" || s.implicit || s.auth != nil {
		t.Fatalf("smtp: %+v %v", s, err)
	}
	for _, bad := range []string{"http://x?from=a%40b.co", "smtp://host", "smtp://?from=a%40b.co"} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
