package app

import (
	"errors"
	"fmt"
	"net"
	"sort"
	"strings"
)

// DNSResponse is one configured answer for a name under a channel. A channel
// is the webhook slug: the label directly below the delegation zone, so the
// pair (webhook, name) is what someone creates by registering the webhook.
type DNSResponse struct {
	Name     string   `json:"name"`
	QType    string   `json:"type"`
	TTL      int      `json:"ttl"`
	Values   []string `json:"values"`
	Strategy string   `json:"strategy"`
}

const (
	maxDNSResponses = 20
	maxDNSValues    = 8
	dnsNameMaxLen   = 63
	dnsTTLMax       = 86400
	dnsTTLDefault   = 60
)

// The answering engine in dnsoob supports exactly these types, and this table
// carries the rule each type's values must satisfy. Membership and validation
// come from one place, so a type cannot become answerable without being
// checked, and an unsupported one cannot pass through unexamined.
var dnsResponseTypes = map[string]func(string) error{
	"A":     ipv4Problem,
	"AAAA":  ipv6Problem,
	"CNAME": hostnameProblem,
	"NS":    hostnameProblem,
	"TXT":   txtProblem,
}

var dnsResponseStrategies = map[string]bool{
	"all":         true,
	"round-robin": true,
	"rebind":      true,
}

// dnsResponseTypeList names the answerable types for the operator, in a stable
// order, so the message cannot drift from the table above.
func dnsResponseTypeList() string {
	names := make([]string, 0, len(dnsResponseTypes))
	for qtype := range dnsResponseTypes {
		names = append(names, qtype)
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}

// normalizeDNSResponses validates a submitted rule set and returns it in the
// shape the resolver expects: lowercase names, uppercase types, trimmed values
// without duplicates, and a strategy that is always explicit.
func normalizeDNSResponses(in []DNSResponse) ([]DNSResponse, error) {
	if len(in) > maxDNSResponses {
		return nil, fmt.Errorf("at most %d responses are allowed", maxDNSResponses)
	}
	out := make([]DNSResponse, 0, len(in))
	seen := map[string]bool{}
	for _, raw := range in {
		rule, err := normalizeDNSResponse(raw)
		if err != nil {
			return nil, err
		}
		key := rule.Name + " " + rule.QType
		if seen[key] {
			return nil, fmt.Errorf("two responses answer %s %s", rule.Name, rule.QType)
		}
		seen[key] = true
		out = append(out, rule)
	}
	return out, nil
}

func normalizeDNSResponse(raw DNSResponse) (DNSResponse, error) {
	rule := DNSResponse{}
	name, err := normalizeDNSResponseName(raw.Name)
	if err != nil {
		return rule, err
	}
	rule.Name = name

	qtype, err := normalizeDNSResponseType(raw.QType)
	if err != nil {
		return rule, err
	}
	rule.QType = qtype

	ttl, err := normalizeDNSResponseTTL(raw.TTL)
	if err != nil {
		return rule, err
	}
	rule.TTL = ttl

	strategy, err := normalizeDNSResponseStrategy(raw.Strategy, qtype)
	if err != nil {
		return rule, err
	}
	rule.Strategy = strategy

	values, err := normalizeDNSResponseValues(qtype, raw.Values)
	if err != nil {
		return rule, err
	}
	rule.Values = values
	return rule, nil
}

func normalizeDNSResponseType(raw string) (string, error) {
	qtype := strings.ToUpper(strings.TrimSpace(raw))
	if qtype == "" {
		return "", errors.New("a response needs a record type")
	}
	if _, ok := dnsResponseTypes[qtype]; !ok {
		return "", fmt.Errorf("%s records are not answerable; use %s", qtype, dnsResponseTypeList())
	}
	return qtype, nil
}

func normalizeDNSResponseTTL(raw int) (int, error) {
	if raw == 0 {
		return dnsTTLDefault, nil
	}
	if raw < 0 || raw > dnsTTLMax {
		return 0, fmt.Errorf("ttl must be between 1 and %d seconds", dnsTTLMax)
	}
	return raw, nil
}

func normalizeDNSResponseStrategy(raw, qtype string) (string, error) {
	strategy := strings.ToLower(strings.TrimSpace(raw))
	if strategy == "" {
		return "all", nil
	}
	if !dnsResponseStrategies[strategy] {
		return "", fmt.Errorf("unknown strategy %q", raw)
	}
	if strategy == "rebind" && qtype != "A" && qtype != "AAAA" {
		return "", errors.New("rebinding only makes sense for A and AAAA records")
	}
	return strategy, nil
}

// normalizeDNSResponseName accepts the label between the payload and the
// channel ("abc" in abc.<channel>.<zone>), a dotted path below it
// ("a.b"), or "*" for every name under the channel.
func normalizeDNSResponseName(name string) (string, error) {
	name = strings.ToLower(strings.Trim(strings.TrimSpace(name), "."))
	if name == "" || name == "*" {
		return "*", nil
	}
	if strings.Contains(name, "*") {
		return "", errors.New(`a wildcard must be the whole name, as in "*"`)
	}
	if len(name) > dnsNameMaxLen {
		return "", fmt.Errorf("the name must be at most %d characters", dnsNameMaxLen)
	}
	if err := checkResponseNameLabels(name); err != nil {
		return "", err
	}
	return name, nil
}

func checkResponseNameLabels(name string) error {
	for _, label := range strings.Split(name, ".") {
		if label == "" {
			return errors.New("the name has an empty label")
		}
		if len(label) > dnsNameMaxLen {
			return fmt.Errorf("each label must be at most %d characters", dnsNameMaxLen)
		}
		if err := checkResponseNameChars(label); err != nil {
			return err
		}
	}
	return nil
}

func checkResponseNameChars(label string) error {
	for _, c := range label {
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_' {
			continue
		}
		return fmt.Errorf("the name contains %q; use letters, digits, - and _", c)
	}
	return nil
}

