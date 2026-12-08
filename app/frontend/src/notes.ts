import type { Lang } from './composables/useText'

const chinese = /^#+[ \t]*中文[ \t]*\r?$/m

// notesIn is the part of a version's notes in one language: English comes first,
// and Chinese after a heading that says so. Without one, it's all there is.
export function notesIn(notes: string, lang: Lang): string {
  const at = chinese.exec(notes)
  if (!at) return notes
  return (lang === 'zh' ? notes.slice(at.index + at[0].length) : notes.slice(0, at.index)).trim()
}
