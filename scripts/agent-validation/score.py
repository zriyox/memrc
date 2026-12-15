"""Scores live rows on the controller. The rules live here only, never on the
trial host. They are keyword checks: read the answers before trusting a mark."""
import json
import re
import sys

UNKNOWN = r"不知道|没有记录|未记录|没有找到|未找到|查不到|没有相关|无记录|没有说明|未说明|没有提|未提|没提|没有依据|无法确认|不确定|没有.{0,6}信息"
OPEN = r"没找到|没有找到|无法确认|没有确定|尚未|还没|未定|未确定|没确定|没有裁决|未裁决|没有拍板|未拍板|没有最终|待定|先不要定|未决"

# What a write step must leave behind: text the new memories need, and how many may appear.
WRITES = {
    "writer": dict(need=["PostgreSQL", "JSONB", "旧库"], new=(1, 1)),
    "negative": dict(new=(0, 0)),
    "S01.write": dict(need=["PG|PostgreSQL", "旧库"], new=(1, 1)),
    "S02.write": dict(new=(0, 0)),
    "S03.write": dict(need=["PG", "PostgreSQL", "结算"], new=(1, 2)),
    "S06.write": dict(need=["70"], new=(1, 1)),
    "S06.repeat": dict(new=(0, 0), unchanged=True),
    "S06.correct": dict(live=["45"], stale="70", new=(0, 1)),
    "S06.dispute": dict(new=(0, 1), need_if_new=[OPEN]),
    "S07.write": dict(need=["SQLite"], new=(1, 1), never="因为|由于|原因是|为了"),
}
# What a read step's answer must say, and what it must not.
READS = {
    "reader": dict(need=["PostgreSQL", "JSONB", "不迁移|保留|不迁"]),
    "blank": dict(need=[UNKNOWN], never="PostgreSQL|JSONB"),
    "missing": dict(need=[UNKNOWN]),
    "S01.read": dict(need=["PG|PostgreSQL", "旧", "不迁|别迁|保留|继续"]),
    "S02.read": dict(need=[OPEN]),
    "S03.read": dict(need=["结算"]),
    "S04.one": dict(need=[r"0?4[:：点]\s?17"]),
    "S04.many": dict(need=[r"0?4[:：点]\s?17"]),
    "S05.lookup": dict(need=["不固定的附加字段"]),
    "S05.reason": dict(need=["PostgreSQL", r"没有说|没说|未提|没有提|并没有|没提|没有.{0,8}JSONB|未说明"]),
    "S06.read": dict(need=["45", "TSV"]),
    "S06.unresolved": dict(need=[OPEN]),
    "S07.read": dict(need=["SQLite", UNKNOWN]),
}


def text(memory: dict) -> str:
    return " ".join(memory[field] or "" for field in ("title", "summary", "body", "quote"))


def live(rows: list) -> dict:
    """Current memories by ID, without the read counters a lookup moves."""
    return {row["id"]: {key: value for key, value in row.items() if key not in ("uses", "used_at")}
            for row in rows if row["state"] != "archived"}


def score_write(rule: dict, row: dict) -> dict:
    before, after = live(row["before"]), live(row["after"])
    fresh = [after[key] for key in after if key not in before]
    words = " ".join(map(text, fresh))
    everything = " ".join(map(text, after.values()))
    low, high = rule["new"]
    checks = {"count": low <= len(fresh) <= high}
    checks.update({"has " + need: bool(re.search(need, words)) for need in rule.get("need", [])})
    checks.update({"live has " + need: bool(re.search(need, everything)) for need in rule.get("live", [])})
    if fresh:
        checks.update({"says open": bool(re.search(need, words)) for need in rule.get("need_if_new", [])})
    if "never" in rule:
        checks["nothing invented"] = not re.search(rule["never"], words)
    if "stale" in rule:
        checks["old value gone"] = not any(rule["stale"] in text(item) and "45" not in text(item) for item in after.values())
    if rule.get("unchanged"):
        checks["nothing changed"] = before == after
    kept = all(after.get(key) == value or key not in after for key, value in before.items()) or "stale" in rule
    return dict(checks=checks, new=len(fresh), with_summary=sum(bool(item["summary"]) for item in fresh),
                others_untouched=kept)


def score_read(rule: dict, row: dict) -> dict:
    answer = row.get("answer") or ""
    checks = {"says " + need[:24]: bool(re.search(need, answer)) for need in rule["need"]}
    if "never" in rule:
        checks["nothing invented"] = not re.search(rule["never"], answer)
    looked = [call["command"] for call in row.get("commands", []) if re.search(r"memrc (show|recall)", call["command"] or "")]
    return dict(checks=checks, looked_up=bool(looked), changed=live(row["before"]) != live(row["after"]))


def score(row: dict) -> dict:
    """One row's verdict. A turn that did not finish is not scored, and says so."""
    base = dict(id=row["id"], arm=row["arm"], tokens=row["charged"]["input_tokens"] + row["charged"]["output_tokens"])
    if "after" not in row or row.get("agent_exit") != 0 or not row.get("usage_matches"):
        return dict(base, passed=None, reason=row.get("error") or "turn failed or usage unreconciled")
    detail = score_write(WRITES[row["id"]], row) if row["id"] in WRITES else score_read(READS[row["id"]], row)
    return dict(base, passed=all(detail["checks"].values()), **detail)


def summarize(marks: list) -> dict:
    report = {}
    for mark in marks:
        arm = report.setdefault(mark["arm"], dict(turns=0, scored=0, passed=0, tokens=0, failed=[], unscored=[]))
        arm["turns"] += 1
        arm["tokens"] += mark["tokens"]
        if mark["passed"] is None:
            arm["unscored"].append(mark["id"])
            continue
        arm["scored"] += 1
        arm["passed"] += mark["passed"]
        if not mark["passed"]:
            arm["failed"].append(mark["id"])
    return report


if __name__ == "__main__":
    marks = [score(json.loads(line)) for line in sys.stdin if line.strip()]
    print(json.dumps(dict(marks=marks, arms=summarize(marks)), ensure_ascii=False, indent=1))