func normalizeDNSResponseValues(qtype string, raw []string) ([]string, error) {
	values := make([]string, 0, len(raw))
	seen := map[string]bool{}
	for _, v := range raw {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if err := validateDNSResponseValue(qtype, v); err != nil {
			return nil, err
		}
		if seen[v] {
			continue
		}
		seen[v] = true
		values = append(values, v)
	}
	if len(values) == 0 {
		return nil, errors.New("a response needs at least one value")
	}
	if len(values) > maxDNSValues {
		return nil, fmt.Errorf("at most %d values per response", maxDNSValues)
	}
	return values, nil
}

func validateDNSResponseValue(qtype string, v string) error {
	check, ok := dnsResponseTypes[qtype]
	if !ok {
		return fmt.Errorf("%s records are not answerable", qtype)
	}
	return check(v)
}

func ipv4Problem(v string) error {
	if ip := net.ParseIP(v); ip == nil || ip.To4() == nil {
		return fmt.Errorf("%q is not an IPv4 address", v)
	}
	return nil
}

func ipv6Problem(v string) error {
	if ip := net.ParseIP(v); ip == nil || ip.To4() != nil {
		return fmt.Errorf("%q is not an IPv6 address", v)
	}
	return nil
}

func hostnameProblem(v string) error {
	if !validDNSHostname(v) {
		return fmt.Errorf("%q is not a host name", v)
	}
	return nil
}

func txtProblem(v string) error {
	if len(v) > 255 {
		return errors.New("a TXT value must be at most 255 characters")
	}
	return nil
}

// validDNSHostname is deliberately stricter than net.IsDomainName: these
// values end up as the target of a record, and a stray space or slash there
// produces a malformed reply rather than an obviously wrong one.
func validDNSHostname(h string) bool {
	h = strings.TrimSuffix(h, ".")
	if h == "" || len(h) > 253 {
		return false
	}
	labels := strings.Split(h, ".")
	if len(labels) < 2 {
		return false
	}
	for _, label := range labels {
		if !validHostLabel(label) {
			return false
		}
	}
	return true
}

func validHostLabel(label string) bool {
	if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
		return false
	}
	for _, c := range label {
		if !hostnameRune(c) {
			return false
		}
	}
	return true
}

func hostnameRune(c rune) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-'
}
