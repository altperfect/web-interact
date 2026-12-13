// Usage copy for the cards that explain themselves. Both response panes share
// one shape: what the pane answers, then one entry per control, written as the
// answer to the question the control raises. The search box shares that shape
// without the prose, because the filters are the whole story there.
//
// Every guide must fit its card without scrolling, so each line stays short on
// purpose.

const httpGuide = {
  title: 'Answering requests over HTTP',
  intro:
    'The request is recorded first, then this reply is sent. A client that receives it has already been logged.',
  entries: [
    {
      term: 'Rules',
      text: 'A capture that matches a rule gets that rule\'s status, type and body. The first match wins; everything else gets the reply below.'
    },
    {
      term: 'Status code',
      text: 'The status line the client reads. 200 accepts, 302 sends it elsewhere, and 4xx or 5xx refuses.'
    },
    {
      term: 'Content-Type',
      text: 'The media type sent with the body. It must match what the body contains.'
    },
    {
      term: 'Response headers',
      text: 'Headers sent with the reply. A header you add replaces the default of the same name.'
    },
    {
      term: 'Response body',
      text: 'The bytes sent back after the request is recorded. An empty body is valid.'
    },
    {
      term: 'Delay before reply',
      text: 'How long the client waits for this reply. The request is recorded first, so a wait never costs you the capture.'
    },
    {
      term: 'Jitter',
      text: 'A random extra wait, up to this much, added on top of the delay so a retry does not meet the same timing twice.'
    }
  ]
}

const dnsGuide = {
  title: 'Answering names over DNS',
  intro:
    'A rule answers one name and one record type. A name without a rule still reaches the capture address, so the query is recorded either way.',
  entries: [
    {
      term: 'Name',
      text: 'Written relative to the channel. An asterisk (*) covers every name without an exact rule.'
    },
    {
      term: 'Type',
      text: 'A and AAAA carry addresses, CNAME and NS carry host names, TXT carries text.'
    },
    {
      term: 'TTL',
      text: 'Seconds a resolver may cache the answer. Short TTLs see changes sooner. Default 60, ceiling one day.'
    },
    {
      term: 'Strategy',
      text: 'All values sends the list in one reply. Round-robin sends one value per query, in turn. Rebind answers the capture address first, then walks the values below on each later query, so a client that keeps asking lands on them. Address types only.'
    },
    {
      term: 'Values',
      text: 'One value per line, in the order they are used. For rebind these are the addresses the name moves to; the capture address answers first and does not go here.'
    }
  ]
}

// The search box takes one needle, and a prefix says which part of an
// interaction to read. A word without one still searches everything, which is
// why it needs no prefix to learn.
export const searchPrefixes = ['ua:', 'body:', 'ip:', 'type:']

const searchGuide = {
  entries: [
    {
      term: 'ua:<text>',
      text: 'The User-Agent, matched case-insensitively.'
    },
    {
      term: 'body:<text>',
      text: 'The stored request body only.'
    },
    {
      term: 'ip:<address>',
      text: 'One client, or a prefix such as 203.0.113. for a whole network.'
    },
    {
      term: 'type:<record>',
      text: 'DNS record type: A, AAAA, CNAME, TXT, NS.'
    },
    {
      term: '<word>',
      text: 'Anything else searches every field at once: id, method, path, query, body, headers, note, webhook name, DNS names, and the caller\'s network. A provider\'s name finds every request that arrived from it.'
    }
  ]
}

export function responseGuide(pane) {
  return pane === 'dns' ? dnsGuide : httpGuide
}

export function usageGuideForSearch() {
  return searchGuide
}

// A chip narrows what is already typed instead of replacing it, so an operator
// who typed a word and then chose a field does not lose the word.
export function stripSearchPrefix(query) {
  const trimmed = query.trim()
  const lower = trimmed.toLowerCase()
  for (const prefix of searchPrefixes) {
    if (lower.startsWith(prefix)) {
      return trimmed.slice(prefix.length).trim()
    }
  }
  return trimmed
}
