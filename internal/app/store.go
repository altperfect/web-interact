package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	_ "github.com/lib/pq"
)

type Store struct {
	db *sql.DB
}

func OpenStore(ctx context.Context, databaseURL string) (*Store, error) {
	db, err := sql.Open("postgres", databaseURL)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(30 * time.Minute)

	deadline := time.Now().Add(45 * time.Second)
	for {
		err = db.PingContext(ctx)
		if err == nil {
			return &Store{db: db}, nil
		}
		if time.Now().After(deadline) {
			db.Close()
			return nil, err
		}
		select {
		case <-ctx.Done():
			db.Close()
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) Migrate(ctx context.Context) error {
	schema := `
CREATE TABLE IF NOT EXISTS owners (
	id BIGSERIAL PRIMARY KEY,
	token_hash TEXT NOT NULL UNIQUE,
	created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS webhooks (
	id BIGSERIAL PRIMARY KEY,
	slug TEXT NOT NULL UNIQUE,
	display_name TEXT NOT NULL DEFAULT '',
	owner_id BIGINT NOT NULL REFERENCES owners(id) ON DELETE CASCADE,
	share_enabled BOOLEAN NOT NULL DEFAULT false,
	telegram_enabled BOOLEAN NOT NULL DEFAULT false,
	share_nonce TEXT NOT NULL,
	response_body TEXT NOT NULL DEFAULT E'ok\n',
	response_content_type TEXT NOT NULL DEFAULT 'text/plain; charset=utf-8',
	response_status_code INTEGER NOT NULL DEFAULT 200,
	response_location TEXT NOT NULL DEFAULT '',
	response_headers JSONB NOT NULL DEFAULT '[]'::jsonb,
	response_rules JSONB NOT NULL DEFAULT '[]'::jsonb,
	response_delay_ms INTEGER NOT NULL DEFAULT 0,
	response_jitter_ms INTEGER NOT NULL DEFAULT 0,
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE webhooks ADD COLUMN IF NOT EXISTS display_name TEXT NOT NULL DEFAULT '';
ALTER TABLE webhooks ADD COLUMN IF NOT EXISTS telegram_enabled BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE webhooks ADD COLUMN IF NOT EXISTS response_body TEXT NOT NULL DEFAULT E'ok\n';
ALTER TABLE webhooks ADD COLUMN IF NOT EXISTS response_content_type TEXT NOT NULL DEFAULT 'text/plain; charset=utf-8';
ALTER TABLE webhooks ADD COLUMN IF NOT EXISTS response_status_code INTEGER NOT NULL DEFAULT 200;
ALTER TABLE webhooks ADD COLUMN IF NOT EXISTS response_location TEXT NOT NULL DEFAULT '';
ALTER TABLE webhooks ADD COLUMN IF NOT EXISTS response_headers JSONB NOT NULL DEFAULT '[]'::jsonb;
ALTER TABLE webhooks ADD COLUMN IF NOT EXISTS response_rules JSONB NOT NULL DEFAULT '[]'::jsonb;
ALTER TABLE webhooks ADD COLUMN IF NOT EXISTS response_delay_ms INTEGER NOT NULL DEFAULT 0;
ALTER TABLE webhooks ADD COLUMN IF NOT EXISTS response_jitter_ms INTEGER NOT NULL DEFAULT 0;

CREATE INDEX IF NOT EXISTS webhooks_owner_id_idx ON webhooks(owner_id);

CREATE TABLE IF NOT EXISTS telegram_settings (
	owner_id BIGINT PRIMARY KEY REFERENCES owners(id) ON DELETE CASCADE,
	bot_token TEXT NOT NULL,
	chat_id TEXT NOT NULL,
	proxy_enabled BOOLEAN NOT NULL DEFAULT false,
	proxy_host TEXT NOT NULL DEFAULT '',
	proxy_port INTEGER NOT NULL DEFAULT 0,
	proxy_username TEXT NOT NULL DEFAULT '',
	proxy_password TEXT NOT NULL DEFAULT '',
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS captured_requests (
	id BIGSERIAL PRIMARY KEY,
	webhook_id BIGINT NOT NULL REFERENCES webhooks(id) ON DELETE CASCADE,
	public_id TEXT NOT NULL UNIQUE,
	method TEXT NOT NULL,
	path TEXT NOT NULL,
	query_string TEXT NOT NULL,
	remote_ip TEXT NOT NULL,
	headers JSONB NOT NULL,
	body BYTEA NOT NULL,
	body_truncated BOOLEAN NOT NULL,
	content_length BIGINT NOT NULL,
	response_status_code INTEGER NOT NULL DEFAULT 200,
	response_headers JSONB NOT NULL DEFAULT '[{"name":"Content-Type","value":"text/plain; charset=utf-8"}]'::jsonb,
	response_body TEXT NOT NULL DEFAULT E'ok\n',
	note TEXT NOT NULL DEFAULT '',
	created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE captured_requests ADD COLUMN IF NOT EXISTS note TEXT NOT NULL DEFAULT '';
ALTER TABLE captured_requests ADD COLUMN IF NOT EXISTS response_status_code INTEGER NOT NULL DEFAULT 200;
ALTER TABLE captured_requests ADD COLUMN IF NOT EXISTS response_headers JSONB NOT NULL DEFAULT '[{"name":"Content-Type","value":"text/plain; charset=utf-8"}]'::jsonb;
ALTER TABLE captured_requests ADD COLUMN IF NOT EXISTS response_body TEXT NOT NULL DEFAULT E'ok\n';
ALTER TABLE captured_requests ADD COLUMN IF NOT EXISTS client_org TEXT NOT NULL DEFAULT '';
ALTER TABLE captured_requests ADD COLUMN IF NOT EXISTS client_asn TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS captured_requests_webhook_created_idx ON captured_requests(webhook_id, created_at DESC);
CREATE INDEX IF NOT EXISTS captured_requests_created_idx ON captured_requests(created_at);

CREATE TABLE IF NOT EXISTS dns_queries (
	id BIGSERIAL PRIMARY KEY,
	webhook_id BIGINT NOT NULL REFERENCES webhooks(id) ON DELETE CASCADE,
	public_id TEXT NOT NULL UNIQUE,
	source_id TEXT NOT NULL UNIQUE,
	qname TEXT NOT NULL,
	qtype TEXT NOT NULL,
	channel TEXT NOT NULL,
	remote_ip TEXT NOT NULL,
	answer TEXT NOT NULL DEFAULT '',
	ttl INTEGER NOT NULL DEFAULT 0,
	note TEXT NOT NULL DEFAULT '',
	created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
ALTER TABLE dns_queries ADD COLUMN IF NOT EXISTS answer TEXT NOT NULL DEFAULT '';
ALTER TABLE dns_queries ADD COLUMN IF NOT EXISTS ttl INTEGER NOT NULL DEFAULT 0;
ALTER TABLE dns_queries ADD COLUMN IF NOT EXISTS client_org TEXT NOT NULL DEFAULT '';
ALTER TABLE dns_queries ADD COLUMN IF NOT EXISTS client_asn TEXT NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS dns_queries_webhook_created_idx ON dns_queries(webhook_id, created_at DESC);
CREATE INDEX IF NOT EXISTS dns_queries_created_idx ON dns_queries(created_at);

` + dnsResponseSchema + `
UPDATE webhooks w
SET updated_at = r.last_activity
FROM (SELECT webhook_id, max(created_at) AS last_activity FROM captured_requests GROUP BY webhook_id) r
WHERE w.id = r.webhook_id AND w.updated_at < r.last_activity;
`
	_, err := s.db.ExecContext(ctx, schema)
	return err
}

func (s *Store) Cleanup(ctx context.Context, retentionDays int) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM captured_requests WHERE created_at < now() - ($1::int * interval '1 day')`, retentionDays)
	if err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM dns_queries WHERE created_at < now() - ($1::int * interval '1 day')`, retentionDays); err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `DELETE FROM webhooks WHERE updated_at < now() - ($1::int * interval '1 day')`, retentionDays)
	return err
}

