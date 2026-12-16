package sysutil

import "testing"

func TestIsWindowsReservedName(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"CON", true},
		{"con.txt", true},
		{"nul", true},
		{"COM1", true},
		{"lpt9.md", true},
		{"AUX ", true},
		{"console", false},
		{"normal-file.png", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := IsWindowsReservedName(tc.in); got != tc.want {
			t.Errorf("IsWindowsReservedName(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestFileURL(t *testing.T) {
	if got := FileURL("/tmp/a b/c#1?x=1%20.html"); got != "file:///tmp/a%20b/c%231%3Fx=1%2520.html" {
		t.Fatalf("unexpected unix FileURL: %s", got)
	}
	if got := FileURL("C:/Users/me/my file.html"); got != "file:///C:/Users/me/my%20file.html" {
		t.Fatalf("unexpected win FileURL: %s", got)
	}
}

func TestSQLiteFileDSN(t *testing.T) {
	got := SQLiteFileDSN("/tmp/a#1?b%2/learn.db", "_pragma=journal_mode(WAL)")
	want := "file:/tmp/a%231%3Fb%252/learn.db?_pragma=journal_mode(WAL)"
	if got != want {
		t.Fatalf("SQLiteFileDSN = %q, want %q", got, want)
	}
}
