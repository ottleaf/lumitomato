package app

import "testing"

func TestSanitizeDurationInput(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"25", "25"},
		{"-15", "15"},
		{"25.5", "255"},
		{" 3a0b ", "30"},
		{"12345", "123"},
		{"007", "007"},
	}
	for _, tc := range cases {
		if got := sanitizeDurationInput(tc.in); got != tc.want {
			t.Errorf("sanitizeDurationInput(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestParseDurationMinutes(t *testing.T) {
	cases := []struct {
		in     string
		want   int
		wantOK bool
	}{
		{"", 0, false},
		{"   ", 0, false},
		{"abc", 0, false},
		{"0", 0, false},
		{"000", 0, false},
		{"1", 1, true},
		{"025", 25, true},
		{"180", 180, true},
		{"181", 0, false},
		{"999", 0, false},
	}
	for _, tc := range cases {
		got, ok := parseDurationMinutes(tc.in)
		if ok != tc.wantOK || got != tc.want {
			t.Errorf("parseDurationMinutes(%q) = (%d, %v), want (%d, %v)", tc.in, got, ok, tc.want, tc.wantOK)
		}
	}
}