func (s *Store) EnsureOwner(ctx context.Context, hash string) (Owner, error) {
	var owner Owner
	err := s.db.QueryRowContext(ctx, `
INSERT INTO owners (token_hash)
VALUES ($1)
ON CONFLICT (token_hash) DO UPDATE SET token_hash = EXCLUDED.token_hash
RETURNING id, token_hash, created_at
`, hash).Scan(&owner.ID, &owner.TokenHash, &owner.CreatedAt)
	return owner, err
}

func (s *Store) CreateWebhook(ctx context.Context, ownerID int64) (Webhook, error) {
	for i := 0; i < 20; i++ {
		slug, err := generateSlug()
		if err != nil {
			return Webhook{}, err
		}
		nonce, err := randomToken(18)
		if err != nil {
			return Webhook{}, err
		}
		var webhook Webhook
		err = s.db.QueryRowContext(ctx, `
INSERT INTO webhooks (slug, display_name, owner_id, share_nonce)
VALUES ($1, $2, $3, $4)
ON CONFLICT (slug) DO NOTHING
RETURNING id, slug, display_name, owner_id, share_enabled, telegram_enabled, share_nonce, response_body, response_content_type, response_status_code, response_location, response_headers, response_rules, response_delay_ms, response_jitter_ms, created_at, updated_at
`, slug, slug, ownerID, nonce).Scan(
			&webhook.ID,
			&webhook.Slug,
			&webhook.Name,
			&webhook.OwnerID,
			&webhook.ShareEnabled,
			&webhook.TelegramEnabled,
			&webhook.ShareNonce,
			&webhook.ResponseBody,
			&webhook.ResponseType,
			&webhook.ResponseStatus,
			&webhook.ResponseLocation,
			&webhook.ResponseHeaders,
			&webhook.ResponseRules,
			&webhook.ResponseDelayMS,
			&webhook.ResponseJitterMS,
			&webhook.CreatedAt,
			&webhook.UpdatedAt,
		)
		if err == nil {
			return webhook, nil
		}
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		return Webhook{}, err
	}
	return Webhook{}, errors.New("could not generate a unique webhook slug")
}

