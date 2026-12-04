package updater

import "testing"

func TestParseVersion(t *testing.T) {
	cases := []struct {
		input  string
		want   Version
		wantOK bool
	}{
		{input: "dev", want: Version{Raw: "dev"}, wantOK: true},
		{input: "v0.0.3", want: Version{Patch: 3, Raw: "v0.0.3"}, wantOK: true},
		{input: "1.2", want: Version{Major: 1, Minor: 2, Raw: "1.2"}, wantOK: true},
		{input: "2", want: Version{Major: 2, Raw: "2"}, wantOK: true},
		{input: " v1.2.3 ", want: Version{Major: 1, Minor: 2, Patch: 3, Raw: " v1.2.3 "}, wantOK: true},
		{input: "v1.2.3-beta.1", want: Version{Major: 1, Minor: 2, Patch: 3, Raw: "v1.2.3-beta.1"}, wantOK: true},
		{input: "", wantOK: false},
		{input: "abc", wantOK: false},
		{input: "1.2.3.4", wantOK: false},
		{input: "1.x.3", wantOK: false},
		{input: "v-1.2.3", wantOK: false},
	}
	for _, tc := range cases {
		got, ok := ParseVersion(tc.input)
		if ok != tc.wantOK {
			t.Fatalf("ParseVersion(%q) ok = %v, want %v", tc.input, ok, tc.wantOK)
		}
		if ok && got != tc.want {
			t.Fatalf("ParseVersion(%q) = %#v, want %#v", tc.input, got, tc.want)
		}
	}
}

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{a: "v0.0.3", b: "0.0.3", want: 0},
		{a: "0.0.10", b: "0.0.9", want: 1},
		{a: "0.0.9", b: "0.0.10", want: -1},
		{a: "dev", b: "0.0.1", want: -1},
		{a: "0.1.0", b: "dev", want: 1},
		{a: "1.0.0", b: "1.1.0", want: -1},
		{a: "bad", b: "dev", want: 0},
	}
	for _, tc := range cases {
		if got := CompareVersions(tc.a, tc.b); got != tc.want {
			t.Fatalf("CompareVersions(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}
