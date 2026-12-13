package app

import (
	"context"
	"errors"
	"testing"
)

// A network is named by the lookup that answers the notification's question, so
// the capture records exactly what that lookup returned.
func TestLookupClientNetworkNamesTheProvider(t *testing.T) {
	app := &App{geo: newGeoResolver(func(_ context.Context, rawURL string) ([]byte, error) {
		return []byte(`{"success":true,"country":"Australia","connection":{"asn":13335,"org":"Cloudflare, Inc."}}`), nil
	})}

	org, asn := app.lookupClientNetwork(context.Background(), "203.0.113.7")
	if org != "Cloudflare, Inc." || asn != "AS13335" {
		t.Fatalf("got %q %q, want the provider the lookup answered with", org, asn)
	}
}

// An address with no network to name leaves both halves blank: a local caller,
// and one the lookup could not place.
func TestLookupClientNetworkLeavesUnnameableAddressesBlank(t *testing.T) {
	app := &App{geo: newGeoResolver(func(_ context.Context, rawURL string) ([]byte, error) {
		return nil, errors.New("no answer")
	})}

	for _, rawIP := range []string{"127.0.0.1", "10.0.0.5", "not-an-ip", ""} {
		org, asn := app.lookupClientNetwork(context.Background(), rawIP)
		if org != "" || asn != "" {
			t.Fatalf("%q named %q %q, want nothing", rawIP, org, asn)
		}
	}
}