// interactionCount and lastInteractionAt are used wherever a webhook is
// summarised: HTTP captures and DNS queries are the same interaction seen over
// two protocols, so they add up into one number.
const (
	interactionCount  = `(SELECT COUNT(*)::bigint FROM captured_requests c WHERE c.webhook_id = w.id) + (SELECT COUNT(*)::bigint FROM dns_queries q WHERE q.webhook_id = w.id)`
	lastInteractionAt = `GREATEST((SELECT MAX(c.created_at) FROM captured_requests c WHERE c.webhook_id = w.id), (SELECT MAX(q.created_at) FROM dns_queries q WHERE q.webhook_id = w.id))`
)

func (s *Store) ListWebhooks(ctx context.Context, ownerID int64) ([]Webhook, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT
	w.id,
	w.slug,
	w.display_name,
	w.owner_id,
	w.share_enabled,
	w.telegram_enabled,
	w.share_nonce,
	w.response_body,
	w.response_content_type,
	w.response_status_code,
	w.response_location,
	w.response_headers,
	w.created_at,
	w.updated_at,
	`+interactionCount+` AS request_count,
	`+lastInteractionAt+` AS last_request_at
FROM webhooks w
WHERE w.owner_id = $1
ORDER BY w.created_at DESC
`, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var webhooks []Webhook
	for rows.Next() {
		var webhook Webhook
		var last sql.NullTime
		if err := rows.Scan(
			&webhook.ID,
			&webhook.Slug,
			&webhook.Name,
			&webhook.OwnerID,
			&webhook.ShareEnabled,
			&webhook.TelegramEnabled,
			&webhook.ShareNonce,
			&webhook.ResponseBody,
			&webhook.ResponseType,
			&webhook.ResponseStatus,
			&webhook.ResponseLocation,
			&webhook.ResponseHeaders,
			&webhook.CreatedAt,
			&webhook.UpdatedAt,
			&webhook.RequestCount,
			&last,
		); err != nil {
			return nil, err
		}
		if last.Valid {
			webhook.LastRequestAt = &last.Time
		}
		webhooks = append(webhooks, webhook)
	}
	return webhooks, rows.Err()
}

func (s *Store) GetWebhookForOwner(ctx context.Context, ownerID int64, slug string) (Webhook, error) {
	return s.getWebhook(ctx, `WHERE owner_id = $1 AND slug = $2`, ownerID, slug)
}

func (s *Store) GetWebhookBySlug(ctx context.Context, slug string) (Webhook, error) {
	return s.getWebhook(ctx, `WHERE slug = $1`, slug)
}

func (s *Store) getWebhook(ctx context.Context, where string, args ...any) (Webhook, error) {
	query := `SELECT ` + webhookCountedColumns + `
FROM webhooks w
` + where
	var webhook Webhook
	var last sql.NullTime
	err := s.db.QueryRowContext(ctx, query, args...).Scan(
		&webhook.ID,
		&webhook.Slug,
		&webhook.Name,
		&webhook.OwnerID,
		&webhook.ShareEnabled,
		&webhook.TelegramEnabled,
		&webhook.ShareNonce,
		&webhook.ResponseBody,
		&webhook.ResponseType,
		&webhook.ResponseStatus,
		&webhook.ResponseLocation,
		&webhook.ResponseHeaders,
		&webhook.ResponseRules,
		&webhook.ResponseDelayMS,
		&webhook.ResponseJitterMS,
		&webhook.CreatedAt,
		&webhook.UpdatedAt,
		&webhook.RequestCount,
		&last,
	)
	if last.Valid {
		webhook.LastRequestAt = &last.Time
	}
	return webhook, err
}

func (s *Store) DeleteWebhook(ctx context.Context, ownerID int64, slug string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM webhooks WHERE owner_id = $1 AND slug = $2`, ownerID, slug)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

