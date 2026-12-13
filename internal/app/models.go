package app

import (
	"encoding/json"
	"time"
)

const defaultWebhookResponseBody = "ok\n"
const defaultWebhookResponseType = "text/plain; charset=utf-8"
const defaultWebhookResponseStatus = 200

type Owner struct {
	ID        int64
	TokenHash string
	CreatedAt time.Time
}

type Webhook struct {
	ID               int64
	Slug             string
	Name             string
	OwnerID          int64
	ShareEnabled     bool
	TelegramEnabled  bool
	ShareNonce       string
	ResponseBody     string
	ResponseType     string
	ResponseStatus   int
	ResponseLocation string
	ResponseHeaders  json.RawMessage
	ResponseRules    json.RawMessage
	ResponseDelayMS  int
	ResponseJitterMS int
	CreatedAt        time.Time
	UpdatedAt        time.Time
	RequestCount     int64
	LastRequestAt    *time.Time
}

type ResponseHeader struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// ResponseRule answers a matching capture instead of the channel's default
// reply. Rules are tried in order and the first match answers, so the operator
// reads them top to bottom the way they are written.
type ResponseRule struct {
	Field  string `json:"field"`
	Name   string `json:"name"`
	Mode   string `json:"mode"`
	Value  string `json:"value"`
	Status int    `json:"status"`
	Type   string `json:"contentType"`
	Body   string `json:"body"`
	// Location is the address a 3xx rule redirects to. It is what the default
	// reply's Location field is, per rule.
	Location string `json:"location"`
}

type TelegramSettings struct {
	OwnerID       int64
	BotToken      string
	ChatID        string
	ProxyEnabled  bool
	ProxyHost     string
	ProxyPort     int
	ProxyUsername string
	ProxyPassword string
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type CapturedRequest struct {
	ID                 int64
	WebhookID          int64
	PublicID           string
	Method             string
	Path               string
	QueryString        string
	RemoteIP           string
	ClientOrg          string
	ClientASN          string
	Headers            json.RawMessage
	Body               []byte
	BodyTruncated      bool
	ContentLength      int64
	ResponseStatusCode int
	ResponseHeaders    json.RawMessage
	ResponseBody       string
	Note               string
	CreatedAt          time.Time
}

// DNSQuery is one captured DNS query, the DNS-side twin of CapturedRequest.
// PublicID is console-generated so it satisfies the same URL contract; SourceID
// is dnsoob's id and makes ingest idempotent across retries.
type DNSQuery struct {
	ID        int64     `json:"-"`
	WebhookID int64     `json:"-"`
	PublicID  string    `json:"publicId"`
	SourceID  string    `json:"-"`
	QName     string    `json:"qName"`
	QType     string    `json:"qType"`
	Channel   string    `json:"channel"`
	RemoteIP  string    `json:"remoteIp"`
	ClientOrg string    `json:"clientOrg"`
	ClientASN string    `json:"clientAsn"`
	Answer    string    `json:"answer"`
	TTL       int       `json:"ttl"`
	Note      string    `json:"note"`
	CreatedAt time.Time `json:"createdAt"`
}

type DNSQueryInput struct {
	WebhookID int64
	PublicID  string
	SourceID  string
	QName     string
	QType     string
	Channel   string
	RemoteIP  string
	Answer    string
	TTL       int
	Note      string
	At        time.Time
}

type DNSQueryResult struct {
	Query    DNSQuery
	Inserted bool
}

// Interaction is the protocol-neutral shape the console lists: one entity for
// OOB traffic regardless of transport.
type Interaction struct {
	Protocol    string    `json:"protocol"`
	PublicID    string    `json:"publicId"`
	Method      string    `json:"method,omitempty"`
	QType       string    `json:"qType,omitempty"`
	Path        string    `json:"path,omitempty"`
	QName       string    `json:"qName,omitempty"`
	QueryString string    `json:"queryString,omitempty"`
	RemoteIP    string    `json:"remoteIp"`
	Note        string    `json:"note"`
	CreatedAt   time.Time `json:"createdAt"`
}

func (i Interaction) Target() string {
	if i.Protocol == "dns" {
		return i.QName
	}
	return i.Path
}
