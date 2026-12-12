// Whether a webhook summary grew since the previous poll.
//
// HTTP captures and DNS queries are one interaction stream, so the server
// hands back a combined count and the newest timestamp of either protocol;
// comparing those two fields is enough and never looks at page state.

// Which interaction a console should open: the one a link names, else the
// newest of either protocol. Ordering by time is what lets a fresh DNS query
// take over a console that already holds HTTP traffic.
export function pickInitialInteraction({ requests, dnsQueries, preferredId }) {
  const all = [...(requests || []), ...(dnsQueries || [])]
  const match = preferredId ? all.find((item) => item.id === preferredId) || null : null
  return { match, newest: newestOf(all) }
}

function newestOf(interactions) {
  let newest = null
  for (const item of interactions) {
    if (!item || !item.createdAt) continue
    if (!newest || new Date(item.createdAt).getTime() > new Date(newest.createdAt).getTime()) {
      newest = item
    }
  }
  return newest || interactions[0] || null
}

// How many interactions arrived after the one the console last saw.
export function countNewInteractions(interactions, seenCreatedAt) {
  if (!seenCreatedAt) return 0
  const seen = new Date(seenCreatedAt).getTime()
  return (interactions || []).filter((item) => item && item.createdAt && new Date(item.createdAt).getTime() > seen).length
}

export function hasNewInteraction(previous, next) {
  if (!previous || !next) return false
  if ((next.requestCount || 0) > (previous.requestCount || 0)) return true
  if (!next.lastRequestAt) return false
  if (!previous.lastRequestAt) return true
  return new Date(next.lastRequestAt).getTime() > new Date(previous.lastRequestAt).getTime()
}
