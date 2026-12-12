// Whether a webhook summary grew since the previous poll.
//
// HTTP captures and DNS queries are one interaction stream, so the server
// hands back a combined count and the newest timestamp of either protocol;
// comparing those two fields is enough and never looks at page state.

export function hasNewInteraction(previous, next) {
  if (!previous || !next) return false
  if ((next.requestCount || 0) > (previous.requestCount || 0)) return true
  if (!next.lastRequestAt) return false
  if (!previous.lastRequestAt) return true
  return new Date(next.lastRequestAt).getTime() > new Date(previous.lastRequestAt).getTime()
}
