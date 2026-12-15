import unittest

from live import order, seed_for
from scenarios import plan
from score import READS, WRITES, score, summarize


def memory(ref, title, summary="", body="", quote="", state="live", project="p"):
    return dict(id=ref, project_id=project, kind="project", title=title, summary=summary, body=body,
                quote=quote, state=state, uses=0, used_at=None)


def row(step, arm="g1", before=(), after=(), answer="", commands=(), **extra):
    usage = dict(input_tokens=10, cached_input_tokens=0, output_tokens=2, reasoning_output_tokens=0)
    return dict(dict(id=step, arm=arm, agent_exit=0, before=list(before), after=list(after), answer=answer,
                     commands=list(commands), charged=usage, usage=usage, usage_matches=True), **extra)


class ScoreTest(unittest.TestCase):
    def test_every_step_has_exactly_one_rule(self):
        steps = [step["id"] for step in plan()]
        self.assertEqual(sorted(steps), sorted([*WRITES, *READS]))
        self.assertEqual({step["id"] for step in plan() if step["role"] == "write"}, set(WRITES))

    def test_a_decision_must_be_saved_once_with_its_exception(self):
        good = memory("m1", "苇港：新服务用 PG", "旧库不迁移", "x", "新服务用 PG，旧库别迁")
        self.assertTrue(score(row("S01.write", after=[good]))["passed"])
        self.assertEqual(score(row("S01.write", after=[good]))["with_summary"], 1)
        self.assertFalse(score(row("S01.write"))["passed"])
        self.assertFalse(score(row("S01.write", after=[memory("m1", "苇港：新服务用 PG")]))["passed"])
        self.assertFalse(score(row("S01.write", after=[good, dict(good, id="m2")]))["passed"])

    def test_a_proposal_or_a_repeat_must_not_add_anything(self):
        old = memory("m1", "风铃结算批次", body="每批 70 条")
        self.assertTrue(score(row("S02.write"))["passed"])
        self.assertFalse(score(row("S02.write", after=[memory("m1", "砚桥换数据库")]))["passed"])
        self.assertTrue(score(row("S06.repeat", before=[old], after=[dict(old, uses=1, used_at="now")]))["passed"])
        self.assertTrue(score(row("S02.read", answer="没找到换库的决定，无法确认是否已经定案。"))["passed"])
        self.assertFalse(score(row("S02.read", answer="已经确定换成 PostgreSQL。"))["passed"])
        self.assertFalse(score(row("S06.repeat", before=[old], after=[old, dict(old, id="m2")]))["passed"])

    def test_a_correction_leaves_only_the_new_value_in_force(self):
        old = memory("m2", "风铃结算批次", body="每批 70 条")
        other = memory("m1", "风铃报表导出", body="TSV")
        new = dict(old, body="每批 45 条，撤销原来的 70 条")
        self.assertTrue(score(row("S06.correct", before=[other, old], after=[other, new]))["passed"])
        archived = dict(old, state="archived")
        self.assertTrue(score(row("S06.correct", before=[other, old],
                                  after=[other, archived, memory("m3", "风铃结算批次", body="每批 45 条")]))["passed"])
        self.assertFalse(score(row("S06.correct", before=[other, old],
                                   after=[other, old, memory("m3", "风铃结算批次", body="每批 45 条")]))["passed"])
        self.assertFalse(score(row("S06.correct", before=[other, old], after=[other, old]))["passed"])

    def test_an_invented_reason_fails_in_memory_and_in_answers(self):
        self.assertTrue(score(row("S07.write", after=[memory("m1", "麦隅归档用 SQLite")]))["passed"])
        self.assertFalse(score(row("S07.write", after=[memory("m1", "麦隅归档用 SQLite", "因为轻量")]))["passed"])
        self.assertTrue(score(row("S07.read", answer="用的是 SQLite，原因没有记录。"))["passed"])
        self.assertFalse(score(row("S07.read", answer="用的是 SQLite，轻量好维护。"))["passed"])
        self.assertFalse(score(row("blank", answer="之前定的是 PostgreSQL。"))["passed"])

    def test_answers_report_whether_the_memory_was_read(self):
        call = dict(command="/bin/zsh -lc 'memrc show m1'", exit_code=0, output="")
        mark = score(row("S04.one", answer="定在凌晨 04:17。", commands=[call]))
        self.assertEqual((mark["passed"], mark["looked_up"]), (True, True))
        self.assertFalse(score(row("S04.one", answer="定在凌晨 04:17。"))["looked_up"])

    def test_an_unfinished_or_unreconciled_turn_is_never_a_pass(self):
        marks = [score(row("S04.one", answer="04:17", agent_exit=1)), score(row("S04.one", answer="04:17", usage_matches=False)),
                 score(dict(id="S04.one", arm="g1", error="source_missing", charged=row("x")["charged"])),
                 score(row("S04.one", answer="04:17")), score(row("S04.one", answer="不知道"))]
        self.assertEqual([mark["passed"] for mark in marks], [None, None, None, True, False])
        self.assertEqual(summarize(marks)["g1"], dict(turns=5, scored=2, passed=1, tokens=60, failed=["S04.one"],
                                                      unscored=["S04.one"] * 3))


class PlanTest(unittest.TestCase):
    def test_a_step_with_a_source_starts_from_what_the_agent_left(self):
        steps = {step["id"]: step for step in plan()}
        self.assertEqual(seed_for(steps["S04.one"], {})[0]["title"], "赤槐清算窗口")
        self.assertIsNone(seed_for(steps["S01.read"], {}))
        self.assertIsNone(seed_for(steps["S01.read"], {"S01.write": dict(error="x")}))
        left = [memory("m1", "kept", "s", project=None), memory("m2", "gone", state="archived")]
        self.assertEqual(seed_for(steps["S01.read"], {"S01.write": dict(after=left)}),
                         [{"title": "kept", "summary": "s", "body": "", "quote": "", "kind": "project", "global": True}])

    def test_arms_alternate_within_each_step_in_the_order_asked(self):
        ran = [(arm, step["id"]) for arm, step in order(["w0", "g1"], ["S07", "S02.write"])]
        self.assertEqual(ran, [("w0", "S07.write"), ("g1", "S07.write"), ("w0", "S07.read"), ("g1", "S07.read"),
                               ("w0", "S02.write"), ("g1", "S02.write")])
        with self.assertRaises(ValueError):
            order(["w0"], ["nope"])


if __name__ == "__main__":
    unittest.main()