// DeleteAllWebhooks removes every webhook of one owner and reports how many
// were removed. Captured requests follow through the foreign key cascade, and
// other owners are untouched; deleting nothing is not an error.
func (s *Store) DeleteAllWebhooks(ctx context.Context, ownerID int64) (int64, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM webhooks WHERE owner_id = $1`, ownerID)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

const webhookColumns = `id, slug, display_name, owner_id, share_enabled, telegram_enabled, share_nonce, response_body, response_content_type, response_status_code, response_location, response_headers, response_rules, response_delay_ms, response_jitter_ms, created_at, updated_at`

// setWebhookColumn writes one column and returns the full row. The column name
// is a constant at every call site, never user input.
func (s *Store) setWebhookColumn(ctx context.Context, ownerID int64, slug string, column string, value any) (Webhook, error) {
	var webhook Webhook
	err := s.db.QueryRowContext(ctx, `
UPDATE webhooks
SET `+column+` = $3, updated_at = now()
WHERE owner_id = $1 AND slug = $2
RETURNING `+webhookColumns+`
`, ownerID, slug, value).Scan(
		&webhook.ID,
		&webhook.Slug,
		&webhook.Name,
		&webhook.OwnerID,
		&webhook.ShareEnabled,
		&webhook.TelegramEnabled,
		&webhook.ShareNonce,
		&webhook.ResponseBody,
		&webhook.ResponseType,
		&webhook.ResponseStatus,
		&webhook.ResponseLocation,
		&webhook.ResponseHeaders,
		&webhook.ResponseRules,
		&webhook.ResponseDelayMS,
		&webhook.ResponseJitterMS,
		&webhook.CreatedAt,
		&webhook.UpdatedAt,
	)
	return webhook, err
}

func (s *Store) SetWebhookName(ctx context.Context, ownerID int64, slug string, name string) (Webhook, error) {
	return s.setWebhookColumn(ctx, ownerID, slug, "display_name", name)
}

func (s *Store) SetShareEnabled(ctx context.Context, ownerID int64, slug string, enabled bool) (Webhook, error) {
	return s.setWebhookColumn(ctx, ownerID, slug, "share_enabled", enabled)
}

func (s *Store) SetTelegramEnabled(ctx context.Context, ownerID int64, slug string, enabled bool) (Webhook, error) {
	return s.setWebhookColumn(ctx, ownerID, slug, "telegram_enabled", enabled)
}

// WebhookResponseInput is one channel's whole answer configuration: the default
// reply, and the rules that answer a matching capture instead. It travels as one
// value so a caller cannot save rules against a reply it did not send.
type WebhookResponseInput struct {
	Body        string
	ContentType string
	StatusCode  int
	Location    string
	Headers     []ResponseHeader
	Rules       []ResponseRule
	DelayMS     int
	JitterMS    int
}

func (s *Store) SetWebhookResponse(ctx context.Context, ownerID int64, slug string, input WebhookResponseInput) (Webhook, error) {
	encodedHeaders, err := json.Marshal(input.Headers)
	if err != nil {
		return Webhook{}, err
	}
	rules := input.Rules
	if rules == nil {
		rules = []ResponseRule{}
	}
	encodedRules, err := json.Marshal(rules)
	if err != nil {
		return Webhook{}, err
	}
	var webhook Webhook
	err = s.db.QueryRowContext(ctx, `
UPDATE webhooks
SET response_body = $3,
	response_content_type = $4,
	response_status_code = $5,
	response_location = $6,
	response_headers = $7::jsonb,
	response_rules = $8::jsonb,
	response_delay_ms = $9,
	response_jitter_ms = $10,
	updated_at = now()
WHERE owner_id = $1 AND slug = $2
RETURNING id, slug, display_name, owner_id, share_enabled, telegram_enabled, share_nonce, response_body, response_content_type, response_status_code, response_location, response_headers, response_rules, response_delay_ms, response_jitter_ms, created_at, updated_at
`, ownerID, slug, input.Body, input.ContentType, input.StatusCode, input.Location, encodedHeaders, encodedRules, input.DelayMS, input.JitterMS).Scan(
		&webhook.ID,
		&webhook.Slug,
		&webhook.Name,
		&webhook.OwnerID,
		&webhook.ShareEnabled,
		&webhook.TelegramEnabled,
		&webhook.ShareNonce,
		&webhook.ResponseBody,
		&webhook.ResponseType,
		&webhook.ResponseStatus,
		&webhook.ResponseLocation,
		&webhook.ResponseHeaders,
		&webhook.ResponseRules,
		&webhook.ResponseDelayMS,
		&webhook.ResponseJitterMS,
		&webhook.CreatedAt,
		&webhook.UpdatedAt,
	)
	return webhook, err
}

func (s *Store) GetTelegramSettings(ctx context.Context, ownerID int64) (TelegramSettings, error) {
	var settings TelegramSettings
	err := s.db.QueryRowContext(ctx, `
SELECT owner_id, bot_token, chat_id, proxy_enabled, proxy_host, proxy_port, proxy_username, proxy_password, created_at, updated_at
FROM telegram_settings
WHERE owner_id = $1
`, ownerID).Scan(
		&settings.OwnerID,
		&settings.BotToken,
		&settings.ChatID,
		&settings.ProxyEnabled,
		&settings.ProxyHost,
		&settings.ProxyPort,
		&settings.ProxyUsername,
		&settings.ProxyPassword,
		&settings.CreatedAt,
		&settings.UpdatedAt,
	)
	return settings, err
}

func (s *Store) UpsertTelegramSettings(ctx context.Context, settings TelegramSettings) (TelegramSettings, error) {
	var saved TelegramSettings
	err := s.db.QueryRowContext(ctx, `
INSERT INTO telegram_settings (
	owner_id,
	bot_token,
	chat_id,
	proxy_enabled,
	proxy_host,
	proxy_port,
	proxy_username,
	proxy_password
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (owner_id) DO UPDATE SET
	bot_token = EXCLUDED.bot_token,
	chat_id = EXCLUDED.chat_id,
	proxy_enabled = EXCLUDED.proxy_enabled,
	proxy_host = EXCLUDED.proxy_host,
	proxy_port = EXCLUDED.proxy_port,
	proxy_username = EXCLUDED.proxy_username,
	proxy_password = EXCLUDED.proxy_password,
	updated_at = now()
RETURNING owner_id, bot_token, chat_id, proxy_enabled, proxy_host, proxy_port, proxy_username, proxy_password, created_at, updated_at
`,
		settings.OwnerID,
		settings.BotToken,
		settings.ChatID,
		settings.ProxyEnabled,
		settings.ProxyHost,
		settings.ProxyPort,
		settings.ProxyUsername,
		settings.ProxyPassword,
	).Scan(
		&saved.OwnerID,
		&saved.BotToken,
		&saved.ChatID,
		&saved.ProxyEnabled,
		&saved.ProxyHost,
		&saved.ProxyPort,
		&saved.ProxyUsername,
		&saved.ProxyPassword,
		&saved.CreatedAt,
		&saved.UpdatedAt,
	)
	return saved, err
}

type RequestInput struct {
	WebhookID          int64
	PublicID           string
	Method             string
	Path               string
	QueryString        string
	RemoteIP           string
	Headers            map[string][]string
	Body               []byte
	BodyTruncated      bool
	ContentLength      int64
	ResponseStatusCode int
	ResponseHeaders    []ResponseHeader
	ResponseBody       string
}

// InteractionSearchResult is one hit from the console search box, whichever
// transport produced it. Protocol names which of Request and DNS is filled.
type InteractionSearchResult struct {
	Webhook  Webhook
	Protocol string
	Request  CapturedRequest
	DNS      DNSQuery
}

func (s *Store) CreateRequest(ctx context.Context, input RequestInput) (CapturedRequest, error) {
	headers, err := json.Marshal(input.Headers)
	if err != nil {
		return CapturedRequest{}, err
	}
	responseHeaders, err := json.Marshal(input.ResponseHeaders)
	if err != nil {
		return CapturedRequest{}, err
	}
	var request CapturedRequest
	err = s.db.QueryRowContext(ctx, `
WITH activity AS (
	UPDATE webhooks SET updated_at = GREATEST(updated_at, now())
	WHERE id = $1
)
INSERT INTO captured_requests (
	webhook_id,
	public_id,
	method,
	path,
	query_string,
	remote_ip,
	headers,
	body,
	body_truncated,
	content_length,
	response_status_code,
	response_headers,
	response_body
)
VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb, $8, $9, $10, $11, $12::jsonb, $13)
RETURNING id, webhook_id, public_id, method, path, query_string, remote_ip, headers, body, body_truncated, content_length, response_status_code, response_headers, response_body, note, created_at
`,
		input.WebhookID,
		input.PublicID,
		input.Method,
		input.Path,
		input.QueryString,
		input.RemoteIP,
		headers,
		input.Body,
		input.BodyTruncated,
		input.ContentLength,
		input.ResponseStatusCode,
		responseHeaders,
		input.ResponseBody,
	).Scan(
		&request.ID,
		&request.WebhookID,
		&request.PublicID,
		&request.Method,
		&request.Path,
		&request.QueryString,
		&request.RemoteIP,
		&request.Headers,
		&request.Body,
		&request.BodyTruncated,
		&request.ContentLength,
		&request.ResponseStatusCode,
		&request.ResponseHeaders,
		&request.ResponseBody,
		&request.Note,
		&request.CreatedAt,
	)
	return request, err
}

func (s *Store) ListRequests(ctx context.Context, webhookID int64, limit int) ([]CapturedRequest, error) {
	if limit < 1 || limit > 200 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT id, webhook_id, public_id, method, path, query_string, remote_ip, headers, body, body_truncated, content_length, response_status_code, response_headers, response_body, note, created_at
FROM captured_requests
WHERE webhook_id = $1
ORDER BY created_at DESC
LIMIT $2
`, webhookID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var requests []CapturedRequest
	for rows.Next() {
		var request CapturedRequest
		if err := rows.Scan(
			&request.ID,
			&request.WebhookID,
			&request.PublicID,
			&request.Method,
			&request.Path,
			&request.QueryString,
			&request.RemoteIP,
			&request.Headers,
			&request.Body,
			&request.BodyTruncated,
			&request.ContentLength,
			&request.ResponseStatusCode,
			&request.ResponseHeaders,
			&request.ResponseBody,
			&request.Note,
			&request.CreatedAt,
		); err != nil {
			return nil, err
		}
		requests = append(requests, request)
	}
	return requests, rows.Err()
}

