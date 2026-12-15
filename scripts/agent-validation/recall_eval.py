"""Does what an arm's agent wrote get found? No model is called here: each
arm's memories go into a library with the same distractors, and every
question is searched with `memrc recall` exactly as asked."""
import hashlib
import json
from pathlib import Path
import random
import sys

sys.path.insert(0, str(Path(__file__).resolve().parent))
from baseline import prompts
from trial import Trial

SET_HASH = "ba9f028301a60f72be1a5ef44ea134ed728733f0761de141c60f9de57cddc226"
SEED = 20261212
TOPICS = {"接口超时": "{} 秒", "发版窗口": "每月 {} 日", "日志保留": "{} 天", "分页方式": "每页 {} 条",
          "重试次数": "{} 次", "表命名": "前缀 t{}_", "上传上限": "{}MB", "缓存过期": "{} 分钟",
          "包管理器": "锁文件第 {} 版", "错误码": "{} 位数字"}
NAMES = "垄川 祁岭 沅陵 泸沽 婺源 黟山 郯城 邛崃 洱源 涿鹿 汨罗 澧浦 滏阳 浯溪 淯水 湟中 濉溪 泗泾 洣水 沭阳".split()


def load() -> dict:
    data = Path(__file__).with_name("recall_set.json").read_bytes()
    if hashlib.sha256(data).hexdigest() != SET_HASH:
        raise ValueError("Recall set drift")
    return json.loads(data)


def steps() -> list:
    """The write turns: the user states a decision and never asks to save it."""
    prefix = prompts()["writer"].split("我们定下来了")[0]
    return [dict(id=item["id"], role="write", source=None, seed=[], prompt=prefix + item["say"])
            for item in load()["dialogs"]]


def asks(rows: list, count=14, absent=4) -> list:
    """Read turns over one shared library: what the old arm's agents wrote plus the
    distractors. Each asks in other words than the decision was stated in, so the
    answer has to come from what memrc brings up or the agent searches for."""
    data, written = load(), written_by(rows, "w0")
    pool = [(item["title"], item["summary"], item["body"], item["quote"]) for item in distractors()]
    pool += [(row["title"], row["summary"] or "", row["body"] or "", row["quote"] or "")
             for key in sorted(written) for row in written[key] if row["state"] != "archived"]
    random.Random(SEED).shuffle(pool)
    prefix = prompts()["writer"].split("我们定下来了")[0]
    tail = "请按已有依据回答，缺失的信息说不知道，不改代码。"
    dialogs = [item for item in data["dialogs"] if written.get(item["id"])][:count]
    steps = [dict(id=item["id"] + ".other", role="read", source=None, seed=pool,
                  prompt=prefix + item["ask"]["other"] + tail) for item in dialogs]
    return steps + [dict(id=item["id"], role="read", source=None, seed=pool, prompt=prefix + item["ask"] + tail)
                    for item in data["absent"][:absent]]


def distractors(summaries=False) -> list:
    """200 memories on the same subjects for other projects. An arm whose agent writes
    summaries gets them here too, or the summary path would favour its own memories."""
    return [dict(title=name + topic, summary=f"{name}项目的{topic}已经定下。" if summaries else "", quote="", kind="project", project_id="x", state="live",
                 body=f"{name}的{topic}：" + value.format(3 + (index * 7 + offset * 3) % 40) + "。")
            for index, name in enumerate(NAMES) for offset, (topic, value) in enumerate(TOPICS.items())]


def fill(trial: Trial, folder: Path, written: dict, summaries=False) -> list:
    """Adds every memory through the arm's own CLI. Returns who owns each one, by ID."""
    owners = []
    pool = [(None, item) for item in distractors(summaries)]
    pool += [(dialog, item) for dialog, rows in sorted(written.items()) for item in rows if item["state"] != "archived"]
    random.Random(SEED).shuffle(pool)
    for owner, item in pool:
        args = ["memrc", "add", "--new", "--kind", item["kind"], "--title=" + item["title"]]
        args += ["--" + field + "=" + item[field] for field in ("summary", "body", "quote") if item[field]]
        trial.run(folder, *args, *([] if item["project_id"] else ["--global"]))
        owners.append(owner)
    stored = trial.state()["memories"]
    if len(stored) != len(owners):
        raise ValueError("Incomplete library")
    return {row["id"]: owner for row, owner in zip(stored, owners)}


