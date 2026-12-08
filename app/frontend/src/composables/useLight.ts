import { nextTick, onUnmounted, watch } from 'vue'

// Lights up what was searched for in the text that's open, without touching it.
// Where the browser can't, it doesn't.

const latin = /[A-Za-z0-9\u00C0-\u024F]/

// spots finds words in a text, the way Go does: English ones where they start.
export function spots(text: string, words: string[]): [number, number][] {
  const low = text.toLowerCase()
  if (low.length !== text.length) return []
  const out: [number, number][] = []
  for (const word of words) {
    if (!word) continue
    for (let i = low.indexOf(word); i >= 0; i = low.indexOf(word, i + word.length)) {
      if (i === 0 || !latin.test(word[0]!) || !latin.test(low[i - 1]!)) out.push([i, i + word.length])
    }
  }
  return out
}

function light(root: Element | null, words: string[]): Range[] {
  if (!('highlights' in CSS)) return []
  CSS.highlights.delete('found')
  if (!root || !words.length) return []
  const ranges: Range[] = []
  const walk = document.createTreeWalker(root, NodeFilter.SHOW_TEXT)
  for (let node = walk.nextNode(); node; node = walk.nextNode()) {
    for (const [from, to] of spots(node.nodeValue ?? '', words)) {
      const r = document.createRange()
      r.setStart(node, from)
      r.setEnd(node, to)
      ranges.push(r)
    }
  }
  if (ranges.length) CSS.highlights.set('found', new Highlight(...ranges))
  return ranges
}

// useLight lights up words in what's open. page changes with that; if none of
// the words are in view then, it goes to the first.
export function useLight(page: () => string, words: () => string[]): void {
  let was = ''
  watch(
    [page, () => words().join('\n')],
    async () => {
      await nextTick()
      const paper = document.querySelector('.paper')
      const all = words()
      const first = light(paper, all).find((r) => r.startContainer.parentElement?.closest('.sheet'))
      const fresh = page() !== was
      was = page()
      if (!first || !paper || !fresh) return
      const box = paper.getBoundingClientRect()
      const at = first.getBoundingClientRect()
      if (at.bottom > box.bottom - 40) paper.scrollTop += at.top - box.top - box.height / 3
    },
    { immediate: true, flush: 'post' },
  )
  onUnmounted(() => light(null, []))
}
