package config

import "testing"

func TestParse(t *testing.T) {
	for _, args := range [][]string{
		{"-listen", "0.0.0.0:8080"},
		{"-listen", "[::]:8080"},
		{"-listen", "127.0.0.1:0"},
		{"-shutdown-timeout", "0s"},
		{"-shutdown-timeout", "61s"},
		{"-state-dir", "../private"},
		{"-backup-panel", "-setup-admin", "owner"},
		{"-enroll-mfa", "owner", "-recover-mfa", "owner"},
		{"-enroll-mfa="},
		{"unexpected"},
	} {
		if _, err := Parse(args); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
	if _, err := Parse([]string{"-listen", "[::1]:8080", "-state-dir", "/var/lib/homelabs"}); err != nil {
		t.Fatal(err)
	}
}
