package database

import "testing"

func TestDSNValueQuotesUnsafeValues(t *testing.T) {
	cases := map[string]string{
		"plain":          "plain",
		"":               "''",
		"with space":     "'with space'",
		`it's`:           `'it\'s'`,
		`back\slash`:     `'back\\slash'`,
		"x sslmode=none": "'x sslmode=none'",
	}
	for in, want := range cases {
		if got := dsnValue(in); got != want {
			t.Errorf("dsnValue(%q) = %q, want %q", in, got, want)
		}
	}
}