// webhookCountedColumns is the webhook projection every query that reads a
// webhook uses, carrying the two counts a console row shows. It is the list the
// scan helper below expects, so a column cannot be added to one and forgotten
// in the other.
const webhookCountedColumns = `w.id, w.slug, w.display_name, w.owner_id, w.share_enabled, w.telegram_enabled, w.share_nonce,
	w.response_body, w.response_content_type, w.response_status_code, w.response_location, w.response_headers, w.response_rules,
	w.response_delay_ms, w.response_jitter_ms,
	w.created_at, w.updated_at,
	` + interactionCount + ` AS request_count,
	` + lastInteractionAt + ` AS last_request_at`

const requestColumns = `r.id, r.webhook_id, r.public_id, r.method, r.path, r.query_string, r.remote_ip,
	r.client_org, r.client_asn, r.headers,
	r.body, r.body_truncated, r.content_length, r.response_status_code, r.response_headers, r.response_body,
	r.note, r.created_at`

func webhookScanTargets(w *Webhook, last *sql.NullTime) []any {
	return []any{
		&w.ID, &w.Slug, &w.Name, &w.OwnerID, &w.ShareEnabled, &w.TelegramEnabled, &w.ShareNonce,
		&w.ResponseBody, &w.ResponseType, &w.ResponseStatus, &w.ResponseLocation, &w.ResponseHeaders, &w.ResponseRules,
		&w.ResponseDelayMS, &w.ResponseJitterMS,
		&w.CreatedAt, &w.UpdatedAt, &w.RequestCount, last,
	}
}

