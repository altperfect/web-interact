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
//
// The chain an event continues: the last one seen from its own address while
// that is still warm, otherwise the lookup that just announced it, which came
// from the resolver rather than from the caller. Null starts a new chain.
function continuingChain(item, at, state) {
  const open = state.openByAddress.get(item.remoteIp || '')
  if (open && at - open.at <= state.windowMs) return open
  if (state.announced && at - state.announced.at <= state.lookupWindowMs) return state.announced
  return null
}

export function buildChains(interactions, options = {}) {
  const state = {
    windowMs: options.windowMs ?? CHAIN_WINDOW_MS,
    lookupWindowMs: options.lookupWindowMs ?? LOOKUP_WINDOW_MS,
    openByAddress: new Map(),
    announced: null
  }
  const chains = []

  for (const { item, at } of byTime(interactions)) {
    const address = item.remoteIp || ''
    if (!address) continue

    let chain = continuingChain(item, at, state)
    if (chain) {
      chain.events.push(item)
      chain.at = at
    } else {
      chain = { events: [item], at }
      chains.push(chain)
    }
    state.openByAddress.set(address, chain)
    state.announced = item.protocol === 'dns' ? chain : null
  }

  // A chain of one is just a row. Only real sequences earn the thread.
  return chains.map((chain) => chain.events).filter((events) => events.length > 1)
}

// Whether this webhook shows interaction chains. Chains are a reading aid, not
// data, so a webhook opts in once and the choice is remembered per webhook;
// until it does, the rail and the detail pane stay as they were.
export function interactionChainsEnabled(prefs, slug) {
  return prefs?.[slug] === true
}

// The chain the given event belongs to, oldest first, or an empty list when it
// stands alone.
export function chainFor(interactions, id, options = {}) {
  if (!id) return []
  const chain = buildChains(interactions, options).find((group) => group.some((item) => item.id === id))
  return chain || []
}

// The chains the rail draws a thread for, as the ids of the rows each one
// holds. The rail draws one line per chain from the rows' own geometry, so a
// chain never has to be reassembled from per-row pieces: the pieces were what
// made a line look cut wherever a row's height or the gap between rows changed.
export function chainRuns(interactions, options = {}) {
  return buildChains(interactions, options).map((chain) => chain.map((item) => item.id))
}
