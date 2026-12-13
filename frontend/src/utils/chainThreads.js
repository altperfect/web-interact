// The rail draws one line per chain. Where two chains sit next to each other,
// each line used to stop at its own row: two tapers fading to nothing on either
// side of the gap between them, which reads as a hole. A visit followed by a
// visit is not a break in the story of the column, so the lines reach half the
// way into the gap and their tapers meet: the column reads as one thread with a
// pinch where one visit ends, instead of a row of dashes.

export function threadSegments(rows, chains) {
  const position = new Map(rows.map((row, at) => [row.id, at]))
  const segments = []
  for (const ids of chains) {
    const seats = ids.map((id) => position.get(id)).filter((at) => at !== undefined)
    if (seats.length < 2) continue
    const first = Math.min(...seats)
    const last = Math.max(...seats)
    const top = rows[first].top - reach(rows[first].top, rows[first - 1]?.bottom)
    const bottom = rows[last].bottom + reach(rows[last + 1]?.top, rows[last].bottom)
    segments.push({ key: rows[first].id, top, height: bottom - top })
  }
  return segments
}

// As far as the neighbouring row, and nothing where there is no neighbour: at
// the ends of the list a line ends where its row ends. Reaching the neighbour
// rather than half way means two tapers cross instead of meeting at a point,
// so the column dips a little at a boundary and never opens a hairline gap.
function reach(near, far) {
  if (near === undefined || far === undefined) return 0
  return Math.max(0, Math.abs(near - far))
}
