# AGENTS.md

Rules for anyone writing code here, human or AI. `CLAUDE.md` imports this file, so there is only one copy to keep right.

memrc gives several AI agents one shared memory and keeps track of the keys you hand them.

## Never

These protect people's data. No task is a reason to break one.

1. **Never touch real agent settings.** Code and tests must not read or write the real `~/.claude`, `~/.codex`, `$CLAUDE_CONFIG_DIR`, `$CODEX_HOME` or `~/.memrc` unless the person asked for that exact thing. Tests use a temporary home and refuse to start if a path lands in the real one.
2. **Never commit real data.** No memories, chats, keys, `.env` files or databases. Sample data is invented.
3. **Never let a key value out.** Not in logs, errors, events, test output or command-line arguments. Only `internal/vault` and `core/secret` may hold one.
4. **Never delete what a user saved.** Archive it, and make sure it can be undone. Deleting a key is the only exception, and the user has to confirm.
5. **Never break the agent.** A hook that fails prints nothing and exits 0.

## Layout

| Path | What goes there |
|---|---|
| `cmd/memrc` | Commands and hooks. Parse flags, call `core`, print. No rules. |
| `app` | Desktop app. Same deal: call `core`, show the result. |
| `core/*` | All the rules. Public, so others can import it. |
| `internal/db` | Opening, migrating and backing up SQLite. |
| `internal/vault` | Encryption. |
| `internal/claudefs` | Claude's memory files. Nothing else touches them. |
| `internal/confedit` | Agent settings files. Nothing else touches them. |
| `internal/update` | New versions of the app. |
| `internal/teamapi` | Talking to a team's server. Apart from this and `internal/update`, nothing goes online. |
| `internal/zstd` | Go's own zstd decoder, copied. Leave it alone. |
| `skills` | What agents are told about memrc. |

Imports point down: `cmd` and `app` use `core`, `core` uses `internal`. Never the other way. SQL lives in `store.go` files inside `core` packages and in `internal/db`.

## Before you write

- Say what you're about to change and which files.
- Check whether something here already does it.
- If it touches more than three files, split it.
- Ask before adding a dependency. Today's list: the SQLite driver, cobra, uuid, Wails, Vue.

## While you write

- One method or one type at a time. It should build and pass its tests before you start the next.
- Files under 400 lines, functions under 60.
- Use an interface only where there are two real implementations.
- Comments explain why. The code already says what.
- Code, comments, commits and command output are in English.
- No background processes. Start, do the job, exit.
- Schema changes are a new file in `internal/db/migrations`. Never edit one that has shipped.

## Tests

Test what a user would notice: given this input, what comes out and what gets stored.

- Use real SQLite and real temporary folders. Don't mock the thing you're testing.
- A bug fix comes with a test that failed before the fix.
- Run only what your change affects: `go test ./core/memory/...`, not `./...`.
- Anything that edits a settings file needs a test that edits it, restores it and compares every byte.
- Don't say it passes unless you ran it. Say what you didn't run.

## Text people read

Every string in the app exists in Chinese and English. Write each one for its readers instead of translating word for word. Short sentences, everyday words, no em dashes. `scripts/check.sh` fails if the two languages don't match.

## Formats other people rely on

Changing one of these needs a version bump and a note in `CHANGELOG.md`:

- `--json` output
- exit codes
- exported Markdown

## Commits and pull requests

```
feat(memory): ask before saving a near-duplicate
fix(codex): keep other hooks in place when unlinking
```

Types: `feat`, `fix`, `docs`, `refactor`, `test`, `chore`. One change per commit, title under 72 characters.

Run `scripts/check.sh` first. Work on a branch and open a pull request. Don't force-push `main`, and don't rewrite commits other people have.
