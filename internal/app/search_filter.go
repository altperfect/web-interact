package app

import (
	"slices"
	"strings"
)

// The search box is one needle, and an operator who wants to narrow it says
// which part of an interaction they mean: a User-Agent, a body, an address, a
// record type. Everything without a prefix is the free text it always was.
const (
	searchFieldAny  = ""
	searchFieldUA   = "ua"
	searchFieldBody = "body"
	searchFieldIP   = "ip"
	searchFieldType = "type"
)

// searchFields is the vocabulary the console's guide documents, in the order it
// lists it. A prefix outside this list is not a filter, it is text.
var searchFields = []string{searchFieldUA, searchFieldBody, searchFieldIP, searchFieldType}

type searchFilter struct {
	Field string
	Text  string
}

// parseSearchFilter reads one needle into the field it names and the text to
// find. A prefix with nothing after it stays text: an operator who types "ua:"
// is searching for that string, not asking for every capture that has a
// User-Agent.
func parseSearchFilter(raw string) searchFilter {
	trimmed := strings.TrimSpace(raw)
	prefix, rest, found := strings.Cut(trimmed, ":")
	if !found {
		return searchFilter{Text: trimmed}
	}
	field := strings.ToLower(strings.TrimSpace(prefix))
	if !slices.Contains(searchFields, field) || strings.TrimSpace(rest) == "" {
		return searchFilter{Text: trimmed}
	}
	return searchFilter{Field: field, Text: strings.TrimSpace(rest)}
}
