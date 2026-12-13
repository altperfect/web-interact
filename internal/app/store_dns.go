package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Store methods for DNS rows and for the protocol-neutral interaction list.

const dnsQueryColumns = `id, webhook_id, public_id, source_id, qname, qtype, channel, remote_ip, client_org, client_asn, answer, ttl, note, created_at`

// dnsQueryColumnsQualified is dnsQueryColumns as a join against webhooks needs
// it, every column carrying the q alias.
var dnsQueryColumnsQualified = qualifyColumns("q", dnsQueryColumns)

// qualifyColumns prefixes each column of a bare list with an alias, so the
// column list and the scan targets stay one decision rather than two that drift.
func qualifyColumns(alias, columns string) string {
	parts := strings.Split(columns, ", ")
	for i := range parts {
		parts[i] = alias + "." + parts[i]
	}
	return strings.Join(parts, ", ")
}

func dnsScanTargets(q *DNSQuery) []any {
	return []any{&q.ID, &q.WebhookID, &q.PublicID, &q.SourceID, &q.QName, &q.QType, &q.Channel, &q.RemoteIP, &q.ClientOrg, &q.ClientASN, &q.Answer, &q.TTL, &q.Note, &q.CreatedAt}
}

func scanDNSQuery(row interface{ Scan(...any) error }) (DNSQuery, error) {
	var q DNSQuery
	err := row.Scan(dnsScanTargets(&q)...)
	return q, err
}

// searchDNSQueries finds a needle in the resolved side of the feed, with the
// same shape the HTTP half returns so the two merge into one list.
func (s *Store) searchDNSQueries(ctx context.Context, ownerID int64, filter searchFilter, webhookSlug string, limit int) ([]InteractionSearchResult, error) {
	return s.searchTransport(ctx, ownerID, filter, webhookSlug, limit, dnsSearchSpec)
}

// The resolved half of the search: a name, a record type, an answer, and
// whoever asked, newest row first.
var dnsSearchSpec = searchSpec{
	joins:   "FROM dns_queries q\nJOIN webhooks w ON w.id = q.webhook_id",
	columns: dnsQueryColumnsQualified,
	targets: func(hit *InteractionSearchResult) []any { return dnsScanTargets(&hit.DNS) },
	where: `lower(q.public_id) LIKE $2 ESCAPE '\'
	OR lower(q.qname) LIKE $2 ESCAPE '\'
	OR lower(q.qtype) LIKE $2 ESCAPE '\'
	OR lower(q.channel) LIKE $2 ESCAPE '\'
	OR lower(q.remote_ip) LIKE $2 ESCAPE '\'
	OR lower(q.remote_ip) LIKE $2 ESCAPE '\'
	OR lower(q.client_org) LIKE $2 ESCAPE '\'
	OR lower(q.client_asn) LIKE $2 ESCAPE '\'
	OR lower(q.answer) LIKE $2 ESCAPE '\'`,
	fields: map[string]string{
		searchFieldIP:   `q.remote_ip`,
		searchFieldType: `q.qtype`,
	},
	order:    "q.created_at DESC, q.id DESC",
	protocol: protocolDNS,
}

// SetDNSQueryClientNetwork records which network a name was asked from, once
// the lookup has answered. Like the HTTP half it runs after the row is stored.
func (s *Store) SetDNSQueryClientNetwork(ctx context.Context, id int64, org, asn string) error {
	return s.setClientNetwork(ctx, "dns_queries", id, org, asn)
}

