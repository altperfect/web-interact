package app

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
)

// Owner-facing API for DNS rows and for the merged interaction list.
//
// Both protocols are one entity in the UI, so the list endpoint is shared and
// the per-row endpoints only differ in storage.

func (a *App) handleOwnerInteractions(w http.ResponseWriter, r *http.Request, ownerID int64, slug string, parts []string) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	webhook, err := a.store.GetWebhookForOwner(r.Context(), ownerID, slug)
	if err != nil {
		writeSQLError(w, err)
		return
	}

	if len(parts) == 1 {
		publicID := parts[0]
		if !validatePublicID(publicID) {
			writeError(w, http.StatusNotFound, "not found")
			return
		}
		if query, ok := a.dnsQueryForDetail(r, webhook, publicID); ok {
			writeJSON(w, http.StatusOK, map[string]any{"protocol": "dns", "dnsQuery": query})
			return
		}
		request, err := a.store.GetRequest(r.Context(), webhook.ID, publicID)
		if err != nil {
			writeSQLError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"protocol": "http",
			"request":  a.ownerRequestResponse(r, webhook, request),
		})
		return
	}

	var kinds []string
	if raw := strings.TrimSpace(r.URL.Query().Get("kinds")); raw != "" {
		for _, k := range strings.Split(raw, ",") {
			if k = strings.TrimSpace(k); k != "" {
				kinds = append(kinds, k)
			}
		}
	}
	limit := queryInt(r, "limit", 100)
	items, err := a.store.ListInteractions(r.Context(), webhook.ID, kinds, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load interactions")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"interactions": items})
}

func (a *App) handleOwnerDNSQuery(w http.ResponseWriter, r *http.Request, ownerID int64, slug string, parts []string) {
	webhook, err := a.store.GetWebhookForOwner(r.Context(), ownerID, slug)
	if err != nil {
		writeSQLError(w, err)
		return
	}
	if len(parts) == 0 {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		rows, err := a.store.ListDNSQueries(r.Context(), webhook.ID, queryInt(r, "limit", 100))
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not load dns queries")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"queries": rows})
		return
	}

	publicID := parts[0]
	if !validatePublicID(publicID) {
		writeError(w, http.StatusNotFound, "not found")
		return
	}

	switch r.Method {
	case http.MethodGet:
		query, err := a.store.GetDNSQuery(r.Context(), webhook.ID, publicID)
		if err != nil {
			writeSQLError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"query": query})
	case http.MethodPatch:
		var payload struct {
			Note *string `json:"note"`
		}
		if !decodeJSON(w, r, &payload) {
			return
		}
		if payload.Note == nil {
			writeError(w, http.StatusBadRequest, "note is required")
			return
		}
		query, err := a.store.SetDNSQueryNote(r.Context(), webhook.ID, publicID, *payload.Note)
		if err != nil {
			writeSQLError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"query": query})
	case http.MethodDelete:
		deleted, err := a.store.DeleteDNSQuery(r.Context(), webhook.ID, publicID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not delete dns query")
			return
		}
		if !deleted {
			writeError(w, http.StatusNotFound, "not found")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// dnsQueryForDetail resolves a DNS row for the shared detail page, returning
// ok=false when the public id belongs to an HTTP request instead.
func (a *App) dnsQueryForDetail(r *http.Request, webhook Webhook, publicID string) (DNSQuery, bool) {
	query, err := a.store.GetDNSQuery(r.Context(), webhook.ID, publicID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return DNSQuery{}, false
		}
		return DNSQuery{}, false
	}
	return query, true
}

func queryInt(r *http.Request, key string, fallback int) int {
	v := strings.TrimSpace(r.URL.Query().Get(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return fallback
	}
	if n > 500 {
		return 500
	}
	return n
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := readJSON(r, dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return false
	}
	return true
}
