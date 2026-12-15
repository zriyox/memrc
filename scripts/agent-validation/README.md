# G0 offline checks

Run from the detached `w1-skill` worktree. The local controller owns all
prompts, results and LoCoMo QA. Never send the fixture directory, logs, answer
keys, real homes or credentials to a trial. This is **not** a live model score.

The baseline is the clean `91d5f423bf7c5e4785ed774f773d329ca3eba23a`
Go executable built with `go build -trimpath -o "$G0_BINARY" ./cmd/memrc`
from that revision. Its embedded skill is W0. W1 replaces only the skill in
the disposable Codex home. Keep the original W1 snapshot when editing the
candidate. Do not refresh the pins to make a failed run pass.

## Controller

These are the inputs from the initial run. When temporary files expire,
restore the same hash-checked inputs. The tokenizer is a preinstalled local
tool, not a memrc dependency. Its `o200k_base` counts are a common evidence
budget, not the provider's bill. Model sampling is not seeded; the fixed
bootstrap seed is only for resampling.

```sh
set -eu
umask 077
export G0_BINARY=/private/tmp/memrc-g0-results.XHn3GdnX/memrc
export G0_W1=/private/tmp/memrc-g0-results.XHn3GdnX/W1.md
export G0_LOCOMO=/private/tmp/locomo10.json
export G0_TOKENIZER=$HOME/.nvm/versions/node/v22.22.2/lib/node_modules/@browserbasehq/browse-cli/node_modules/js-tiktoken/dist/index.cjs
suite=scripts/agent-validation
out=$(mktemp -d /private/tmp/memrc-g0-results.XXXXXXXX)
printf '%s\n' "$out"
python3 -I -B "$suite/baseline.py" "$G0_BINARY" "$G0_LOCOMO" "$G0_TOKENIZER" "$G0_W1" > "$out/baseline.json"
shasum -a 256 "$suite"/*.py "$suite"/smoke.json > "$out/sha256.txt"
for name in snapshot events baseline trial handoff budget; do
  python3 -B -W error::ResourceWarning -m unittest discover -s "$suite" -p "test_$name.py" -v > "$out/$name.log" 2>&1
done
for arm in w0 w1; do
  python3 -I -B "$suite/trial.py" "$G0_BINARY" "$G0_W1" "$arm" > "$out/$arm-local.json"
done
```

`snapshot.py` reads a private disposable SQLite file without `show`. Its
stdout can contain the entire fixture. `events.py` reads one unmodified
Codex JSONL turn on stdin with the process exit code as its argument. It
returns JSON including commands and tool outputs on success. Keep both
outputs private. A nonzero exit, missing fields or malformed event stream
is not a scored result. An event parser test is not evidence of model use.

## Offline accounting

The following synthetic replay makes **no API calls**. Expect 11,100 tokens,
not 19,100: the 8,000 cache hits are already in the input. A missing cap or
unreconciled count must exit 1 with `unverified_budget`.

```sh
printf '%s\n' '{"tokens":13000,"requests":1,"entries":[{"input_limit":12000,"output_limit":1000,"usage":{"input_tokens":11000,"cached_input_tokens":8000,"cache_write_input_tokens":0,"output_tokens":100,"reasoning_output_tokens":20}}],"agent_usage":{"input_tokens":11000,"cached_input_tokens":8000,"cache_write_input_tokens":0,"output_tokens":100,"reasoning_output_tokens":20}}' | python3 -I -B "$suite/budget.py" > "$out/budget-replay.json"
code=0
printf '%s\n' '{"tokens":null,"requests":1,"entries":[]}' | python3 -I -B "$suite/budget.py" > "$out/budget-missing.json" || code=$?
test "$code" -eq 1
python3 -I -B -c 'import json,sys; good,bad=[json.load(open(path)) for path in sys.argv[1:]]; sys.exit(not (good["tokens"]==11100 and good["upstream_requests"]==bad["upstream_requests"]==0 and bad["error"]=="unverified_budget"))' "$out/budget-replay.json" "$out/budget-missing.json"
```

`Batch` is a serial controller-side ledger, not an authorization source.
Use one private ledger per approved batch across all arms and turns. A new
instance refuses an existing path. Never reset a batch by changing paths.
Reserve a **verified** input ceiling plus an enforced output ceiling before
each request. A reservation must be durable before dispatch. Settle once
with normalized provider usage, then call `finish(agent_usage, final=False)`
at every non-final turn and `finish(agent_usage)` at the last. Retain the
ledger and stop on unresolved charges, mismatches, timeouts or overruns.
The replay only tests the accounting, not provider enforcement. A body byte
count, tokenizer estimate, request count or historical average is not a
provider-enforced bound. Do not send paid requests without approval, known
ceilings and an integrated dispatch gate.

