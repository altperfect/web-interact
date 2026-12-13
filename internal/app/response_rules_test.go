package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// validateRules runs a rule set through the save path with the request context
// the handler would have, so a rule's location is held to the same contract as
// the default reply's.
func validateRules(rules []ResponseRule) ([]ResponseRule, error) {
	app := &App{}
	// The slug has to be a real one: captureSlug ignores paths that could not
	// belong to a webhook, which would make the self-redirect check vacuous.
	return app.validateResponseRules(httptest.NewRequest(http.MethodPost, "/at/chan-long", nil), "chan-long", rules)
}

func TestARuleAnswersTheCaptureItMatches(t *testing.T) {
	subject := ruleSubject{Method: "POST", Path: "/checkout/42", Query: "amount=4200&currency=eur", Body: `{"status":"paid"}`}
	cases := []struct {
		name string
		rule ResponseRule
		want bool
	}{
		{"path contains", ResponseRule{Field: ruleFieldPath, Mode: ruleModeContains, Value: "/checkout"}, true},
		{"path contains nothing of the sort", ResponseRule{Field: ruleFieldPath, Mode: ruleModeContains, Value: "/admin"}, false},
		{"method equals, ignoring case", ResponseRule{Field: ruleFieldMethod, Mode: ruleModeEquals, Value: "post"}, true},
		{"method equals something else", ResponseRule{Field: ruleFieldMethod, Mode: ruleModeEquals, Value: "GET"}, false},
		{"query contains", ResponseRule{Field: ruleFieldQuery, Mode: ruleModeContains, Value: "currency=eur"}, true},
		{"body regex", ResponseRule{Field: ruleFieldBody, Mode: ruleModeRegex, Value: `"status":"\w+"`}, true},
		{"body regex that does not match", ResponseRule{Field: ruleFieldBody, Mode: ruleModeRegex, Value: `^ERROR`}, false},
		{"equals is whole value, not a substring", ResponseRule{Field: ruleFieldPath, Mode: ruleModeEquals, Value: "/checkout"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ruleMatches(tc.rule, subject); got != tc.want {
				t.Fatalf("ruleMatches = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestARuleMatchesANamedHeader(t *testing.T) {
	subject := ruleSubject{Method: "GET", Path: "/", Headers: http.Header{"User-Agent": {"sqlmap/1.7"}}}
	if !ruleMatches(ResponseRule{Field: ruleFieldHeader, Name: "User-Agent", Mode: ruleModeRegex, Value: `(?i)sqlmap|nikto`}, subject) {
		t.Fatal("a scanner's User-Agent should answer a rule written for it")
	}
	if ruleMatches(ResponseRule{Field: ruleFieldHeader, Name: "X-Api-Key", Mode: ruleModeContains, Value: "sqlmap"}, subject) {
		t.Fatal("a rule on a header the capture did not carry must not match")
	}
}

func TestARuleThatCannotBeReadNeverMatches(t *testing.T) {
	subject := ruleSubject{Method: "POST", Path: "/checkout/42", Query: "amount=4200", Body: "paid"}
	cases := []struct {
		name string
		rule ResponseRule
	}{
		{"unknown field", ResponseRule{Field: "headers", Mode: ruleModeContains, Value: "x"}},
		{"unknown mode", ResponseRule{Field: ruleFieldPath, Mode: "startsWith", Value: "/checkout"}},
		{"no value to match", ResponseRule{Field: ruleFieldPath, Mode: ruleModeContains, Value: ""}},
		{"a regex that does not compile", ResponseRule{Field: ruleFieldPath, Mode: ruleModeRegex, Value: "("}},
		{"a header rule with no header name", ResponseRule{Field: ruleFieldHeader, Mode: ruleModeContains, Value: "sqlmap"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if ruleMatches(tc.rule, subject) {
				t.Fatal("an unreadable rule answered a capture the operator meant to leave alone")
			}
		})
	}
}

func TestTheFirstMatchingRuleWins(t *testing.T) {
	rules := []ResponseRule{
		{Field: ruleFieldPath, Mode: ruleModeContains, Value: "/admin", Status: 403, Body: "denied"},
		{Field: ruleFieldPath, Mode: ruleModeContains, Value: "/", Status: 200, Body: "ok"},
	}
	rule, matched := matchResponseRule(rules, ruleSubject{Path: "/admin/login"})
	if !matched || rule.Status != 403 {
		t.Fatalf("matched=%v status=%d, want the narrow rule first", matched, rule.Status)
	}
	if _, matched := matchResponseRule(rules, ruleSubject{Path: "/public"}); !matched {
		t.Fatal("the broad rule should still answer what the narrow one does not")
	}
	if _, matched := matchResponseRule(nil, ruleSubject{Path: "/public"}); matched {
		t.Fatal("no rules must mean no match, so the channel default answers")
	}
}

func TestDecodeResponseRulesIgnoresWhatItCannotRead(t *testing.T) {
	if rules := decodeResponseRules(nil); rules != nil {
		t.Fatalf("empty column gave %v, want nil", rules)
	}
	if rules := decodeResponseRules(json.RawMessage(`{"not":"an array"}`)); rules != nil {
		t.Fatalf("garbage gave %v, want nil", rules)
	}
	if rules := decodeResponseRules(json.RawMessage(`[]`)); len(rules) != 0 {
		t.Fatalf("empty array gave %v, want none", rules)
	}
	rules := decodeResponseRules(json.RawMessage(`[{"field":"path","mode":"equals","value":"/x"}]`))
	if len(rules) != 1 || rules[0].Value != "/x" {
		t.Fatalf("decoded %v, want one rule on /x", rules)
	}
}

func TestARuleSetIsRefusedWhenItCouldNotBeAnswered(t *testing.T) {
	cases := []struct {
		name string
		rule ResponseRule
	}{
		{"unknown field", ResponseRule{Field: "headers", Mode: ruleModeContains, Value: "x"}},
		{"unknown mode", ResponseRule{Field: ruleFieldPath, Mode: "startsWith", Value: "/x"}},
		{"no value", ResponseRule{Field: ruleFieldPath, Mode: ruleModeContains, Value: ""}},
		{"a regex that does not compile", ResponseRule{Field: ruleFieldPath, Mode: ruleModeRegex, Value: "("}},
		{"a status outside the range", ResponseRule{Field: ruleFieldPath, Mode: ruleModeContains, Value: "/x", Status: 700}},
		{"a header rule with no header name", ResponseRule{Field: ruleFieldHeader, Mode: ruleModeContains, Value: "sqlmap"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := validateRules([]ResponseRule{tc.rule}); err == nil {
				t.Fatal("a rule that cannot be answered as written was accepted")
			}
		})
	}
	if _, err := validateRules(nil); err != nil {
		t.Fatalf("no rules must be valid, got %v", err)
	}
	if _, err := validateRules([]ResponseRule{{Field: ruleFieldHeader, Name: "User-Agent", Mode: ruleModeRegex, Value: `(?i)sqlmap`, Status: 403, Type: "text/plain"}}); err != nil {
		t.Fatalf("a well-formed rule was refused: %v", err)
	}
	tooMany := make([]ResponseRule, maxResponseRules+1)
	for i := range tooMany {
		tooMany[i] = ResponseRule{Field: ruleFieldPath, Mode: ruleModeContains, Value: "/x"}
	}
	if _, err := validateRules(tooMany); err == nil {
		t.Fatal("more rules than the cap were accepted")
	}
}

// A 3xx rule answers like any other, and it is the Location header that makes
// the redirect a redirect, so the rule carries one and the reply sends it.
func TestARedirectRuleAnswersWithItsLocation(t *testing.T) {
	rules, err := validateRules([]ResponseRule{{
		Field: ruleFieldPath, Mode: ruleModeEquals, Value: "/go",
		Status: 302, Type: "text/plain", Location: "https://example.com/next",
	}})
	if err != nil {
		t.Fatalf("a redirect rule with a location was refused: %v", err)
	}
	if rules[0].Location != "https://example.com/next" {
		t.Fatalf("location = %q, want it kept", rules[0].Location)
	}

	reply, matched := captureResponseSnapshotFromRule(rules[0], true)
	if !matched {
		t.Fatal("a matched rule reported no match")
	}
	if reply.StatusCode != 302 {
		t.Fatalf("status = %d, want 302", reply.StatusCode)
	}
	var location string
	for _, header := range reply.Headers {
		if strings.EqualFold(header.Name, "Location") {
			location = header.Value
		}
	}
	if location != "https://example.com/next" {
		t.Fatalf("Location header = %q, want the rule's location", location)
	}

	// A rule that is not a redirect has nowhere to send the client, so a
	// location left in the form is dropped rather than stored and ignored.
	plain, err := validateRules([]ResponseRule{{
		Field: ruleFieldPath, Mode: ruleModeEquals, Value: "/go",
		Status: 200, Type: "text/plain", Location: "https://example.com/next",
	}})
	if err != nil {
		t.Fatalf("a 200 rule with a location was refused: %v", err)
	}
	if plain[0].Location != "" {
		t.Fatalf("a 200 rule kept location %q", plain[0].Location)
	}
	if reply, _ := captureResponseSnapshotFromRule(plain[0], true); len(reply.Headers) != 1 {
		t.Fatalf("a 200 rule sent %d headers, want the content type alone", len(reply.Headers))
	}
}

// A redirect with nowhere to go is a broken answer, so it is refused at save
// time rather than saved and served empty.
func TestARedirectRuleIsRefusedWithoutALocation(t *testing.T) {
	_, err := validateRules([]ResponseRule{{
		Field: ruleFieldPath, Mode: ruleModeEquals, Value: "/go", Status: 301, Type: "text/plain",
	}})
	if err == nil {
		t.Fatal("a 3xx rule with no location was accepted")
	}
	if _, err := validateRules([]ResponseRule{{
		Field: ruleFieldPath, Mode: ruleModeEquals, Value: "/go", Status: 302,
		Type: "text/plain", Location: "next",
	}}); err == nil {
		t.Fatal("a relative location was accepted")
	}
	if _, err := validateRules([]ResponseRule{{
		Field: ruleFieldPath, Mode: ruleModeEquals, Value: "/go", Status: 302,
		Type: "text/plain", Location: "/at/chan-long",
	}}); err == nil {
		t.Fatal("a redirect to the same webhook was accepted")
	}
}

func TestAWaitIsRefusedWhenItIsOutOfBounds(t *testing.T) {
	for _, tc := range []struct {
		name          string
		delay, jitter int
	}{
		{"a negative delay", -1, 0},
		{"a negative jitter", 0, -1},
		{"a delay longer than the cap", maxResponseDelayMS + 1, 0},
		{"jitter longer than the cap", 0, maxResponseDelayMS + 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := validateResponseTiming(tc.delay, tc.jitter); err == nil {
				t.Fatal("a wait out of bounds was accepted")
			}
		})
	}
	if err := validateResponseTiming(0, 0); err != nil {
		t.Fatalf("no wait must be valid, got %v", err)
	}
	if err := validateResponseTiming(maxResponseDelayMS, maxResponseDelayMS); err != nil {
		t.Fatalf("a wait at the cap was refused: %v", err)
	}
}

func TestHoldCaptureResponseWaitsWithinItsBounds(t *testing.T) {
	start := time.Now()
	holdCaptureResponse(captureResponseSnapshot{})
	if elapsed := time.Since(start); elapsed > 20*time.Millisecond {
		t.Fatalf("no delay and no jitter waited %v", elapsed)
	}

	start = time.Now()
	holdCaptureResponse(captureResponseSnapshot{DelayMS: 40, JitterMS: 20})
	elapsed := time.Since(start)
	if elapsed < 40*time.Millisecond {
		t.Fatalf("a 40ms delay with 20ms jitter waited only %v", elapsed)
	}
	if elapsed > 400*time.Millisecond {
		t.Fatalf("a 40ms delay with 20ms jitter waited %v, far past its bound", elapsed)
	}

	start = time.Now()
	holdCaptureResponse(captureResponseSnapshot{JitterMS: 10})
	if elapsed := time.Since(start); elapsed > 200*time.Millisecond {
		t.Fatalf("jitter alone waited %v, far past its bound", elapsed)
	}
}
