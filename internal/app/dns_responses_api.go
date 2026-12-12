package app

import (
	"net/http"
)

type dnsResponsesBody struct {
	Responses []DNSResponse `json:"responses"`
}

// handleOwnerDNSResponses reads and replaces one webhook's answer set.
func (a *App) handleOwnerDNSResponses(w http.ResponseWriter, r *http.Request, ownerID int64, slug string) {
	switch r.Method {
	case http.MethodGet:
		rules, err := a.store.ListDNSResponses(r.Context(), ownerID, slug)
		if err != nil {
			writeSQLError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, dnsResponsesBody{Responses: rules})
	case http.MethodPut:
		var body dnsResponsesBody
		if err := readJSON(r, &body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON body")
			return
		}
		rules, err := normalizeDNSResponses(body.Responses)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := a.store.SetDNSResponses(r.Context(), ownerID, slug, rules); err != nil {
			writeSQLError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, dnsResponsesBody{Responses: rules})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// handleDNSRules is the pull endpoint dnsoob polls. It is authenticated with
// the same shared secret and signature scheme as the ingest direction, so the
// resolver needs no second credential to read its own configuration.
func (a *App) handleDNSRules(w http.ResponseWriter, r *http.Request) {
	if !a.dnsEnabled() {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !a.dnsSignatureValid(r, nil) {
		writeError(w, http.StatusUnauthorized, "invalid signature")
		return
	}
	channels, version, err := a.store.AllDNSResponses(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load responses")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"version":  version,
		"channels": channels,
	})
}
