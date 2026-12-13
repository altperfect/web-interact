package app

import (
	"encoding/json"
	"testing"
)

// The response settings a user saves are read back by several paths: the list
// the console loads, the single-row read the modal refreshes from, and the
// one-column writers behind rename and share. They drifted apart once — the
// list query kept its own column list, so rules, delay and jitter came back
// zero on every reopen while the channel still answered correctly. This test
// holds all of them to the same answer.
func TestEveryWebhookReadCarriesResponseSettings(t *testing.T) {
	store, ctx := openDNSTestStore(t)
	owner, err := store.EnsureOwner(ctx, "response-reads")
	if err != nil {
		t.Fatalf("owner: %v", err)
	}
	webhook, err := store.CreateWebhook(ctx, owner.ID)
	if err != nil {
		t.Fatalf("webhook: %v", err)
	}
	want := ResponseRule{
		Field:  "path",
		Mode:   "equals",
		Value:  "/probe",
		Status: 418,
		Type:   "text/plain; charset=utf-8",
		Body:   "teapot",
	}
	if _, err := store.SetWebhookResponse(ctx, owner.ID, webhook.Slug, WebhookResponseInput{
		Body:        "ok\n",
		ContentType: "text/plain; charset=utf-8",
		StatusCode:  200,
		Rules:       []ResponseRule{want},
		DelayMS:     1500,
		JitterMS:    400,
	}); err != nil {
		t.Fatalf("save response: %v", err)
	}

	check := func(where string, got Webhook) {
		t.Helper()
		if got.ResponseDelayMS != 1500 || got.ResponseJitterMS != 400 {
			t.Errorf("%s: delay/jitter = %d/%d, want 1500/400", where, got.ResponseDelayMS, got.ResponseJitterMS)
		}
		var rules []ResponseRule
		if err := json.Unmarshal(got.ResponseRules, &rules); err != nil {
			t.Fatalf("%s: rules are not JSON: %v", where, err)
		}
		if len(rules) != 1 || rules[0].Value != want.Value || rules[0].Status != want.Status {
			t.Errorf("%s: rules = %+v, want one rule on %s", where, rules, want.Value)
		}
	}

	if got, err := store.GetWebhookForOwner(ctx, owner.ID, webhook.Slug); err != nil {
		t.Fatalf("get: %v", err)
	} else {
		check("GetWebhookForOwner", got)
	}

	listed, err := store.ListWebhooks(ctx, owner.ID)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	var found *Webhook
	for i := range listed {
		if listed[i].Slug == webhook.Slug {
			found = &listed[i]
		}
	}
	if found == nil {
		t.Fatalf("list does not carry %s", webhook.Slug)
	}
	check("ListWebhooks", *found)

	if got, err := store.SetWebhookName(ctx, owner.ID, webhook.Slug, "renamed"); err != nil {
		t.Fatalf("rename: %v", err)
	} else {
		check("SetWebhookName", got)
	}
	if got, err := store.SetTelegramEnabled(ctx, owner.ID, webhook.Slug, true); err != nil {
		t.Fatalf("telegram: %v", err)
	} else {
		check("SetTelegramEnabled", got)
	}
	if got, err := store.SetWebhookResponse(ctx, owner.ID, webhook.Slug, WebhookResponseInput{
		Body: "ok\n", ContentType: "text/plain; charset=utf-8", StatusCode: 200,
		Rules: []ResponseRule{want}, DelayMS: 1500, JitterMS: 400,
	}); err != nil {
		t.Fatalf("save again: %v", err)
	} else {
		check("SetWebhookResponse", got)
	}
}
