package app

import "testing"

// A prefix is a promise: type it and the search reads that part of the
// interaction, not the whole row. Anything else has to stay the free text the
// operator already knows, or the box stops being predictable.
func TestASearchPrefixNamesTheFieldToRead(t *testing.T) {
	cases := []struct {
		raw   string
		field string
		text  string
	}{
		{"ua:sqlmap", searchFieldUA, "sqlmap"},
		{"UA:Sqlmap/1.7", searchFieldUA, "Sqlmap/1.7"},
		{"body:paid", searchFieldBody, "paid"},
		{"ip:203.0.113.7", searchFieldIP, "203.0.113.7"},
		{"type:TXT", searchFieldType, "TXT"},
		{"  ua:  sqlmap  ", searchFieldUA, "sqlmap"},
		{"sqlmap", searchFieldAny, "sqlmap"},
		{"  sqlmap  ", searchFieldAny, "sqlmap"},
		{"ua:", searchFieldAny, "ua:"},
		{":x", searchFieldAny, ":x"},
		{"after:2020-01-01", searchFieldAny, "after:2020-01-01"},
		{"http://example.com", searchFieldAny, "http://example.com"},
		{"ua:a:b", searchFieldUA, "a:b"},
		{"", searchFieldAny, ""},
	}
	for _, tc := range cases {
		got := parseSearchFilter(tc.raw)
		if got.Field != tc.field || got.Text != tc.text {
			t.Errorf("parseSearchFilter(%q) = {%q, %q}, want {%q, %q}", tc.raw, got.Field, got.Text, tc.field, tc.text)
		}
	}
}
