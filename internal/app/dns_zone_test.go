package app

import "testing"

func TestUnderDNSZone(t *testing.T) {
	cases := []struct {
		host, zone string
		want       bool
	}{
		{"oob.altperfect.com", "oob.altperfect.com", true},
		{"ghost.oob.altperfect.com", "oob.altperfect.com", true},
		{"web.ghost.oob.altperfect.com", "oob.altperfect.com", true},
		{"ghost.oob.altperfect.com:443", "oob.altperfect.com", true},
		{"GHOST.OOB.AltPerfect.com.", "oob.altperfect.com", true},
		{"notoob.altperfect.com", "oob.altperfect.com", false},
		{"webhooks.altperfect.com", "oob.altperfect.com", false},
		{"", "oob.altperfect.com", false},
		{"ghost.oob.altperfect.com", "", false},
	}
	for _, tc := range cases {
		if got := underDNSZone(tc.host, tc.zone); got != tc.want {
			t.Errorf("underDNSZone(%q, %q) = %v want %v", tc.host, tc.zone, got, tc.want)
		}
	}
}