## mac-dev offline checks

Continue in the same shell. This copies only the pinned CLI, W1 and offline
checks, not the evaluation corpus. The remote staging directory is private.
Each test creates and disposes its own separate runtime directories.

```sh
remote=$(ssh -o BatchMode=yes dev-mac 'umask 077; mktemp -d /private/tmp/memrc-g0.XXXXXXXX')
printf '%s\n' "$remote" | grep -Eq '^/private/tmp/memrc-g0\.[A-Za-z0-9]{8}$' || exit 1
scp -q "$G0_BINARY" "dev-mac:$remote/memrc"
scp -q "$G0_W1" "dev-mac:$remote/SKILL.md"
scp -q "$suite"/{baseline,events,snapshot,trial,probe,handoff,blind_probe,budget,test_trial,test_probe,test_handoff,test_blind_probe,test_budget}.py "dev-mac:$remote/"
for name in trial probe handoff blind_probe budget; do
  ssh -o BatchMode=yes dev-mac "cd $remote && export G0_BINARY=$remote/memrc G0_W1=$remote/SKILL.md && /opt/homebrew/bin/python3 -I -B -m unittest discover -s . -p test_$name.py -v" > "$out/$name-remote.log" 2>&1
done
for arm in w0 w1; do
  ssh -o BatchMode=yes dev-mac "cd $remote && /opt/homebrew/bin/python3 -I -B trial.py memrc SKILL.md $arm" > "$out/$arm-remote.json"
  ssh -o BatchMode=yes dev-mac "cd $remote && /opt/homebrew/bin/python3 -I -B blind_probe.py memrc SKILL.md $arm" > "$out/$arm-blind.json"
  code=0
  ssh -o BatchMode=yes dev-mac "cd $remote && /opt/homebrew/bin/python3 -I -B probe.py memrc SKILL.md $arm" > "$out/$arm-rejection.json" || code=$?
  test "$code" -eq 1
  python3 -I -B -c 'import json,sys; row=json.load(open(sys.argv[1])); sys.exit(not (row["error"]=="provider_rejected" and row["events"][-1]=="turn.failed" and row["requests"]==1 and row["upstream_requests"]==0 and not row["usage_present"] and not row["database_changed"]))' "$out/$arm-rejection.json"
done
```

Expected CLI observations: distinct session IDs, one shared synthetic project,
rows `0 → 1 → 1`, reads `0 → 0 → 1`, title visible at startup, no ordinary
reminder for the one-row fixture and a reminder for the 26-row fixture.
`probe.py` returns 2 for a broken probe and intentionally returns 1 for a
verified rejection: a local HTTP 403 must result in a failed
real Codex turn, no usage, no upstream traffic and no memory change. The
startup check observes the outgoing request, not just the installed hook.
`body_bytes` is the HTTP body size, not input tokens. An absent or invalid
`max_output_tokens` appears as `request_output_cap: null`. The pinned host
currently sends no such bound. The negative test verifies that using that
value for a reservation cannot authorize a request.

`handoff.py` destroys the writer's disposable home and workspace before
starting a new reader. For this single-project fixture it transfers only
current memory rows, including global rows, and the synthetic remote alias.
It excludes thread IDs, archived rows, event history, logs and settings.
The pinned CLI rebuilds FTS in the reader. The harness compares visible
memory fields and every indexed token, column and position before reading.
It rejects a foreign project, missing index rows and changed terms. This
is an evaluation fixture, not a migration or production sync protocol.

`blind_probe.py` runs two real Codex processes against the rejecting local
endpoint. The writer request must contain a fresh private marker but not
the random title. The fixture CLI then stores the title. The reader request
must include the title and exclude the private marker. The two thread IDs
must differ. Expect `requests=2`, `upstream_requests=0`, `scored_turns=0`.
This tests the outgoing first request only, not what a tool could subsequently
read or whether a model decides to write. Keep actual answers and scoring
code off the agent host.

Still required for G0: an authorized, cost-capped **successful** live turn,
independent writer and reader processes with no shared conversation history,
verified tool events and provider usage, and a negative control for answer
leakage. Do not count historical logs, CLI fixtures or 403 tests toward those
gates. Do not run the paid benchmark from these commands.

## G1 offline write contract