func requestScanTargets(r *CapturedRequest) []any {
	return []any{
		&r.ID, &r.WebhookID, &r.PublicID, &r.Method, &r.Path, &r.QueryString, &r.RemoteIP,
		&r.ClientOrg, &r.ClientASN, &r.Headers,
		&r.Body, &r.BodyTruncated, &r.ContentLength, &r.ResponseStatusCode, &r.ResponseHeaders, &r.ResponseBody,
		&r.Note, &r.CreatedAt,
	}
}

// setClientNetwork writes the network a caller came from onto the table that
// holds the row. Both feeds record the same pair, and the table is a constant
// at every call site, never user input.
func (s *Store) setClientNetwork(ctx context.Context, table string, id int64, org, asn string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE `+table+` SET client_org = $2, client_asn = $3 WHERE id = $1`, id, org, asn)
	return err
}

// SetRequestClientNetwork records which network a caller came from. It is
// written after the capture has been answered, so the row is already the
// operator's before the lookup is even attempted.
func (s *Store) SetRequestClientNetwork(ctx context.Context, id int64, org, asn string) error {
	return s.setClientNetwork(ctx, "captured_requests", id, org, asn)
}

// SearchInteractions finds a needle across both feeds. The operator types a
// name into one box and cannot be asked to know whether it arrived over HTTP or
// DNS, so a hit from either transport comes back in the same list, newest first.
func (s *Store) SearchInteractions(ctx context.Context, ownerID int64, searchQuery string, webhookSlug string, limit int) ([]InteractionSearchResult, error) {
	if limit < 1 || limit > 100 {
		limit = 40
	}
	filter := parseSearchFilter(searchQuery)
	if filter.Text == "" {
		return nil, nil
	}
	slug := strings.TrimSpace(webhookSlug)

	requests, err := s.searchRequests(ctx, ownerID, filter, slug, limit)
	if err != nil {
		return nil, err
	}
	queries, err := s.searchDNSQueries(ctx, ownerID, filter, slug, limit)
	if err != nil {
		return nil, err
	}
	return newestSearchHitsFirst(requests, queries, limit), nil
}

// searchSpec is one transport's half of the search: the join, the columns and
// scan targets of its own rows, the fields a needle is matched against, and how
// its rows are ordered. searchTransport owns everything the two halves share.
type searchSpec struct {
	joins    string
	columns  string
	targets  func(*InteractionSearchResult) []any
	where    string
	fields   map[string]string
	order    string
	protocol string
}

// whereFor is the condition a filter runs on this transport. A field the
// transport does not carry matches nothing here rather than everything, so the
// other half of the feed still answers: a User-Agent is never in a DNS query,
// and a record type is never in an HTTP request.
func (spec searchSpec) whereFor(field string) (string, bool) {
	if field == searchFieldAny {
		return spec.where, true
	}
	expr, ok := spec.fields[field]
	if !ok {
		return "", false
	}
	return `lower(` + expr + `) LIKE $2 ESCAPE '\'`, true
}

