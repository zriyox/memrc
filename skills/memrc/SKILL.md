---
name: memrc
description: Shared memory and keys for AI agents. Use when a task may depend on past decisions, project conventions, server addresses or earlier mistakes; when the user corrects you, sets a rule or says how they like things; when they ask what you remember or tell you to forget something; when they paste an API key, token or password. Also for 记住, 以后都这样, 别再, 就用这个, 之前说过, 你怎么知道的, 忘掉, 密钥, 密码.
---

Talk to the user in their language and their words. Say "got it" or "last time you decided …". Don't mention memrc, commands or numbers like m12 unless they ask.

## What they say, what you do

| They say | You do |
|---|---|
| "from now on", "don't do that again" · 以后都这样, 别再 | Save it as a rule: `--kind feedback` |
| "let's go with that" · 就用这个 | Save the decision and the reason |
| how they like things · 说大白话, 我不看代码 | Save it for every project: `--kind user --global` |
| "I told you before" · 之前不是说过吗 | Look it up. Don't guess |
| "how do you know?" · 你怎么知道的 | `memrc show m12`: say when, and quote them |
| "that's wrong, forget it" · 不对, 忘掉 | `memrc archive m12` |
| pastes a key | See Keys |

## Look up

- You got a list of titles when the session started. If one fits, run `memrc show m12` before you act.
- Nothing fits? `memrc recall "words"`. It searches every project.

## Save

Right away, without asking and without announcing it. Save what you learned yourself, too.

```
memrc add --title "Use pnpm, not npm" --quote "pnpm from now on please" --body - <<'END'
This project installs packages with pnpm only.
Why: the lockfile is pnpm's. npm breaks CI.
When: adding, removing or upgrading packages.
END
```

- **Title**: says what to do, so reading it is often enough. Not "About npm".
- **Body**: what it is, why, and when it applies. Plain words that make sense to someone who wasn't here. Never leave it out.
- **Quote**: what they said, word for word.
- One thing per memory. Other projects only with `--global`, when they said so.
- If it lists similar ones: same thing, run again with `--update m12`; not the same, run again with `--new`.
- Skip what only matters today, and what anyone can see in the code.

## Keys

- memrc tells you when the user pastes something that looks like a key (k1). If it is one: `memrc secret save "name" --param FISH_API_KEY=@k1 --note "why"`
- Save everything it takes to use it, with one `--param` each: `--param SSH_HOST=192.0.2.1 --param SSH_USER=deploy --param SSH_PASSWORD=@k1`
- Never write the value into code, files, memories or replies. Use the parameter name.
- If they want to see it: open the memrc app, Keys, and press the eye.
- Need one? `memrc secret list` says what each is for, `memrc secret list voice` narrows it down. If its name says nothing, give it a better one: `memrc secret rename "old" "new"`
- To use it: `memrc secret run "name" --note "what for" -- command`. The parameters are in its environment. Add `--param NAME` to hand over only that one.
