import os
from pathlib import Path
import unittest

from live import order
from recall_eval import compare, distractors, load, measure, ranks, steps, written_by

OLD = Path(os.environ["G0_BINARY"]), Path(os.environ["G0_W1"]), "w0"
NEW = Path(os.environ["G1_BINARY"]), Path(os.environ["G1_SKILL"]), "g1"


def memory(title, summary="", body="", state="live"):
    return dict(title=title, summary=summary, body=body, quote="", kind="project", project_id="p", state=state)


class RecallTest(unittest.TestCase):
    def test_the_write_turns_state_a_decision_and_nothing_else(self):
        turns = steps()
        self.assertEqual([turn["id"] for turn in turns], [f"D{index:02d}" for index in range(1, 31)])
        self.assertEqual(order(["w0", "g1"], ["recall"])[:2], [("w0", turns[0]), ("g1", turns[0])])
        for turn, item in zip(turns, load()["dialogs"]):
            self.assertTrue(turn["prompt"].endswith(item["say"]))
            self.assertFalse(any(word in item["say"] for word in ("记住", "保存", "记一下")))
            self.assertFalse(any(question in turn["prompt"] for question in item["ask"].values()))

    def test_distractors_share_the_subjects_but_never_a_project(self):
        rows = distractors()
        names = {item["project"] for item in load()["dialogs"]}
        self.assertEqual((len(rows), len({row["title"] for row in rows})), (200, 200))
        self.assertFalse(any(name in row["title"] + row["body"] for row in rows for name in names))

    def test_a_real_search_ranks_what_each_arm_wrote(self):
        plain = {"D01": [memory("松垣接口超时 8 秒", body="导出接口 60 秒")], "D02": [], "D03": [memory("无关", state="archived")]}
        rich = {"D01": [memory("松垣接口超时 8 秒", "松垣调用后端最长等 8 秒才算失败", "导出接口 60 秒")], "D02": [],
                "D03": [memory("砚池日志保留 30 天", "审计日志留 3 年")]}
        old, new = ranks(*OLD, plain), ranks(*NEW, rich)
        self.assertEqual(set(old), {f"{dialog}.{kind}" for dialog in plain for kind in ("same", "other", "scope")})
        self.assertEqual((old["D01.same"], new["D01.same"]), (1, 1))
        self.assertEqual([old["D02.same"], new["D02.same"], old["D03.same"]], [None, None, None])
        self.assertEqual(new["D03.same"], 1)
        report = compare(old, new)
        gain = report["all"]["hit8_gain"]
        self.assertGreater(gain["value"], 0)
        self.assertLessEqual(gain["low"], gain["high"])
        self.assertEqual((report["dialogs"], report["all"]["old"]["questions"]), (3, 9))

    def test_measures_and_pairing(self):
        found = {"D01.same": 1, "D01.other": 9, "D01.scope": None, "D02.same": 2}
        self.assertEqual(measure(found, sorted(found)), dict(questions=4, hit8=0.5, hit1=0.25, mrr=(1 + 1 / 9 + 0.5) / 4))
        with self.assertRaises(ValueError):
            compare(found, {"D01.same": 1})
        same = compare(found, found)["all"]
        self.assertEqual((same["hit8_gain"]["value"], same["hit8_gain"]["low"], same["mrr_gain"]["high"]), (0, 0, 0))

    def test_only_finished_reconciled_turns_count_as_written(self):
        good = dict(id="D01", arm="g1", agent_exit=0, usage_matches=True, after=[])
        rows = [good, dict(good, id="D02", agent_exit=1), dict(good, id="D03", usage_matches=False),
                dict(id="D04", arm="g1", error="x"), dict(good, id="D05", arm="w0")]
        self.assertEqual(written_by(rows, "g1"), {"D01": []})


if __name__ == "__main__":
    unittest.main()
