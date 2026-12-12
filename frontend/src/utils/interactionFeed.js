// Whether a webhook summary grew since the previous poll.
//
// HTTP captures and DNS queries are one interaction stream, so the server
// hands back a combined count and the newest timestamp of either protocol;
// comparing those two fields is enough and never looks at page state.

// Which interaction a console should open: the one a link names, else the
// newest of either protocol. HTTP rows come first because they are ordered by
// arrival, and a DNS row is only newest when the webhook has no HTTP traffic.
export function pickInitialInteraction({ requests, dnsQueries, preferredId }) {
  const all = [...(requests || []), ...(dnsQueries || [])]
  const match = preferredId ? all.find((item) => item.id === preferredId) || null : null
  return { match, newest: (requests || [])[0] || (dnsQueries || [])[0] || null }
}

export function hasNewInteraction(previous, next) {
  if (!previous || !next) return false
  if ((next.requestCount || 0) > (previous.requestCount || 0)) return true
  if (!next.lastRequestAt) return false
  if (!previous.lastRequestAt) return true
  return new Date(next.lastRequestAt).getTime() > new Date(previous.lastRequestAt).getTime()
}
