---
name: memrc
description: Shared memory and keys. Use before work that may depend on past decisions, conventions, servers or mistakes; when the user corrects you, sets a rule, asks what you remember, or pastes a key. 记住, 以后, 别再, 就用这个, 之前说过, 忘掉, 密钥
---

Use the user's words. Don't mention memrc, commands or IDs unless asked.

## Look up

- Matching title or user-supplied ID? Run `memrc show` with that ID. Never guess one.
- No match or “之前说过”? Search with every wording it could be under, Chinese and English: `memrc recall "装包 依赖 pnpm npm install packages"`. Nothing fits? Search once more with other words before you say it's unknown. Results span projects: verify scope before relying on them.
- Say what's unknown. If asked how you know, quote the source. A save date isn't an event date.

## Save

Save decisions (就用这个), preferences (以后都这样), corrections and non-obvious traps immediately and quietly. Skip progress, per-commit test or benchmark runs, deployment status, proposals, guesses, obvious code details and keys. One fact per call. Don't search first: `memrc add` tells you if a similar one exists.

```
memrc add --kind project --title "Use pnpm for the web app" \
  --quote "Use pnpm for the web app because of its lockfile. Keep npm for the CLI." --body - <<'END'
In this repository, install web app packages with pnpm because of the web app's lockfile.
This does not apply to the CLI. It still uses npm.
Also asked as: package manager, dependencies, 装包, 依赖, 包管理器.
END
```

- **Title**: subject and decision, at most 80 characters.
- **Body**: what, why and when, for someone who wasn't here, with verified paths and commands. Keep the user's own terms, scope, negations and exceptions. End with the other words someone would search with: synonyms, Chinese and English, the exact error. At most 3,000 characters; split, don't truncate.
- **Summary**: optional. `--summary` takes one sentence, only when the title can't carry the scope or exception.
- Never invent reasons, dates, people or facts. Other words for the same thing are fine.
- **Quote**: exact user words. Omit for your own findings.
- **Kind**: `--kind` takes `project` (decisions), `reference` (resources), `feedback` (rules) or `user` (preferences). Stay local unless explicitly universal; only then create with `--global`.
- It answers "NOT saved yet" with similar ones? Read them. Same fact and scope: `memrc add --update` followed by that ID, required `--title` and all corrected fields, including stale summary, body and quote, without `--global`. Unchanged: stop. Distinct fact: run again with `--new`. Use `--new` only then.
- One you read or replaced is wrong or superseded now? Update it the same way, or `memrc archive` it so old and new don't contradict. Forget (忘掉)? `memrc archive` with the verified matching ID. Ambiguous target? Ask before changing it.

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
