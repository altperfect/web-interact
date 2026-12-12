package app

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// Telegram notifications for DNS interactions. Mirrors the HTTP notification
// shape (meta lines, monospace body, detail link), with a dig-style body
// instead of a raw HTTP request.

func (a *App) notifyTelegramDNSAsync(webhook Webhook, q DNSQuery, host string, detailURL string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()

		settings, err := a.store.GetTelegramSettings(ctx, webhook.OwnerID)
		if err != nil {
			if ctx.Err() == nil {
				logNotificationError("load telegram settings", err)
			}
			return
		}

		message := buildTelegramDNSMessage(webhook, q, host, detailURL, a.clientLocation(ctx, q.RemoteIP))
		if err := sendTelegramMessage(settings, message); err != nil {
			logNotificationError("send telegram notification", err)
		}
	}()
}

func buildTelegramDNSMessage(webhook Webhook, q DNSQuery, host string, detailURL string, loc *ClientLocation) string {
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
