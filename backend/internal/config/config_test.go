package config

import (
	"strings"
	"testing"
)

func TestValidate(t *testing.T) {
	strong := strings.Repeat("a1b2", 16) // 64 bytes, not a placeholder

	cases := []struct {
		name    string
		release bool
		secret  string
		wantErr bool
	}{
		{"dev allows default", false, "change-this-in-production", false},
		{"dev allows short", false, "x", false},
		{"release rejects shipped default", true, "change-this-in-production", true},
		{"release rejects env example default", true, "change-this-to-a-long-random-string", true},
		{"release rejects long placeholder", true, "CHANGE-THIS-" + strong, true},
		{"release rejects short key", true, "short-but-random-91f3", true},
		{"release accepts strong key", true, strong, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := (&Config{Release: tc.release, SecretKey: tc.secret}).Validate()
			if (err != nil) != tc.wantErr {
				t.Fatalf("Validate() err = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

func TestLoadReleaseFromGinMode(t *testing.T) {
	t.Setenv("GIN_MODE", "release")
	if !Load().Release {
		t.Fatal("GIN_MODE=release should set Release")
	}
	t.Setenv("GIN_MODE", "debug")
	if Load().Release {
		t.Fatal("GIN_MODE=debug should not set Release")
	}
}

func TestValidateCORSOrigins(t *testing.T) {
	for origin, ok := range map[string]bool{
		"https://app.example.com":      true,
		"http://localhost:5173":        true,
		"https://app.example.com/":     true,
		"*":                            false,
		"app.example.com":              false,
		"https://app.example.com/path": false,
		"ftp://app.example.com":        false,
	} {
		err := (&Config{CORSOrigins: []string{origin}}).Validate()
		if (err == nil) != ok {
			t.Errorf("%q: err = %v, want ok=%v", origin, err, ok)
		}
	}
}

func TestValidateNotificationSchedule(t *testing.T) {
	ok := []Config{{NotifyDailyAt: "09:00", AppTimezone: "Asia/Dhaka"}, {NotifyDailyAt: "off"}, {}}
	for _, c := range ok {
		if err := c.Validate(); err != nil {
			t.Errorf("%+v: %v", c, err)
		}
	}
	bad := []Config{{NotifyDailyAt: "9am"}, {AppTimezone: "Mars/Olympus"}}
	for _, c := range bad {
		if err := c.Validate(); err == nil {
			t.Errorf("%+v accepted", c)
		}
	}
}

func TestValidatePushAndMail(t *testing.T) {
	for _, tc := range []struct {
		name string
		cfg  Config
		ok   bool
	}{
		{"nothing set", Config{}, true},
		{"one VAPID key", Config{VAPIDPublicKey: "pub"}, false},
		{"keys without subject", Config{VAPIDPublicKey: "pub", VAPIDPrivateKey: "priv"}, false},
		{"keys with mailto", Config{VAPIDPublicKey: "pub", VAPIDPrivateKey: "priv", VAPIDSubject: "mailto:ops@example.com"}, true},
		{"keys with https", Config{VAPIDPublicKey: "pub", VAPIDPrivateKey: "priv", VAPIDSubject: "https://pocket.example.com"}, true},
		{"smtp without public url", Config{SMTPURL: "smtp://h:587?from=a%40b.co"}, false},
		{"smtp without from", Config{SMTPURL: "smtp://h:587", PublicURL: "https://p.example"}, false},
		{"smtp ok", Config{SMTPURL: "smtps://u:p@h?from=a%40b.co", PublicURL: "https://p.example"}, true},
	} {
		if err := tc.cfg.Validate(); (err == nil) != tc.ok {
			t.Errorf("%s: err = %v, want ok=%v", tc.name, err, tc.ok)
		}
	}
}
