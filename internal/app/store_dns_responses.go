package app

import (
	"context"
	"database/sql"
	"encoding/json"
)

// dnsResponseSchema is created on every boot next to the rest of the schema.
// The version counter is separate from the rows so that removing the last rule
// still moves the number the resolver watches.
const dnsResponseSchema = `
CREATE TABLE IF NOT EXISTS dns_responses (
	id BIGSERIAL PRIMARY KEY,
	webhook_id BIGINT NOT NULL REFERENCES webhooks(id) ON DELETE CASCADE,
	name TEXT NOT NULL DEFAULT '*',
	qtype TEXT NOT NULL,
	ttl INTEGER NOT NULL DEFAULT 60,
	values JSONB NOT NULL DEFAULT '[]'::jsonb,
	strategy TEXT NOT NULL DEFAULT 'all',
	updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS dns_responses_unique ON dns_responses (webhook_id, name, qtype);
CREATE TABLE IF NOT EXISTS dns_response_version (
	id BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK (id),
	version BIGINT NOT NULL DEFAULT 0
);
INSERT INTO dns_response_version (id) VALUES (TRUE) ON CONFLICT DO NOTHING;
`

// SetDNSResponses replaces the whole answer set of one webhook. Replacement
// rather than per-row edits: the card sends what the operator sees, and a row
// that disappeared from the card must disappear from the resolver too.
func (s *Store) SetDNSResponses(ctx context.Context, ownerID int64, slug string, rules []DNSResponse) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var webhookID int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM webhooks WHERE owner_id = $1 AND slug = $2`, ownerID, slug).Scan(&webhookID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM dns_responses WHERE webhook_id = $1`, webhookID); err != nil {
		return err
	}
	for _, rule := range rules {
		values, err := json.Marshal(rule.Values)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
INSERT INTO dns_responses (webhook_id, name, qtype, ttl, values, strategy)
VALUES ($1, $2, $3, $4, $5::jsonb, $6)
`, webhookID, rule.Name, rule.QType, rule.TTL, values, rule.Strategy); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE dns_response_version SET version = version + 1 WHERE id`); err != nil {
		return err
	}
	return tx.Commit()
}

// ListDNSResponses reads one webhook's answers by owner and slug.
func (s *Store) ListDNSResponses(ctx context.Context, ownerID int64, slug string) ([]DNSResponse, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT r.name, r.qtype, r.ttl, r.values, r.strategy
FROM dns_responses r
JOIN webhooks w ON w.id = r.webhook_id
WHERE w.owner_id = $1 AND w.slug = $2
ORDER BY r.name, r.qtype
`, ownerID, slug)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanDNSResponses(rows)
}

// AllDNSResponses is what the resolver pulls: every channel's answers, keyed
// by channel (webhook slug), plus the version stamp it compares against.
func (s *Store) AllDNSResponses(ctx context.Context) (map[string][]DNSResponse, int64, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT w.slug, r.name, r.qtype, r.ttl, r.values, r.strategy
FROM dns_responses r
JOIN webhooks w ON w.id = r.webhook_id
ORDER BY w.slug, r.name, r.qtype
`)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	channels := map[string][]DNSResponse{}
	for rows.Next() {
		var slug string
		var rule DNSResponse
		var raw []byte
		if err := rows.Scan(&slug, &rule.Name, &rule.QType, &rule.TTL, &raw, &rule.Strategy); err != nil {
			return nil, 0, err
		}
		if err := json.Unmarshal(raw, &rule.Values); err != nil {
			return nil, 0, err
		}
		channels[slug] = append(channels[slug], rule)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	var version int64
	err = s.db.QueryRowContext(ctx, `SELECT version FROM dns_response_version WHERE id`).Scan(&version)
	if err == sql.ErrNoRows {
		return channels, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	return channels, version, nil
}

func scanDNSResponses(rows *sql.Rows) ([]DNSResponse, error) {
	rules := []DNSResponse{}
	for rows.Next() {
		var rule DNSResponse
		var raw []byte
		if err := rows.Scan(&rule.Name, &rule.QType, &rule.TTL, &raw, &rule.Strategy); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &rule.Values); err != nil {
			return nil, err
		}
		rules = append(rules, rule)
	}
	return rules, rows.Err()
}
