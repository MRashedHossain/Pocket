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