func (s *Store) searchRequests(ctx context.Context, ownerID int64, filter searchFilter, webhookSlug string, limit int) ([]InteractionSearchResult, error) {
	return s.searchTransport(ctx, ownerID, filter, webhookSlug, limit, searchSpec{
		joins:   "FROM captured_requests r\nJOIN webhooks w ON w.id = r.webhook_id",
		columns: requestColumns,
		targets: func(hit *InteractionSearchResult) []any { return requestScanTargets(&hit.Request) },
		where: `lower(r.public_id) LIKE $2 ESCAPE '\'
	OR lower(r.method) LIKE $2 ESCAPE '\'
	OR lower(r.path) LIKE $2 ESCAPE '\'
	OR lower(r.query_string) LIKE $2 ESCAPE '\'
	OR lower(r.remote_ip) LIKE $2 ESCAPE '\'
	OR lower(r.note) LIKE $2 ESCAPE '\'
	OR lower(r.headers::text) LIKE $2 ESCAPE '\'
	OR lower(encode(r.body, 'escape')) LIKE $2 ESCAPE '\'
	OR lower(r.client_org) LIKE $2 ESCAPE '\'
	OR lower(r.client_asn) LIKE $2 ESCAPE '\'`,
		fields: map[string]string{
			searchFieldUA:   `r.headers->'User-Agent'->>0`,
			searchFieldBody: `encode(r.body, 'escape')`,
			searchFieldIP:   `r.remote_ip`,
		},
		order:    "r.created_at DESC",
		protocol: protocolHTTP,
	})
}