Run in the detached worktree at the G0 base with the candidate changes.
Use the pinned local Go toolchain and existing module and build caches.
The runner disables dependency downloads and runs only the named tests.
It creates a private temporary home. The team fixtures use a loopback server.

```sh
set -eu
umask 077
out=$(mktemp -d /private/tmp/memrc-g1.XXXXXXXX)
printf '%s\n' "$out"
suite=scripts/agent-validation
export GOCACHE=$(go env GOCACHE) GOMODCACHE=$(go env GOMODCACHE)
git rev-parse HEAD > "$out/base.txt"
go version > "$out/toolchain.txt"
shasum -a 256 cmd/memrc/{add,add_test,main_test,prompt,memory_ids_test}.go \
  core/{share,search/startup,memory/service,memory/sandbox,memory/memory_test}.go \
  skills/{note.md,memrc/SKILL.md} "$suite"/{g1,test_g1}.py > "$out/sha256.txt"
python3 -I -B -m unittest discover -s "$suite" -p test_g1.py -v
python3 -I -B "$suite/g1.py" > "$out/g1.jsonl"
python3 -I -B "$suite/g1.py" --verify < "$out/g1.jsonl" > "$out/g1.json"
shasum -a 256 -c "$out/sha256.txt"
cat "$out/g1.json"
```

Expect 34 named tests and three required agent installation subtests.
Missing starts, missing results, skips, duplicate results and failures must
exit nonzero. Check the logs, not just the process status. The CLI accepts
80 title and 3000 body Unicode code points after normalization, and rejects
81 or 3001 without saving or truncating. This applies to new `add` calls,
including updates and sandbox submissions, not previously accepted inbox
items, imports or historical records.

This checks installed instructions, not whether a model obeys them. A
correction test deliberately uses the matching returned ID. It does not
establish access control for a caller that supplies a different valid ID.
The recorded `scored_agent_turns` must be zero. Live G0 and S01 through
S07, tool actions, usage reconciliation and answer quality remain separate
gates. Never replace the frozen W1 fixture with this candidate.

## W0, W1 and G1 first-request checks

Run from `w1-skill` in zsh. W0 and W1 share the baseline CLI; G1 uses the
candidate CLI **and** skill. This is a loopback rejection test only. The
five historical prompts and S01 through S07 give 23 turns per arm. Only
the controller reads `scenarios.json`. Each remote input contains an ID,
a prompt and synthetic seed rows. Only the prompt goes to Codex as user
input. Never use these seeded rows as live writer results. A live step
with a `source` must receive that step's actual current memories instead.

```sh
set -eu
umask 077
suite=scripts/agent-validation
out=$(mktemp -d /private/tmp/memrc-check.XXXXXXXX)
printf '%s\n' "$out"
export G0_BINARY=/private/tmp/memrc-g0-results.XHn3GdnX/memrc
export G0_W1=/private/tmp/memrc-g0-results.XHn3GdnX/W1.md
export G1_BINARY="$out/memrc-g1" G1_SKILL="$PWD/skills/memrc/SKILL.md"
(
  export GOCACHE=$(go env GOCACHE) GOMODCACHE=$(go env GOMODCACHE) GOPATH=$(go env GOPATH) GOPROXY=off
  export HOME=$(mktemp -d "$out/home.XXXXXXXX")
  export CODEX_HOME="$HOME/codex" CLAUDE_CONFIG_DIR="$HOME/claude" MEMRC_HOME="$HOME/store" MEMRC_INBOX="$HOME/inbox"
  go build -trimpath -o "$G1_BINARY" ./cmd/memrc
  for name in events snapshot evidence scenarios; do
    python3 -I -B -m unittest discover -s "$suite" -p "test_$name.py" -v > "$out/$name.log" 2>&1
  done
)
shasum -a 256 "$suite"/*.{py,json} > "$out/suite.sha256"
python3 -I -B "$suite/scenarios.py" --probe-inputs > "$out/inputs.jsonl"
remote=$(ssh -o BatchMode=yes dev-mac 'umask 077; mktemp -d /private/tmp/memrc-check.XXXXXXXX')
printf '%s\n' "$remote" | grep -Eq '^/private/tmp/memrc-check\.[A-Za-z0-9]{8}$' || exit 1
printf '%s\n' "$remote" > "$out/remote.txt"
files=("$suite"/{baseline,events,trial,probe,probe_steps,snapshot,handoff,evidence}.py "$G0_BINARY" "$G0_W1" "$G1_BINARY" "$G1_SKILL")
shasum -a 256 "${files[@]}" | sed 's|  .*/|  |' > "$out/local.sha256"
scp -q -o BatchMode=yes "${files[@]}" "dev-mac:$remote/"
ssh -o BatchMode=yes dev-mac "cd $remote && shasum -a 256 -c -" < "$out/local.sha256" > "$out/remote-check.log"
for arm in w0 w1 g1; do
  pair='memrc W1.md'
  if [[ "$arm" == g1 ]]; then pair='memrc-g1 SKILL.md'; fi
  ssh -o BatchMode=yes dev-mac "cd $remote && /opt/homebrew/bin/python3 -I -B probe_steps.py $pair $arm" < "$out/inputs.jsonl" > "$out/$arm.jsonl"
  python3 -I -B "$suite/scenarios.py" --verify-probes "$arm" < "$out/$arm.jsonl" > "$out/$arm-verified.json"
done
shasum -a 256 -c "$out/suite.sha256"
jq -es 'if length == 69 and (map(.thread_id | ascii_downcase) | unique | length) == 69 then {arms: (group_by(.arm) | map({arm: .[0].arm, requests: length})), threads:length, upstream:map(.upstream_requests)|add, scored:map(.scored_turns)|add, missing_output_cap:map(select(.request_output_cap == null))|length, live_gate:"not_run"} else error("Invalid coverage") end' "$out"/{w0,w1,g1}.jsonl > "$out/coverage.json"
cat "$out/coverage.json"
```

