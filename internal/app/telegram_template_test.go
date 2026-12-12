package app

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestTelegramMetaUsesTheStandardLayout(t *testing.T) {
	loc := &ClientLocation{City: "Moscow", Country: "Russia", CountryCode: "RU", ASN: "AS24638", Company: "Rambler Internet Holding LLC"}
	meta := telegramMetaLines(
		protocolHTTP,
		Webhook{Name: "Meteor login", Slug: "magnetic-meteor-ig"},
		"81.19.83.232",
		time.Date(2026, 12, 12, 13, 54, 28, 0, time.UTC),
		loc,
		"",
		"https://webhooks.altperfect.com/at/magnetic-meteor-ig/x",
	)
	want := strings.Join([]string{
		"🌐 HTTP // Meteor login",
		"📡 *IP*: 81.19.83.232",
		"📍 *Location*: 🇷🇺 Moscow, Russia",
		"🏢 *Org*: Rambler Internet Holding LLC (AS24638)",
		"📆 *Time*: 12 Dec 2026 13:54:28",
		"[View here](https://webhooks.altperfect.com/at/magnetic-meteor-ig/x)",
	}, "\n")
	if meta != want {
		t.Fatalf("meta =\n%s\nwant\n%s", meta, want)
	}
}

func TestTelegramHeaderNamesTheProtocol(t *testing.T) {
	cases := []struct {
		protocol string
		want     string
	}{
		{protocolHTTP, "🌐 HTTP // magnetic-meteor-ig"},
		{protocolDNS, "🔎 DNS // magnetic-meteor-ig"},
	}
	for _, tc := range cases {
		got := telegramHeader(tc.protocol, Webhook{Slug: "magnetic-meteor-ig"})
		if got != tc.want {
			t.Fatalf("header for %s = %q, want %q", tc.protocol, got, tc.want)
		}
	}
}

func TestTelegramMetaFallsBackToTheSlugWhenTheNameIsEmpty(t *testing.T) {
	got := telegramHeader(protocolDNS, Webhook{Slug: "silent-beacon-xa"})
	if got != "🔎 DNS // silent-beacon-xa" {
		t.Fatalf("header = %q", got)
	}
}

func TestTelegramMetaOmitsLinesItHasNoValueFor(t *testing.T) {
	meta := telegramMetaLines(
		protocolHTTP,
		Webhook{Slug: "magnetic-meteor-ig"},
		"203.0.113.10",
		time.Date(2026, 12, 12, 13, 54, 28, 0, time.UTC),
		nil,
		"",
		"",
	)
	want := "🌐 HTTP // magnetic-meteor-ig\n📡 *IP*: 203.0.113.10\n📆 *Time*: 12 Dec 2026 13:54:28"
	if meta != want {
		t.Fatalf("meta =\n%s\nwant\n%s", meta, want)
	}
}

func TestTelegramMetaRendersAnOrgWithoutACompany(t *testing.T) {
	loc := &ClientLocation{ASN: "AS9402"}
	meta := telegramMetaLines(protocolHTTP, Webhook{Slug: "s"}, "1.2.3.4", time.Unix(0, 0), loc, "", "")
	if !strings.Contains(meta, "🏢 *Org*: AS9402\n") {
		t.Fatalf("meta = %q", meta)
	}
}

func TestTelegramMetaEscapesProviderTextInsideBoldLabels(t *testing.T) {
	loc := &ClientLocation{Company: "Rambler_Internet *Holding* [LLC]", ASN: "AS24638"}
	meta := telegramMetaLines(protocolHTTP, Webhook{Slug: "s"}, "1.2.3.4", time.Unix(0, 0), loc, "", "")
	if !strings.Contains(meta, `🏢 *Org*: Rambler\_Internet \*Holding\* \[LLC\] (AS24638)`) {
		t.Fatalf("provider text must be escaped, labels must not be:\n%s", meta)
	}
}

func TestTelegramMetaCarriesTheDNSPayload(t *testing.T) {
	meta := telegramMetaLines(protocolDNS, Webhook{Slug: "s"}, "1.2.3.4", time.Unix(0, 0), nil, "helloworld", "")
	if !strings.Contains(meta, "🔖 *Payload*: helloworld\n") {
		t.Fatalf("meta = %q", meta)
	}
}

func TestTelegramTimeUsesADayMonthYearClock(t *testing.T) {
	got := formatTelegramTime(time.Date(2026, 12, 12, 13, 54, 28, 0, time.UTC))
	if got != "12 Dec 2026 13:54:28" {
		t.Fatalf("time = %q", got)
	}
}

