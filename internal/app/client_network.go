package app

import (
	"context"
	"log"
	"time"
)

// The console can say which network a caller came from only if the capture
// recorded it, and the lookup that answers that question leaves the machine.
// So it happens after the caller has been answered, on a context detached from
// the request: the request's own context is already done by then, and a slow or
// unreachable provider costs the operator the column, never the capture.
// Loopback and private addresses have no network to name and stay blank by
// design, so a local test never shows a company.
const clientNetworkLookupTimeout = 5 * time.Second

func (a *App) recordRequestNetwork(ctx context.Context, id int64, rawIP string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), clientNetworkLookupTimeout)
	defer cancel()
	org, asn := a.lookupClientNetwork(ctx, rawIP)
	if org == "" && asn == "" {
		return
	}
	if err := a.store.SetRequestClientNetwork(ctx, id, org, asn); err != nil {
		log.Printf("capture network: record request %d: %v", id, err)
	}
}

func (a *App) recordDNSQueryNetwork(ctx context.Context, id int64, rawIP string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), clientNetworkLookupTimeout)
	defer cancel()
	org, asn := a.lookupClientNetwork(ctx, rawIP)
	if org == "" && asn == "" {
		return
	}
	if err := a.store.SetDNSQueryClientNetwork(ctx, id, org, asn); err != nil {
		log.Printf("capture network: record query %d: %v", id, err)
	}
}

// lookupClientNetwork names the network behind an address, or answers with two
// empty strings when there is none to name.
func (a *App) lookupClientNetwork(ctx context.Context, rawIP string) (string, string) {
	if a.geo == nil || rawIP == "" {
		return "", ""
	}
	location, ok := a.geo.Lookup(ctx, rawIP)
	if !ok {
		return "", ""
	}
	return location.Company, location.ASN
}