// CreateDNSQuery inserts one query. A repeated SourceID is a no-op so a
// forwarder retry cannot duplicate a row; Inserted reports whether this call
// created it.
func (s *Store) CreateDNSQuery(ctx context.Context, in DNSQueryInput) (DNSQueryResult, error) {
	at := in.At
	if at.IsZero() {
		at = time.Now().UTC()
	}
	var q DNSQuery
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO dns_queries (webhook_id, public_id, source_id, qname, qtype, channel, remote_ip, answer, ttl, note, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT (source_id) DO NOTHING
		RETURNING `+dnsQueryColumns,
		in.WebhookID, in.PublicID, in.SourceID, in.QName, in.QType, in.Channel, in.RemoteIP, in.Answer, in.TTL, in.Note, at,
	).Scan(dnsScanTargets(&q)...)
	if err == nil {
		return DNSQueryResult{Query: q, Inserted: true}, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return DNSQueryResult{}, err
	}
	existing, err := scanDNSQuery(s.db.QueryRowContext(ctx, `SELECT `+dnsQueryColumns+` FROM dns_queries WHERE source_id = $1`, in.SourceID))
	if err != nil {
		return DNSQueryResult{}, err
	}
	return DNSQueryResult{Query: existing, Inserted: false}, nil
}

func (s *Store) ListDNSQueries(ctx context.Context, webhookID int64, limit int) ([]DNSQuery, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+dnsQueryColumns+` FROM dns_queries WHERE webhook_id = $1 ORDER BY created_at DESC, id DESC LIMIT $2`, webhookID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]DNSQuery, 0, limit)
	for rows.Next() {
		q, err := scanDNSQuery(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, rows.Err()
}

func (s *Store) GetDNSQuery(ctx context.Context, webhookID int64, publicID string) (DNSQuery, error) {
	q, err := scanDNSQuery(s.db.QueryRowContext(ctx, `SELECT `+dnsQueryColumns+` FROM dns_queries WHERE webhook_id = $1 AND public_id = $2`, webhookID, publicID))
	if errors.Is(err, sql.ErrNoRows) {
		return DNSQuery{}, sql.ErrNoRows
	}
	return q, err
}

func (s *Store) SetDNSQueryNote(ctx context.Context, webhookID int64, publicID, note string) (DNSQuery, error) {
	q, err := scanDNSQuery(s.db.QueryRowContext(ctx, `
		UPDATE dns_queries SET note = $3 WHERE webhook_id = $1 AND public_id = $2
		RETURNING `+dnsQueryColumns, webhookID, publicID, note))
	if errors.Is(err, sql.ErrNoRows) {
		return DNSQuery{}, sql.ErrNoRows
	}
	return q, err
}

func (s *Store) DeleteDNSQuery(ctx context.Context, webhookID int64, publicID string) (bool, error) {
	return s.deleteByPublicID(ctx, "dns_queries", webhookID, publicID)
}

// ListInteractions returns HTTP requests and DNS queries as one list, newest
// first. kinds restricts the result ("http", "dns"); nil means both.
func (s *Store) ListInteractions(ctx context.Context, webhookID int64, kinds []string, limit int) ([]Interaction, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	httpOn := kinds == nil
	dnsOn := kinds == nil
	for _, k := range kinds {
		switch k {
		case "http":
			httpOn = true
		case "dns":
			dnsOn = true
		default:
			return nil, fmt.Errorf("unknown kind %q", k)
		}
	}

	query := `
		SELECT protocol, public_id, method, qtype, path, qname, query_string, remote_ip, note, created_at
		FROM (
			SELECT 'http' AS protocol, public_id, method, '' AS qtype, path, '' AS qname, query_string, remote_ip, note, created_at, id
			FROM captured_requests WHERE webhook_id = $1 AND $2
			UNION ALL
			SELECT 'dns' AS protocol, public_id, '' AS method, qtype, '' AS path, qname, '' AS query_string, remote_ip, note, created_at, id
			FROM dns_queries WHERE webhook_id = $1 AND $3
		) AS u
		ORDER BY created_at DESC, id DESC
		LIMIT $4`
	rows, err := s.db.QueryContext(ctx, query, webhookID, httpOn, dnsOn, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Interaction, 0, limit)
	for rows.Next() {
		var i Interaction
		if err := rows.Scan(&i.Protocol, &i.PublicID, &i.Method, &i.QType, &i.Path, &i.QName, &i.QueryString, &i.RemoteIP, &i.Note, &i.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}
