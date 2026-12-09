import { reactive } from 'vue'

// A book is a page with a list of contents on the left and what's open on the
// right. It remembers where the user was while they're elsewhere.
export interface Book {
  open: string // what's open, by its ID
  q: string
  folders: string[] // the ones that are unfolded
  past: string[] // what was open before, for going back
  down: Record<string, number> // how far down each was read
  side: number // and how far down the contents
  who: string // whose things are shown, a member's ID; empty for everyone's
}

const make = (): Book => ({ open: '', q: '', folders: [], past: [], down: {}, side: 0, who: '' })
export const books = reactive({ memories: make(), team: make(), keys: make() })

const farBack = 50

export function visit(book: Book, id: string): void {
  if (book.open === id) return
  if (book.open) book.past = [...book.past.slice(-farBack), book.open]
  book.open = id
}

export function back(book: Book): void {
  const to = book.past.at(-1)
  if (!to) return
  book.past = book.past.slice(0, -1)
  book.open = to
}

export function fold(book: Book, id: string): void {
  book.folders = book.folders.includes(id) ? book.folders.filter((f) => f !== id) : [...book.folders, id]
}

export function unfold(book: Book, id: string): void {
  if (!book.folders.includes(id)) book.folders = [...book.folders, id]
}
