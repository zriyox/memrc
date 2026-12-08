// repoName is the owner/repo in whatever someone pasted or typed, empty if it
// isn't an address. The host doesn't matter: one server goes by many names.
export function repoName(words: string): string {
  const s = words.trim().replace(/\/+$/, '').replace(/\.git$/, '')
  const m = /^(?:[a-z+]+:\/\/(?:[^@/\s]+@)?[^/\s]+\/|(?:[^@/\s:]+@)?[^@/\s:]+:(?!\/\/)\/?)(?:[^\s]*\/)?([^/\s:]+\/[^/\s:]+)$/i.exec(s)
  return m ? m[1]!.toLowerCase() : ''
}

// looksLikeAddress is true for what's meant to be one, even if it's wrong.
export const looksLikeAddress = (words: string) => /:\/\/|@|\.git\b/.test(words)
