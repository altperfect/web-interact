package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// A rule is a small conditional reply: when the capture looks like this, answer
// with that. The vocabulary is deliberately tiny, because a rule the operator
// cannot predict is worse than no rule at all.
const (
	ruleFieldMethod = "method"
	ruleFieldPath   = "path"
	ruleFieldQuery  = "query"
	ruleFieldBody   = "body"
	ruleFieldHeader = "header"

	ruleModeContains = "contains"
	ruleModeEquals   = "equals"
	ruleModeRegex    = "regex"

	maxResponseRules   = 20
	maxResponseDelayMS = 30_000
)

var (
	errRuleField     = errors.New("rule match field must be method, path, query or body")
	errRuleMode      = errors.New("rule match mode must be contains, equals or regex")
	errRuleValue     = errors.New("rule match value is required")
	errRuleRegex     = errors.New("rule match value is not a valid regular expression")
	errRuleStatus    = errors.New("rule status code must be between 100 and 599")
	errRuleName      = errors.New("a rule that matches a header needs the header name")
	errRuleTiming    = errors.New("delay and jitter must be between 0 and 30000 milliseconds")
	errRuleTooMany   = fmt.Errorf("at most %d rules are allowed", maxResponseRules)
	errRuleHeaderSet = errors.New("rule content type is invalid")
)

// ruleSubject is the part of a capture a rule is matched against. It is built
// once per capture so matching never reaches back into the request.
type ruleSubject struct {
	Method  string
	Path    string
	Query   string
	Body    string
	Headers http.Header
}

func decodeResponseRules(raw json.RawMessage) []ResponseRule {
	if len(raw) == 0 {
		return nil
	}
	var rules []ResponseRule
	if err := json.Unmarshal(raw, &rules); err != nil {
		return nil
	}
	return rules
}

func ruleFieldValue(rule ResponseRule, subject ruleSubject) (string, bool) {
	switch rule.Field {
	case ruleFieldMethod:
		return subject.Method, true
	case ruleFieldPath:
		return subject.Path, true
	case ruleFieldQuery:
		return subject.Query, true
	case ruleFieldBody:
		return subject.Body, true
	case ruleFieldHeader:
		if rule.Name == "" {
			return "", false
		}
		return subject.Headers.Get(rule.Name), true
	default:
		return "", false
	}
}

// ruleMatches reports whether one rule answers this capture. A rule that cannot
// be understood never matches: an unreadable rule must not silently answer a
// request the operator meant to leave alone.
func ruleMatches(rule ResponseRule, subject ruleSubject) bool {
	value, ok := ruleFieldValue(rule, subject)
	if !ok || rule.Value == "" {
		return false
	}
	switch rule.Mode {
	case ruleModeContains:
		return strings.Contains(strings.ToLower(value), strings.ToLower(rule.Value))
	case ruleModeEquals:
		return strings.EqualFold(value, rule.Value)
	case ruleModeRegex:
		pattern, err := regexp.Compile(rule.Value)
		if err != nil {
			return false
		}
		return pattern.MatchString(value)
	default:
		return false
	}
}

// matchResponseRule returns the first rule that answers this capture. Order is
// the operator's, so a narrow rule written above a broad one wins.
func matchResponseRule(rules []ResponseRule, subject ruleSubject) (ResponseRule, bool) {
	for _, rule := range rules {
		if ruleMatches(rule, subject) {
			return rule, true
		}
	}
	return ResponseRule{}, false
}

// holdCaptureResponse waits the rule's delay plus a random slice of its jitter
// before the reply is written. The wait is the point of the setting: a caller
// that retries or gives up should meet the timing it was written against.
func holdCaptureResponse(response captureResponseSnapshot) {
	wait := response.DelayMS
	if response.JitterMS > 0 {
		wait += rand.IntN(response.JitterMS + 1)
	}
	if wait > 0 {
		time.Sleep(time.Duration(wait) * time.Millisecond)
	}
}

// What a rule must satisfy to be answerable, field by field and mode by mode.
// A table rather than a switch keeps the requirements next to the word they
// describe, which is where a reader looks for them.
func noRuleRequirement(ResponseRule) error { return nil }

var ruleFieldRequirements = map[string]func(ResponseRule) error{
	ruleFieldMethod: noRuleRequirement,
	ruleFieldPath:   noRuleRequirement,
	ruleFieldQuery:  noRuleRequirement,
	ruleFieldBody:   noRuleRequirement,
	ruleFieldHeader: func(rule ResponseRule) error {
		if rule.Name == "" {
			return errRuleName
		}
		return nil
	},
}

var ruleModeRequirements = map[string]func(ResponseRule) error{
	ruleModeContains: noRuleRequirement,
	ruleModeEquals:   noRuleRequirement,
	ruleModeRegex: func(rule ResponseRule) error {
		if _, err := regexp.Compile(rule.Value); err != nil {
			return errRuleRegex
		}
		return nil
	},
}

// validateRuleMatch refuses a rule whose match side could never be read.
func validateRuleMatch(rule ResponseRule) error {
	fieldCheck, known := ruleFieldRequirements[rule.Field]
	if !known {
		return errRuleField
	}
	modeCheck, known := ruleModeRequirements[rule.Mode]
	if !known {
		return errRuleMode
	}
	if rule.Value == "" {
		return errRuleValue
	}
	if err := fieldCheck(rule); err != nil {
		return err
	}
	return modeCheck(rule)
}

// normalizeRuleAnswer holds a rule's reply to the same contract as the default
// reply: a status in range, a header-safe content type, and a Location that
// only a 3xx keeps.
func (a *App) normalizeRuleAnswer(r *http.Request, slug string, rule ResponseRule) (ResponseRule, error) {
	status := normalizeResponseStatusCode(rule.Status)
	if !validResponseStatusCode(status) {
		return rule, errRuleStatus
	}
	if !validHeaderValue(normalizeResponseContentType(rule.Type)) {
		return rule, errRuleHeaderSet
	}
	location, err := a.normalizeResponseLocation(r, slug, status, rule.Location)
	if err != nil {
		return rule, err
	}
	rule.Status = status
	rule.Location = location
	return rule, nil
}

// validateResponseRules refuses a rule set that could not be answered as
// written, so a saved rule always means what it says. It returns the rules the
// way they will be stored.
func (a *App) validateResponseRules(r *http.Request, slug string, rules []ResponseRule) ([]ResponseRule, error) {
	if len(rules) > maxResponseRules {
		return nil, errRuleTooMany
	}
	out := make([]ResponseRule, len(rules))
	for i, rule := range rules {
		if err := validateRuleMatch(rule); err != nil {
			return nil, err
		}
		normalized, err := a.normalizeRuleAnswer(r, slug, rule)
		if err != nil {
			return nil, err
		}
		out[i] = normalized
	}
	return out, nil
}

// validateResponseTiming refuses a wait a caller could not be expected to sit
// through, so a saved delay always means what the operator wrote.
func validateResponseTiming(delayMS, jitterMS int) error {
	if delayMS < 0 || delayMS > maxResponseDelayMS || jitterMS < 0 || jitterMS > maxResponseDelayMS {
		return errRuleTiming
	}
	return nil
}