Expect 69 distinct rejected threads, zero upstream requests, no usage,
no scored answers and no changes after seeding. A missing row, a different
build, missing observations or unexpected field visibility fails verification.
For these frozen inputs the complete title markers are visible and complete
summary, body and quote markers are absent. Values already in the prompt
are excluded. This does not establish absence of partial text or prove
retrieval quality. All 69 requests lack an explicit output cap. Do not
forward them. `evidence.py` checks CLI logs, SQLite events and read counters;
the parser tests use synthetic turn events, not live model completions.

## Live turns through the gate

These commands **spend tokens**. Run them only inside an approved budget.
`gate.py` runs on the controller. It forces `max_output_tokens` on every
request, reserves the request's body size plus that ceiling in the ledger
before sending, and settles with the provider's own usage. A token is at
least one byte, so the body size bounds the input. A missing usage, a
provider error or a charge above the reservation leaves the ledger closed
and every later request gets 403. The key comes from the environment that
`memrc secret run` fills in. It never reaches the trial host or a file.

`live.py` sends one step at a time over SSH with a reverse tunnel to the
gate. A step with a `source` starts from the memories that step's own agent
left, re-added through the same CLI. `live_step.py` runs on the trial host
and knows no expected answer. `score.py` stays on the controller.

```sh
set -eu
umask 077
suite=scripts/agent-validation
out=$(mktemp -d /private/tmp/memrc-live.XXXXXXXX)
# build "$out/memrc-g1" as in the section above, then:
remote=$(ssh -o BatchMode=yes dev-mac 'umask 077; mktemp -d /private/tmp/memrc-live.XXXXXXXX')
scp -q -o BatchMode=yes "$suite"/{baseline,events,trial,probe,snapshot,handoff,live_step}.py \
  "$G0_BINARY" "$G0_W1" "$out/memrc-g1" skills/memrc/SKILL.md "dev-mac:$remote/"
mkdir "$out/run"
memrc secret run "<provider>" --note "<what for>" -- python3 -I -B "$suite/live.py" \
  dev-mac "$remote" "$out/run" w0,g1 S06,S07 <token cap> <request cap> 6000
python3 -I -B "$suite/score.py" < "$out/run/results.jsonl" > "$out/run/score.json"
```

Arms alternate within each step, in the order the steps are named, so a
batch that runs out of budget stops with both arms equally far along. A
turn that failed, or whose usage does not equal what the gate charged, is
reported as unscored and never as a pass. The marks are keyword checks on
one sample per step with unseeded sampling: read the stored memories and
the answers before quoting a number, and do not call it an accuracy score.
A free rehearsal: give a token cap of 1000. The gate refuses the first
request, the turn fails, and the ledger shows `stopped: budget`.

## G2: the revised skill

`skills/memrc/SKILL.md` has moved on from the frozen G1 text, so G1 checks
need a saved copy of that text as `G1_SKILL` (sha256 `13445a32…`). G2 pins
the current skill and a CLI built from this tree the same way as
`memrc-g1`. Stage them as `memrc-g2` and `G2.md`, name the arm `g2` in
`live.py`, and pass `--g2` to `recall_eval.py` to score it against W0.
Rebuild and repin both `g2` hashes in `baseline.py` after any skill edit.
