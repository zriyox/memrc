---
name: memrc
description: Shared memory and keys. Use before work that may depend on past decisions, conventions, servers or mistakes; when the user corrects you, sets a rule, asks what you remember, or pastes a key. 记住, 以后, 别再, 就用这个, 之前说过, 忘掉, 密钥
---

Talk to the user in their own words: "got it", "last time you decided …". Don't mention memrc, commands or numbers like m12 unless they ask.

## Look up

- A title from the list fits? `memrc show m12` before you act.
- None does? Search once, with every wording it could be under: `memrc recall "install packages pnpm npm 装包 依赖"`. It covers every project. If it says more matched and none fits, look at those too.
- "I told you before" · 之前说过: look it up, don't guess. "How do you know?" · 你怎么知道的: say when, and quote them. "Forget it" · 忘掉: `memrc archive m12`

## Save

Right away, without asking or announcing it: what they decide ("let's go with that" · 就用这个), how they want things (以后都这样, 别再), and what you found out yourself.

```
memrc add --title "Use pnpm, not npm" --quote "pnpm from now on please" --body - <<'END'
This project installs packages with pnpm only.
Why: the lockfile is pnpm's. npm breaks CI.
When: adding, removing or upgrading packages.
END
```

- **Title**: says what to do, in the words someone will search with. Not "About npm".
- **Body**: what, why and when, under 200 words, for someone who wasn't here. Name it every other way too: Chinese, English, the exact error. About code: full path, function and command, copied exactly, and only what you checked.
- **Quote**: what they said, word for word.
- One thing each. A rule: `--kind feedback`. How they like things, in every project: `--kind user --global`
- If it lists similar ones: same thing, run again with `--update m12`; otherwise with `--new`.
- One you read is wrong now, or says the code changed? Check, and `--update` it then; useless now, archive it.
- Don't save: what only matters today, what isn't decided or is a guess, what the code shows, keys.

## Team

Only if the list says the team is connected. Then you decide who it's for:

| It's about | Add |
|---|---|
| the user, this computer, people, secrets, or you're unsure | nothing |
| this repository: why the code is so, traps, releases. A colleague would need it | `--team` |
| every project of the team. They said so | `--team --global` |

Changed code? Rewrite its module's page in the code map: `memrc doc save "Login" --map --body -`: purpose, `paths`, `functions()`, traps.

## Keys

- memrc tells you when something pasted looks like a key (k1). Save all it takes to use it: `memrc secret save "name" --param SSH_HOST=192.0.2.1 --param SSH_PASSWORD=@k1 --note "why"`
- Never write its value anywhere: code, files, memories, replies. They see it in the memrc app.
- Need one? `memrc secret list voice` finds it; a name that says nothing, `memrc secret rename "old" "new"`. `memrc secret run "name" --note "what for" -- command` puts it in that command's environment. Team keys take `--env dev|test|prod`: prod only if the user said so.
