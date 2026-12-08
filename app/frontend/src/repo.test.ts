import { expect, test } from 'vitest'
import { looksLikeAddress, repoName } from './repo'

test('knows every way to write an address', () => {
  for (const a of [
    'https://github.com/chen/my-blog', 'https://github.com/chen/my-blog.git', 'http://192.0.2.8:3001/chen/my-blog/', 'git@github.com:chen/my-blog.git',
    'ssh://git@192.0.2.8:2222/chen/my-blog.git', 'my-gitea:chen/my-blog.git', 'https://u:p@host/Chen/My-Blog', 'https://host/group/chen/my-blog',
  ]) expect(repoName(a), a).toBe('chen/my-blog')
})

test('knows what is none', () => {
  for (const a of ['', 'blog', 'hello@', 'chen/my-blog', 'https://github.com', 'https://github.com/chen']) expect(repoName(a), a).toBe('')
  expect(['hello@', 'https://x', 'a.git', 'blog'].map(looksLikeAddress)).toEqual([true, true, true, false])
})