func (s *Store) searchTransport(ctx context.Context, ownerID int64, filter searchFilter, webhookSlug string, limit int, spec searchSpec) ([]InteractionSearchResult, error) {
	where, ok := spec.whereFor(filter.Field)
	if !ok {
		return nil, nil
	}
	needle := "%" + escapeLikePattern(strings.ToLower(filter.Text)) + "%"
	args := []any{ownerID, needle}
	query := `SELECT ` + webhookCountedColumns + `, ` + spec.columns + `
` + spec.joins + `
WHERE w.owner_id = $1
AND (
	` + where + `
)`
	if webhookSlug != "" {
		args = append(args, webhookSlug)
		query += fmt.Sprintf("\nAND w.slug = $%d", len(args))
	}
	args = append(args, limit)
	query += fmt.Sprintf("\nORDER BY %s\nLIMIT $%d", spec.order, len(args))

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []InteractionSearchResult
	for rows.Next() {
		result := InteractionSearchResult{Protocol: spec.protocol}
		var last sql.NullTime
		targets := append(webhookScanTargets(&result.Webhook, &last), spec.targets(&result)...)
		if err := rows.Scan(targets...); err != nil {
			return nil, err
		}
		if last.Valid {
			result.Webhook.LastRequestAt = &last.Time
		}
		results = append(results, result)
	}
	return results, rows.Err()
}

// newestSearchHitsFirst merges the two per-transport result sets into the one
// ordered list the caller asked for. Each side is already newest first, so a
// stable sort by time keeps them in order and the cap trims to the requested
// limit, which the per-side queries can only apply on their own.
func newestSearchHitsFirst(httpHits, dnsHits []InteractionSearchResult, limit int) []InteractionSearchResult {
	merged := make([]InteractionSearchResult, 0, len(httpHits)+len(dnsHits))
	merged = append(merged, httpHits...)
	merged = append(merged, dnsHits...)
	sort.SliceStable(merged, func(i, j int) bool {
		return searchHitAt(merged[i]).After(searchHitAt(merged[j]))
	})
	if len(merged) > limit {
		merged = merged[:limit]
	}
	return merged
}

func searchHitAt(hit InteractionSearchResult) time.Time {
	if hit.Protocol == protocolDNS {
		return hit.DNS.CreatedAt
	}
	return hit.Request.CreatedAt
}

func (s *Store) GetRequest(ctx context.Context, webhookID int64, publicID string) (CapturedRequest, error) {
	var request CapturedRequest
	err := s.db.QueryRowContext(ctx, `
SELECT id, webhook_id, public_id, method, path, query_string, remote_ip, headers, body, body_truncated, content_length, response_status_code, response_headers, response_body, note, created_at
FROM captured_requests
WHERE webhook_id = $1 AND public_id = $2
`, webhookID, publicID).Scan(
		&request.ID,
		&request.WebhookID,
		&request.PublicID,
		&request.Method,
		&request.Path,
		&request.QueryString,
		&request.RemoteIP,
		&request.Headers,
		&request.Body,
		&request.BodyTruncated,
		&request.ContentLength,
		&request.ResponseStatusCode,
		&request.ResponseHeaders,
		&request.ResponseBody,
		&request.Note,
		&request.CreatedAt,
	)
	return request, err
}

func (s *Store) SetRequestNote(ctx context.Context, webhookID int64, publicID string, note string) (CapturedRequest, error) {
	var request CapturedRequest
	err := s.db.QueryRowContext(ctx, `
UPDATE captured_requests
SET note = $3
WHERE webhook_id = $1 AND public_id = $2
RETURNING id, webhook_id, public_id, method, path, query_string, remote_ip, headers, body, body_truncated, content_length, response_status_code, response_headers, response_body, note, created_at
`, webhookID, publicID, note).Scan(
		&request.ID,
		&request.WebhookID,
		&request.PublicID,
		&request.Method,
		&request.Path,
		&request.QueryString,
		&request.RemoteIP,
		&request.Headers,
		&request.Body,
		&request.BodyTruncated,
		&request.ContentLength,
		&request.ResponseStatusCode,
		&request.ResponseHeaders,
		&request.ResponseBody,
		&request.Note,
		&request.CreatedAt,
	)
	return request, err
}

func (s *Store) DeleteRequest(ctx context.Context, webhookID int64, publicID string) (bool, error) {
	return s.deleteByPublicID(ctx, "captured_requests", webhookID, publicID)
}

// deleteByPublicID deletes one row of an owner-scoped interaction table. The
// table name is a constant at every call site, never user input.
func (s *Store) deleteByPublicID(ctx context.Context, table string, webhookID int64, publicID string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM `+table+` WHERE webhook_id = $1 AND public_id = $2`, webhookID, publicID)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

func escapeLikePattern(value string) string {
	replacer := strings.NewReplacer(
		`\`, `\\`,
		`%`, `\%`,
		`_`, `\_`,
	)
	return replacer.Replace(value)
}
