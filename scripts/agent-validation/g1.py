import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile

sys.path.insert(0, str(Path(__file__).resolve().parent))
from baseline import REVISION, ROOT


CASES = {
    "github.com/zriyox/memrc/core/memory": [
        "TestNewBodyLimitPreservesExistingMemories", "TestLegacyBodySurvivesQueueAndTitleChange",
        "TestSavingFromASandbox", "TestKeysAreRefused", "TestBadDrafts", "TestOneEntryPerFact",
        "TestUnrelatedMemoriesDoNotAsk", "TestGlobalCoversEveryProject", "TestUndoingThreeEditsBackwards",
    ],
    "github.com/zriyox/memrc/core/search": [
        "TestStartupStaysSmall", "TestPinnedAreAlwaysThere", "TestIndexFollowsChanges",
        "TestOtherProjectsAreFoundButComeLater",
    ],
    "github.com/zriyox/memrc/cmd/memrc": [
        "TestEverydayUse", "TestExitCodes", "TestLongBodyFromStandardInput", "TestRejectOversizedAddAndUpdate",
        "TestCorrectDecisionInMatchingProject", "TestSimilarMemoriesDoNotPreselectAnUpdateAcrossScopes",
        "TestSessionStartHook", "TestReminderReferencesOnlyMatches", "TestTeamReminderReferencesLocalMemory",
        "TestWhatTheUserSaysBringsMemoriesToMind", "TestRemindingGoesOnAndHasAFuse", "TestATeamAtWork",
        "TestAfterAConversationIsMadeShorter", "TestWithNoRoomAtTheStartItIsSaidWithTheNextPrompt",
        "TestAskedAboutThePastWithNothingSaved", "TestHookNeverGetsInTheWay", "TestLinkAndUnlinkLeaveNoTrace",
        "TestAnUpdateReachesTheAgents", "TestAnUpdateLeavesWhatTheUserWrote", "TestAnUpdateDoesNotTouchAgentsThatAreOff",
        "TestInstalledInstructionsHaveNoSampleMemoryIDs",
        *["TestInstalledInstructionsHaveNoSampleMemoryIDs/" + agent for agent in ("codex", "claude", "gemini")],
    ],
}


def verify(events, cases):
    required = {(package, test) for package, names in cases.items() for test in [*names, None]}
    running, passed = set(), set()
    for row in events:
        if row["Action"] in ("skip", "fail", "build-fail"):
            raise ValueError("test not passed")
        if row["Action"] not in ("start", "run", "pass"):
            continue
        key = row["Package"], row.get("Test")
        package = row["Package"], None
        if key in passed or key != package and package not in running:
            raise ValueError("duplicate or out-of-order result")
        if row["Action"] != "pass":
            if key in running or (row["Action"] == "start") != (key == package):
                raise ValueError("invalid start")
            running.add(key)
            continue
        if key not in running:
            raise ValueError("missing start")
        running.remove(key)
        passed.add(key)
    if running or not required.issubset(passed):
        raise ValueError("missing result")
    return sorted(package + "." + test for package, test in required if test)


def run():
    with tempfile.TemporaryDirectory(prefix="memrc-accept.", dir=Path("/tmp").resolve()) as folder:
        home = Path(folder)
        environment = dict(PATH=os.environ["PATH"], HOME=folder, TMPDIR=folder, GIT_CONFIG_NOSYSTEM="1",
                           GOPROXY="off", GOSUMDB="off", GOTOOLCHAIN="local", GOWORK="off", GOENV="off",
                           MEMRC_HOME=str(home / "store"), MEMRC_INBOX=str(home / "inbox"),
                           CODEX_HOME=str(home / "codex"), CLAUDE_CONFIG_DIR=str(home / "claude"))
        for key in ("GOMODCACHE", "GOCACHE"):
            environment[key] = str(Path(os.environ[key]).resolve(strict=True))
        revision = subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=ROOT, env=environment, text=True)
        if revision.strip() != REVISION:
            raise ValueError("baseline changed")
        names = [name for group in CASES.values() for name in group if "/" not in name]
        command = ["go", "test", "-count=1", "-json", "-run", "^(" + "|".join(names) + ")$", *CASES]
        result = subprocess.run(command, cwd=ROOT, env=environment, capture_output=True, timeout=170)
        sys.stdout.buffer.write(result.stdout)
        sys.stderr.buffer.write(result.stderr)
        result.check_returncode()
        verify(map(json.loads, result.stdout.splitlines()), CASES)


if __name__ == "__main__":
    try:
        if sys.argv[1:] == ["--verify"]:
            passed = verify(map(json.loads, sys.stdin), CASES)
            print(json.dumps(dict(suite="G1-offline", required_passes=len(passed), passed=passed,
                                  scored_agent_turns=0, live_gate="not_run")))
        elif not sys.argv[1:]:
            run()
        else:
            raise ValueError("invalid arguments")
    except (OSError, ValueError, KeyError, TypeError, subprocess.SubprocessError):
        print(json.dumps(dict(error="incomplete_offline_suite")))
        sys.exit(1)
