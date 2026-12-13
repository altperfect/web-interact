package app

import (
	"context"
	"fmt"
	"strings"
)

// Telegram notifications for DNS interactions. Mirrors the HTTP notification
// shape (meta lines, monospace body, detail link), with a dig-style body
// instead of a raw HTTP request.

func (a *App) notifyTelegramDNSAsync(webhook Webhook, q DNSQuery, detailURL string) {
	a.notifyTelegramAsync(webhook.OwnerID, func(ctx context.Context) []string {
		return []string{buildTelegramDNSMessage(webhook, q, detailURL, a.clientLocation(ctx, q.RemoteIP))}
	})
}

func buildTelegramDNSMessage(webhook Webhook, q DNSQuery, detailURL string, loc *ClientLocation) string {
	meta := telegramMetaLines(protocolDNS, webhook, q.RemoteIP, q.CreatedAt, loc, dnsPayloadLabel(q, webhook), detailURL)
	body := sanitizeTelegramCodeBlock(formatDNSNotification(q))
	return meta + "\n\n```dns\n" + body + "\n```"
}

// formatDNSNotification renders the query the way dig prints it. Only the
// question is known to the console; the answer is served by dnsoob.
func formatDNSNotification(q DNSQuery) string {
	name := dnsFQDN(q.QName)
	return fmt.Sprintf(";; QUESTION SECTION:\n;%s IN %s\n\n;; captured by dnsoob, answer not stored", name, q.QType)
}

func dnsPayloadLabel(q DNSQuery, webhook Webhook) string {
	label := strings.TrimSuffix(q.QName, ".")
	suffix := "." + webhook.Slug
	if i := strings.Index(label, suffix); i > 0 {
		return label[:i]
	}
	return ""
}

func dnsFQDN(name string) string {
	if strings.HasSuffix(name, ".") {
		return name
	}
	return name + "."
}
