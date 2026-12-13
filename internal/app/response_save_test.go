package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The save body is the whole contract between the modal and the channel: what
// it refuses here never reaches the store, so a reader can tell why a save was
// rejected without reading the handler.
func TestAResponseSaveIsReadOrRefusedAsOne(t *testing.T) {
	app := &App{}

	read := func(body string) (WebhookResponseInput, error) {
		req := httptest.NewRequest(http.MethodPatch, "/api/webhooks/chan-long/response", strings.NewReader(body))
		return app.responseInputFromRequest(req, "chan-long")
	}

	// A redirect rule and the channel's own redirect both carry a location.
	input, err := read(`{
		"body":"ok\n","contentType":"text/plain; charset=utf-8","statusCode":301,
		"location":"https://example.com/away","headers":[{"name":"X-Debug","value":"1"}],
		"rules":[{"field":"path","mode":"contains","value":"/go","status":302,
			"contentType":"text/plain","body":"","location":"https://example.com/next"}],
		"delayMs":1200,"jitterMs":300}`)
	if err != nil {
		t.Fatalf("a well-formed save was refused: %v", err)
	}
	if input.StatusCode != 301 || input.Location != "https://example.com/away" {
		t.Fatalf("channel reply = %d %q, want 301 https://example.com/away", input.StatusCode, input.Location)
	}
	if len(input.Rules) != 1 || input.Rules[0].Location != "https://example.com/next" {
		t.Fatalf("rules = %+v, want the rule's location kept", input.Rules)
	}
	if input.DelayMS != 1200 || input.JitterMS != 300 {
		t.Fatalf("timing = %d/%d, want 1200/300", input.DelayMS, input.JitterMS)
	}

	cases := []struct {
		name string
		body string
		want string
	}{
		{"not JSON", `{`, "invalid JSON body"},
		{"status out of range", `{"statusCode":700}`, "status code must be between 100 and 599"},
		{"content type with a line break", `{"statusCode":200,"contentType":"text/plain\r\nX: y"}`, "content type is invalid"},
		{"a redirect with nowhere to go", `{"statusCode":302}`, "location is required for 3xx responses"},
		{
			"a redirect rule with nowhere to go",
			`{"statusCode":200,"rules":[{"field":"path","mode":"contains","value":"/go","status":302}]}`,
			"location is required for 3xx responses",
		},
		{"a wait beyond the cap", `{"statusCode":200,"delayMs":30001}`, errRuleTiming.Error()},
		{
			"a header name that is empty but has a value",
			`{"statusCode":200,"headers":[{"name":"","value":"x"}]}`,
			"header name", 
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := read(tc.body)
			if err == nil {
				t.Fatal("a save that could not be answered was accepted")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %q, want it to mention %q", err.Error(), tc.want)
			}
		})
	}
}

// The handler is the whole way in: a save that lands is readable as the webhook
// the console keeps, and a method or body it cannot use is refused before the
// store is touched.
func TestTheResponseSaveHandlerStoresWhatItRead(t *testing.T) {
	store, ctx := openDNSTestStore(t)
	owner, err := store.EnsureOwner(ctx, "response-save-handler")
	if err != nil {
		t.Fatalf("owner: %v", err)
	}
	webhook, err := store.CreateWebhook(ctx, owner.ID)
	if err != nil {
		t.Fatalf("webhook: %v", err)
	}
	app := &App{store: store}

	if rec := httptest.NewRecorder(); true {
		get := httptest.NewRequest(http.MethodGet, "/api/webhooks/"+webhook.Slug+"/response", nil)
		app.handleOwnerWebhookResponse(rec, get, owner.ID, webhook.Slug)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("get status = %d, want 405", rec.Code)
		}
	}

	patchRec := httptest.NewRecorder()
	patchReq := httptest.NewRequest(http.MethodPatch, "/api/webhooks/"+webhook.Slug+"/response", strings.NewReader(
		`{"body":"hello","contentType":"text/plain","statusCode":302,`+
			`"location":"https://example.com/away","delayMs":800,"jitterMs":120,`+
			`"rules":[{"field":"path","mode":"equals","value":"/go","status":301,`+
			`"contentType":"text/plain","location":"https://example.com/next"}]}`))
	app.handleOwnerWebhookResponse(patchRec, patchReq, owner.ID, webhook.Slug)
	if patchRec.Code != http.StatusOK {
		t.Fatalf("patch status = %d body=%s", patchRec.Code, patchRec.Body.String())
	}
	var payload struct {
		Webhook struct {
			Status  *int   `json:"responseStatusCode"`
			DelayMS int    `json:"responseDelayMs"`
			Rules   []struct {
				Location string `json:"location"`
			} `json:"responseRules"`
		} `json:"webhook"`
	}
	if err := json.Unmarshal(patchRec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if payload.Webhook.Status == nil || *payload.Webhook.Status != 302 || payload.Webhook.DelayMS != 800 {
		t.Fatalf("webhook = %v / %d, want 302 / 800", payload.Webhook.Status, payload.Webhook.DelayMS)
	}
	if len(payload.Webhook.Rules) != 1 || payload.Webhook.Rules[0].Location != "https://example.com/next" {
		t.Fatalf("rules = %+v, want the saved rule with its location", payload.Webhook.Rules)
	}

	badRec := httptest.NewRecorder()
	badReq := httptest.NewRequest(http.MethodPatch, "/api/webhooks/"+webhook.Slug+"/response", strings.NewReader(`{`))
	app.handleOwnerWebhookResponse(badRec, badReq, owner.ID, webhook.Slug)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("bad body status = %d, want 400", badRec.Code)
	}
}