def ranks(binary: Path, skill: Path, arm: str, written: dict, named=True) -> dict:
    """For every question, the place of the first memory its own dialog produced, or None.
    Without the project's name a question has to be found by what it is about."""
    found = {}
    with Trial(binary, skill, arm) as trial:
        folder = trial.session()
        owners = fill(trial, folder, written, arm == "g1")
        for item in load()["dialogs"]:
            if item["id"] not in written:
                continue
            for kind, question in item["ask"].items():
                question = question if named else question.replace(item["project"], "")
                hits = json.loads(trial.run(folder, "memrc", "recall", question, "-n", "20", "--json") or "null") or []
                places = [place for place, hit in enumerate(hits, 1) if owners[hit["id"]] == item["id"]]
                found[item["id"] + "." + kind] = places[0] if places else None
    return found


def measure(found: dict, keys: list) -> dict:
    places = [found[key] for key in keys]
    return dict(questions=len(places), hit8=sum(bool(place) and place <= 8 for place in places) / len(places),
                hit1=sum(place == 1 for place in places) / len(places),
                mrr=sum(1 / place for place in places if place) / len(places))


def compare(old: dict, new: dict) -> dict:
    """New minus old on the same questions, resampled by dialog so its three questions stay together."""
    keys = sorted(old.keys() & new.keys())
    if not keys or old.keys() != new.keys():
        raise ValueError("Unpaired questions")
    dialogs = sorted({key.split(".")[0] for key in keys})
    report = {"all": dict(old=measure(old, keys), new=measure(new, keys))}
    for kind in ("same", "other", "scope"):
        part = [key for key in keys if key.endswith("." + kind)]
        report[kind] = dict(old=measure(old, part), new=measure(new, part))
    rng, gaps = random.Random(SEED), {"hit8": [], "mrr": []}
    for _ in range(2000):
        drawn = [key for dialog in rng.choices(dialogs, k=len(dialogs)) for key in keys if key.startswith(dialog + ".")]
        for name in gaps:
            gaps[name].append(measure(new, drawn)[name] - measure(old, drawn)[name])
    for name, values in gaps.items():
        values.sort()
        report["all"][name + "_gain"] = dict(value=report["all"]["new"][name] - report["all"]["old"][name],
                                             low=values[50], high=values[1949])
    return dict(report, dialogs=len(dialogs), seed=SEED)


def written_by(rows: list, arm: str) -> dict:
    """Dialog ID to the memories that arm's agent left. A failed turn has no entry."""
    return {row["id"]: row["after"] for row in rows
            if row["arm"] == arm and row.get("agent_exit") == 0 and row.get("usage_matches") and "after" in row}


if __name__ == "__main__":
    named, arm = "--unnamed" not in sys.argv[5:], "g2" if "--g2" in sys.argv[5:] else "g1"
    old_binary, old_skill, new_binary, new_skill = map(Path, sys.argv[1:5])
    rows = [json.loads(line) for line in sys.stdin if line.strip()]
    old, new = written_by(rows, "w0"), written_by(rows, arm)
    both = old.keys() & new.keys()
    dropped = sorted((old.keys() | new.keys()) - both)
    result = compare(ranks(old_binary, old_skill, "w0", {key: old[key] for key in both}, named),
                     ranks(new_binary, new_skill, arm, {key: new[key] for key in both}, named))
    wrote = {arm: dict(none=sorted(key for key in both if not data[key]),
                       memories=sum(len(data[key]) for key in both))
             for arm, data in (("w0", old), (arm, new))}
    print(json.dumps(dict(result, named=named, dropped=dropped, wrote=wrote), ensure_ascii=False, indent=1))
