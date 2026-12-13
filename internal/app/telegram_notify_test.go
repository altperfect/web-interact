package app

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestBuildTelegramRequestMessagesIncludesDetailLink(t *testing.T) {
	headers, err := json.Marshal(map[string][]string{
		"User-Agent": {"curl/8.0"},
	})
	if err != nil {
		t.Fatal(err)
	}

	detailURL := "https://webhooks.altperfect.com/at/magnetic-meteor-ig/bkceK0Y1VdbM5BQOTla13G94p7FjwkJk"
	messages := buildTelegramRequestMessages(
		Webhook{Slug: "magnetic-meteor-ig"},
		CapturedRequest{
			PublicID:      "bkceK0Y1VdbM5BQOTla13G94p7FjwkJk",
			Method:        "POST",
			Path:          "/at/magnetic-meteor-ig/login",
			RemoteIP:      "203.0.113.10",
			Headers:       headers,
			Body:          []byte("hello"),
			CreatedAt:     time.Date(2026, 6, 19, 12, 34, 56, 0, time.UTC),
			ContentLength: 5,
		},
		"webhooks.altperfect.com",
		detailURL,
		nil,
	)

	if len(messages) != 1 {
		t.Fatalf("message count = %d, want 1", len(messages))
	}
	if !strings.Contains(messages[0], "[View here]("+detailURL+")") {
		t.Fatalf("telegram message does not include detail link:\n%s", messages[0])
	}
	if !strings.Contains(messages[0], "POST /at/magnetic-meteor-ig/login HTTP/1.1") {
		t.Fatalf("telegram message does not include formatted request:\n%s", messages[0])
	}
}

// Both transports send through this one loop, so the rule that a failed send
// stops the notification is pinned here for both.
func TestSendMessagesStopsAtTheFirstFailure(t *testing.T) {
	sent := 0
	failure := errors.New("telegram refused")
	err := sendMessages(TelegramSettings{}, []string{"one", "two", "three"}, func(_ TelegramSettings, message string) error {
		sent++
		if message == "two" {
			return failure
		}
		return nil
	})
	if !errors.Is(err, failure) {
		t.Fatalf("sendMessages() error = %v, want the sender's failure", err)
	}
	if sent != 2 {
		t.Fatalf("sender called %d times, want 2 (it must stop after the failure)", sent)
	}
}

func TestSendMessagesDeliversEveryMessageInOrder(t *testing.T) {
	var sent []string
	err := sendMessages(TelegramSettings{}, []string{"one", "two"}, func(_ TelegramSettings, message string) error {
		sent = append(sent, message)
		return nil
	})
	if err != nil {
		t.Fatalf("sendMessages() error = %v, want nil", err)
	}
	if strings.Join(sent, ",") != "one,two" {
		t.Fatalf("sender saw %v, want the messages in order", sent)
	}
}
