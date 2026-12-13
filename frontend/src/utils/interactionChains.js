// One interaction is rarely one row. A lookup names the host that is about to
// call back, so the DNS queries and the HTTP request that follows them are one
// story told in three events. The console shows that story as a chain.
//
// A chain is the events from one client address that arrive without a gap
// wider than the window. Time is measured from the previous event rather than
// from the first, so a slow drip still reads as one chain.
//
// The lookup and the call never share an address: the browser asks its resolver,
// so the query arrives from the resolver's address and the call from the
// caller's. Addresses alone therefore split one visit into two chains. The
// lookup did announce the host that called back, so its chain stays open for
// the call for a short while and the call joins it without an address match.

export const CHAIN_WINDOW_MS = 120_000

// How long after a lookup the call it announced may still arrive.
export const LOOKUP_WINDOW_MS = 10_000

function timeOf(item) {
  const at = Date.parse(item?.createdAt)
  return Number.isNaN(at) ? null : at
}

// Oldest first, so a chain reads in the order it happened. Events without a
// timestamp have no place in a sequence and are left out.
function byTime(interactions) {
  return (interactions || [])
    .map((item) => ({ item, at: timeOf(item) }))
    .filter((entry) => entry.at !== null)
    .sort((a, b) => a.at - b.at)
}

// An event with no address cannot be attributed to a caller, so it never joins
// a chain: guessing would draw a thread between two strangers.
export function buildChains(interactions, options = {}) {
  const windowMs = options.windowMs ?? CHAIN_WINDOW_MS
  const lookupWindowMs = options.lookupWindowMs ?? LOOKUP_WINDOW_MS
  const openByAddress = new Map()
  let announced = null
  const chains = []

  for (const { item, at } of byTime(interactions)) {
    const address = item.remoteIp || ''
    if (!address) continue

    let open = openByAddress.get(address)
    if (open && at - open.at > windowMs) open = null

    // No traffic from this address lately: the call may still belong to the
    // lookup that announced it, which came from the resolver instead.
    if (!open && announced && at - announced.at <= lookupWindowMs) open = announced

    if (open) {
      open.chain.push(item)
      open.at = at
    } else {
      open = { chain: [item], at }
      chains.push(open.chain)
    }
    openByAddress.set(address, open)
    announced = item.protocol === 'dns' ? open : null
  }

  // A chain of one is just a row. Only real sequences earn the thread.
  return chains.filter((chain) => chain.length > 1)
}

// The chain the given event belongs to, oldest first, or an empty list when it
// stands alone.
export function chainFor(interactions, id, options = {}) {
  if (!id) return []
  const chain = buildChains(interactions, options).find((group) => group.some((item) => item.id === id))
  return chain || []
}

// Where each chained row sits in its chain, keyed by id. The ends are named by
// time rather than by screen position: the rail stacks newest first, so the row
// that draws the top of the thread is the chain's newest event, not its first.
export function chainIndex(interactions, options = {}) {
  const marks = new Map()
  for (const chain of buildChains(interactions, options)) {
    chain.forEach((item, position) => {
      marks.set(item.id, {
        size: chain.length,
        oldest: position === 0,
        newest: position === chain.length - 1
      })
    })
  }
  return marks
}

// The address of the client that caused the chain. A chain may open with a
// lookup, and a lookup arrives from the caller's resolver, so the first event is
// not always the caller: take the first call, and fall back when there is none.
export function callerAddress(chain) {
  const events = chain || []
  const call = events.find((item) => item.protocol !== 'dns')
  return (call || events[0] || {}).remoteIp || ''
}