func TestBuildTelegramDNSMessageUsesTheSameHead(t *testing.T) {
	q := DNSQuery{
		QName:     "helloworld.silent-beacon-xa.oob.altperfect.com.",
		QType:     "A",
		RemoteIP:  "95.93.12.53",
		CreatedAt: time.Date(2026, 12, 12, 13, 54, 28, 0, time.UTC),
	}
	msg := buildTelegramDNSMessage(
		Webhook{Name: "Beacon", Slug: "silent-beacon-xa"},
		q,
		"silent-beacon-xa.oob.altperfect.com",
		"https://webhooks.altperfect.com/at/silent-beacon-xa/abc",
		nil,
	)
	for _, want := range []string{
		"🔎 DNS // Beacon\n",
		"📡 *IP*: 95.93.12.53\n",
		"🔖 *Payload*: helloworld\n",
		"📆 *Time*: 12 Dec 2026 13:54:28\n",
		"[View here](https://webhooks.altperfect.com/at/silent-beacon-xa/abc)",
		"```dns\n",
	} {
		if !strings.Contains(msg, want) {
			t.Fatalf("message is missing %q:\n%s", want, msg)
		}
	}
	if strings.Index(msg, "🔖") > strings.Index(msg, "📆") {
		t.Fatalf("payload must precede the time line:\n%s", msg)
	}
}

func TestBuildTelegramDNSMessageOmitsAPayloadOutsideTheChannel(t *testing.T) {
	q := DNSQuery{QName: "oob.altperfect.com.", QType: "SOA", RemoteIP: "1.2.3.4", CreatedAt: time.Unix(0, 0)}
	msg := buildTelegramDNSMessage(Webhook{Slug: "silent-beacon-xa"}, q, "", "", nil)
	if strings.Contains(msg, "Payload") {
		t.Fatalf("a name outside the channel has no payload:\n%s", msg)
	}
}

func TestTelegramTransportErrorNamesTheCause(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want string
	}{
		{"timeout", timeoutError{}, "telegram request timed out after 10 seconds"},
		{"proxy", errors.New("socks connect failed"), "telegram request failed through SOCKS5 proxy"},
		{"refused", errors.New("dial tcp: connection refused"), "telegram network connection failed"},
		{"other", errors.New("unexpected"), "telegram request failed"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := telegramTransportError(tc.err); got != tc.want {
				t.Fatalf("message = %q, want %q", got, tc.want)
			}
		})
	}
}

type timeoutError struct{}

func (timeoutError) Error() string   { return "i/o timeout" }
func (timeoutError) Timeout() bool   { return true }
func (timeoutError) Temporary() bool { return true }

func TestTelegramProxyURLRequiresAHostAndAPort(t *testing.T) {
	if _, err := telegramProxyURL(TelegramSettings{ProxyHost: "", ProxyPort: 1080}); err == nil {
		t.Fatal("a missing host must be refused")
	}
	if _, err := telegramProxyURL(TelegramSettings{ProxyHost: "127.0.0.1", ProxyPort: 0}); err == nil {
		t.Fatal("port 0 must be refused")
	}
	if _, err := telegramProxyURL(TelegramSettings{ProxyHost: "127.0.0.1", ProxyPort: 70000}); err == nil {
		t.Fatal("a port above 65535 must be refused")
	}
}

func TestTelegramProxyURLCarriesCredentials(t *testing.T) {
	got, err := telegramProxyURL(TelegramSettings{ProxyHost: "10.0.0.2", ProxyPort: 1080, ProxyUsername: "socks", ProxyPassword: "s3cret"})
	if err != nil {
		t.Fatalf("proxy url: %v", err)
	}
	if got.Scheme != "socks5" || got.Host != "10.0.0.2:1080" {
		t.Fatalf("proxy url = %s", got.String())
	}
	if user := got.User.Username(); user != "socks" {
		t.Fatalf("username = %q", user)
	}
	if password, _ := got.User.Password(); password != "s3cret" {
		t.Fatalf("password = %q", password)
	}
	bare, err := telegramProxyURL(TelegramSettings{ProxyHost: "10.0.0.2", ProxyPort: 1080})
	if err != nil {
		t.Fatalf("proxy url: %v", err)
	}
	if bare.User != nil {
		t.Fatalf("no credentials means no userinfo: %s", bare.String())
	}
}
