import { ref, type Ref } from 'vue'

// Checkbox selection over a list of rows, with Gmail-style shift+click ranges:
// click one row's checkbox, then shift+click another, and every row between
// the two takes the state the first click left the anchor in (selected or
// not). The anchor then moves to the row just clicked, so ranges chain.
//
// The list is whatever `keys()` returns at click time, in display order. If
// the anchor is no longer in it (new page, new query, row dropped), a
// shift+click is a plain toggle and becomes the new anchor.
//
// Shared by every message list with row checkboxes (the Library today); keep
// it free of page specifics so other lists can reuse it as is.
export function useRangeSelection(selected: Ref<Set<string>>, keys: () => readonly string[]) {
  const anchor = ref<string | null>(null)

  // Toggle one row. Pass the click (or key) event so shift extends a range.
  function toggle(key: string, ev?: { shiftKey?: boolean }) {
    const s = selected.value
    const list = keys()
    const from = anchor.value === null ? -1 : list.indexOf(anchor.value)
    const to = list.indexOf(key)
    if (ev?.shiftKey && from >= 0 && to >= 0 && from !== to) {
      const on = s.has(anchor.value!)
      const [lo, hi] = from < to ? [from, to] : [to, from]
      for (let i = lo; i <= hi; i++) {
        if (on) s.add(list[i])
        else s.delete(list[i])
      }
    } else if (s.has(key)) {
      s.delete(key)
    } else {
      s.add(key)
    }
    anchor.value = key
  }

  // A shift+mousedown would otherwise extend the page's text selection over
  // every row in the range. Bind to the checkbox cell's mousedown.
  function preventShiftTextSelect(ev: MouseEvent) {
    if (ev.shiftKey) ev.preventDefault()
  }

  function resetAnchor() {
    anchor.value = null
  }

  return { anchor, toggle, preventShiftTextSelect, resetAnchor }
}
