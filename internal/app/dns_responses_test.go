package app

import (
	"strings"
	"testing"
)

func TestNormalizeDNSResponsesDefaults(t *testing.T) {
	got, err := normalizeDNSResponses([]DNSResponse{{
		Name:   "",
		QType:  "a",
		Values: []string{" 10.0.0.1 ", "10.0.0.1", ""},
	}})
	if err != nil {
		t.Fatalf("normalizeDNSResponses: %v", err)
	}
	want := DNSResponse{Name: "*", QType: "A", TTL: 60, Values: []string{"10.0.0.1"}, Strategy: "all"}
	if got[0].Name != want.Name || got[0].QType != want.QType || got[0].TTL != want.TTL {
		t.Fatalf("rule = %+v, want %+v", got[0], want)
	}
	if got[0].Strategy != want.Strategy {
		t.Fatalf("strategy = %q, want %q", got[0].Strategy, want.Strategy)
	}
	if len(got[0].Values) != 1 || got[0].Values[0] != "10.0.0.1" {
		t.Fatalf("values = %v, want one trimmed, deduplicated address", got[0].Values)
	}
}

func TestNormalizeDNSResponsesKeepsDottedName(t *testing.T) {
	got, err := normalizeDNSResponses([]DNSResponse{{
		Name:   "A.B.",
		QType:  "TXT",
		TTL:    30,
		Values: []string{"hello world"},
	}})
	if err != nil {
		t.Fatalf("normalizeDNSResponses: %v", err)
	}
	if got[0].Name != "a.b" {
		t.Fatalf("name = %q, want a.b", got[0].Name)
	}
}

func TestNormalizeDNSResponsesRejects(t *testing.T) {
	cases := []struct {
		name  string
		rules []DNSResponse
		want  string
	}{
		{
			name:  "no type",
			rules: []DNSResponse{{Name: "*", Values: []string{"10.0.0.1"}}},
			want:  "record type",
		},
		{
			name:  "unanswerable type",
			rules: []DNSResponse{{Name: "*", QType: "MX", Values: []string{"mail.example.com"}}},
			want:  "not answerable",
		},
		{
			name:  "ipv6 in an A record",
			rules: []DNSResponse{{Name: "*", QType: "A", Values: []string{"2001:db8::1"}}},
			want:  "not an IPv4 address",
		},
		{
			name:  "ipv4 in an AAAA record",
			rules: []DNSResponse{{Name: "*", QType: "AAAA", Values: []string{"10.0.0.1"}}},
			want:  "not an IPv6 address",
		},
		{
			name:  "single-label target",
			rules: []DNSResponse{{Name: "*", QType: "CNAME", Values: []string{"target"}}},
			want:  "not a host name",
		},
		{
			name:  "rebind on a TXT record",
			rules: []DNSResponse{{Name: "*", QType: "TXT", Strategy: "rebind", Values: []string{"x"}}},
			want:  "only makes sense for A and AAAA",
		},
		{
			name:  "unknown strategy",
			rules: []DNSResponse{{Name: "*", QType: "A", Strategy: "shuffle", Values: []string{"10.0.0.1"}}},
			want:  "unknown strategy",
		},
		{
			name:  "wildcard mixed into the name",
			rules: []DNSResponse{{Name: "a*", QType: "A", Values: []string{"10.0.0.1"}}},
			want:  "whole name",
		},
		{
			name:  "no values",
			rules: []DNSResponse{{Name: "*", QType: "A", Values: []string{"  "}}},
			want:  "at least one value",
		},
		{
			name:  "ttl above a day",
			rules: []DNSResponse{{Name: "*", QType: "A", TTL: 86401, Values: []string{"10.0.0.1"}}},
			want:  "ttl must be between",
		},
		{
			name: "duplicate name and type",
			rules: []DNSResponse{
				{Name: "abc", QType: "A", Values: []string{"10.0.0.1"}},
				{Name: "ABC", QType: "A", Values: []string{"10.0.0.2"}},
			},
			want: "two responses answer",
		},
		{
			name: "too many values",
			rules: []DNSResponse{{
				Name:   "abc",
				QType:  "TXT",
				Values: []string{"1", "2", "3", "4", "5", "6", "7", "8", "9"},
			}},
			want: "at most",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := normalizeDNSResponses(tc.rules)
			if err == nil {
				t.Fatalf("expected an error mentioning %q", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %q, want it to mention %q", err, tc.want)
			}
		})
	}
}

// The whole published name is what the resolver keys on, so 63 characters is a
// legal name and 64 is not; the boundary is asserted from both sides.
func TestNormalizeDNSResponseNameLengthBoundary(t *testing.T) {
	longest := strings.Repeat("a", dnsNameMaxLen)
	if _, err := normalizeDNSResponseName(longest); err != nil {
		t.Fatalf("a %d character name was refused: %v", dnsNameMaxLen, err)
	}
	if _, err := normalizeDNSResponseName(longest + "a"); err == nil {
		t.Fatalf("a %d character name was accepted", dnsNameMaxLen+1)
	}
}

func TestNormalizeDNSResponsesRejectsMoreThanTheLimit(t *testing.T) {
	rules := make([]DNSResponse, 0, maxDNSResponses+1)
	for i := 0; i <= maxDNSResponses; i++ {
		rules = append(rules, DNSResponse{
			Name:   "n" + string(rune('a'+i)),
			QType:  "A",
			Values: []string{"10.0.0.1"},
		})
	}
	_, err := normalizeDNSResponses(rules)
	if err == nil || !strings.Contains(err.Error(), "at most 20 responses") {
		t.Fatalf("error = %v, want the rule-count limit", err)
	}
}

func TestValidDNSHostname(t *testing.T) {
	good := []string{"example.com", "Example.COM.", "a.b-c.example.org"}
	for _, h := range good {
		if !validDNSHostname(h) {
			t.Fatalf("%q should be a host name", h)
		}
	}
	bad := []string{"", "localhost", "-a.example.com", "a-.example.com", "a b.example.com", "a..b"}
	for _, h := range bad {
		if validDNSHostname(h) {
			t.Fatalf("%q should not be a host name", h)
		}
	}
}

// A type the answering engine does not support must be refused, not passed
// through unchecked: an unvalidated value is a malformed reply, not an empty
// one.
func TestUnanswerableTypeIsRefused(t *testing.T) {
	if err := validateDNSResponseValue("SRV", "10 5 5060 sip.example.com"); err == nil {
		t.Fatal("an unanswerable type must not pass value validation")
	}
}

// Every type the table accepts needs a rule its values are checked against, so
// adding a type to the table is also adding its validation.
func TestEveryAnswerableTypeHasAValueRule(t *testing.T) {
	bad := map[string]string{
		"A":     "not-an-address",
		"AAAA":  "not-an-address",
		"CNAME": "not a host",
		"NS":    "not a host",
		"TXT":   strings.Repeat("x", 256),
	}
	for qtype := range dnsResponseTypes {
		value, ok := bad[qtype]
		if !ok {
			t.Fatalf("type %s has no bad-value fixture; add one before it ships", qtype)
		}
		if err := validateDNSResponseValue(qtype, value); err == nil {
			t.Errorf("%s accepted %q", qtype, value)
		}
	}
}
