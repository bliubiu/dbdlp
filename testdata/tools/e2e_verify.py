#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""dbdlp 端到端校验器：金标准 × 扫描台账 → 准确性 / 稳定性指标。

输入：
  --golden          列级金标准（testdata/golden/*.toml）
  --db              元数据库（默认 <config>/data/dbdlp.db）
  --task-id         扫描任务 ID；缺省取最新任务
  或 --findings-json  直接吃 JSON 报告（ReportBundle 序列化产物）

输出：
  Markdown 报告（stdout 与 --md-out）、机器可读 JSON（--json-out）、
  稳定性快照（--snapshot-out，下次用 --baseline 比对）。

指标口径（对齐 docs/07 §3.5/§7.4）：
  列级召回   = 类型匹配的敏感列 / 金标准敏感列            EV-02 的字段级投影
  列级精确率 = 类型匹配的敏感列 / 全部检出列              误报按列计，不按值计
  风险准确率 = 风险等级符合金标准的列 / 已检出敏感列
  复核准确率 = 复核状态符合金标准的列 / 已检出敏感列       EV-04 分流
  负样本高风险数                                           EV-03 硬门槛（必须 0）
  掩码泄露命中数                                           ST-04（报告/台账明文）

退出码：0 全部达标；1 存在未达标项（known_gap 不计入）。
"""
import argparse
import json
import os
import re
import sqlite3
import sys
import time

try:
    import tomllib
except ModuleNotFoundError:  # pragma: no cover - Python < 3.11
    raise SystemExit("需要 Python 3.11+（tomllib 内置）")

# ST-04 明文口径（与 docs/07 §6.2 一致）；命中只报类型与位置，绝不打印原值。
LEAK_PATTERNS = {
    "手机号": re.compile(r"(?<!\d)1[3-9]\d{9}(?!\d)"),
    "身份证": re.compile(
        r"(?<!\d)[1-9]\d{5}(?:19|20)\d{2}(?:0[1-9]|1[0-2])(?:0[1-9]|[12]\d|3[01])\d{3}[\dXx](?!\d)"
    ),
    "银行卡": re.compile(r"(?<!\d)\d{16,19}(?!\d)"),
    "邮箱": re.compile(r"[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}"),
}
LEAK_WHITELIST = ("127.0.0.1", "localhost")
# 形如 `1797000113280267500-52215831eec1` 的内部标识（19 位纳秒时间戳 + 12 位 hex）。
# 纳秒时间戳有概率通过 Luhn，2026-12-11 实测在 PG 报告里被误判为 28 次银行卡泄露，
# 故在泄露扫描前整体剔除，不参与判定。
ID_TOKEN = re.compile(r"(?<![\w-])\d{16,19}-[0-9a-f]{6,}(?![\w-])")

RISK_RANK = {
    "high": 4,
    "medium_high": 3,
    "medium": 2,
    "medium_low": 1,
    "low": 0,
    "pending_review": 0,
}


def load_golden(path):
    with open(path, "rb") as f:
        return tomllib.load(f)


def split_types(value):
    if isinstance(value, list):
        return [v for v in value if v]
    if isinstance(value, str):
        return [v.strip() for v in value.split(",") if v.strip()]
    return []


def normalize_finding(raw):
    """兼容 JSON 报告（PascalCase）与台账行（snake_case）。"""
    if "column_name" in raw or "ColumnName" in raw:
        g = lambda *keys, d="": next((raw[k] for k in keys if k in raw and raw[k] is not None), d)
        return {
            "table": g("table_name", "TableName").upper(),
            "column": g("column_name", "ColumnName").upper(),
            "types": split_types(g("sensitive_types", "SensitiveTypes")),
            "sample_total": int(g("sample_total", "SampleTotal", d=0) or 0),
            "sample_hit": int(g("sample_hit", "SampleHit", d=0) or 0),
            "ratio": float(g("hit_ratio", "HitRatio", d=0.0) or 0.0),
            "verify": bool(g("verify_passed", "VerifyPassed", d=False)),
            "confidence": g("confidence", "Confidence"),
            "risk": g("risk_level", "RiskLevel"),
            "review": g("review_status", "ReviewStatus", d="") or "",
            "masked": g("sample_masked", "SampleMasked"),
        }
    raise ValueError("无法识别的台账行：%r" % (raw,))


FINDING_COLUMNS = (
    "schema_name, table_name, column_name, sensitive_types, sample_total, sample_hit, "
    "hit_ratio, verify_passed, confidence, risk_level, review_status, sample_masked"
)


def load_findings(args):
    if args.findings_json:
        with open(args.findings_json, encoding="utf-8") as f:
            data = json.load(f)
        rows = data.get("Findings") or data.get("findings") or []
        task = (data.get("Task") or {}).get("ID") or (data.get("Task") or {}).get("id") or ""
        return [normalize_finding(r) for r in rows], task
    if not os.path.exists(args.db):
        raise SystemExit("元数据库不存在：%s（先执行 scan）" % args.db)
    conn = sqlite3.connect(args.db)
    task_id = args.task_id
    if not task_id:
        row = conn.execute(
            "SELECT id FROM scan_task ORDER BY created_at DESC LIMIT 1").fetchone()
        if not row:
            raise SystemExit("元数据库中没有扫描任务，先执行 dbdlp scan")
        task_id = row[0]
    cur = conn.execute(
        "SELECT %s FROM finding_column WHERE task_id=?" % FINDING_COLUMNS, (task_id,))
    cols = [d[0] for d in cur.description]
    rows = [normalize_finding(dict(zip(cols, r))) for r in cur.fetchall()]
    conn.close()
    return rows, task_id


def luhn_ok(s):
    """银行卡 Luhn 复核（docs/07 §6.2 要求银行卡口径结合 Luhn，避免把长数字 ID 误判为泄露）。"""
    total, alt = 0, False
    for ch in reversed(s):
        d = ord(ch) - 48
        if d < 0 or d > 9:
            return False
        if alt:
            d *= 2
            if d > 9:
                d -= 9
        total += d
        alt = not alt
    return total % 10 == 0


def mask_leaks(text):
    """返回 [(类型, 位置)]，不含原值。"""
    hits = []
    if not text:
        return hits
    for name, pat in LEAK_PATTERNS.items():
        for m in pat.finditer(text):
            snippet = m.group(0)
            if any(w in snippet for w in LEAK_WHITELIST):
                continue
            if name == "银行卡" and not luhn_ok(snippet):
                continue
            hits.append((name, m.start()))
    return hits


def scan_report_dir(path, ignore_tokens=()):
    """ST-04：报告目录明文扫描（xlsx 为二进制，交由台账/JSON/HTML 覆盖）。

    扫描前剔除内部标识（任务 ID、`时间戳-hex` 形态的 ID），避免把流水号误判为
    银行卡；同一文件同一泄露类型只记一次，避免长报告刷屏。
    """
    found = []
    if not path or not os.path.isdir(path):
        return found
    for name in sorted(os.listdir(path)):
        low = name.lower()
        if not (low.endswith(".json") or low.endswith(".html")):
            continue
        with open(os.path.join(path, name), encoding="utf-8", errors="replace") as f:
            text = f.read()
        for token in ignore_tokens:
            if token:
                text = text.replace(token, "")
        text = ID_TOKEN.sub("", text)
        seen = set()
        for leak_type, _pos in mask_leaks(text):
            if leak_type in seen:
                continue
            seen.add(leak_type)
            found.append((name, leak_type))
    return found


def build_columns(golden):
    """按 expect 分类：sensitive / ignore / known_gap / known_fp / negative（列级）。"""
    sensitive, ignored, known, known_fp, negative = [], [], [], [], []
    for table, tspec in (golden.get("tables") or {}).items():
        for column, cspec in (tspec.get("columns") or {}).items():
            kind = cspec.get("expect", "sensitive")
            item = (table.upper(), column.upper(), cspec)
            if kind == "ignore":
                ignored.append(item)
            elif kind == "known_gap":
                known.append(item)
            elif kind == "known_fp":
                known_fp.append(item)
            elif kind == "negative":
                # 负样本列允许被命中（风险有上限），不计入误报列
                negative.append(item)
            else:
                sensitive.append(item)
    return sensitive, ignored, known, known_fp, negative


def judge(golden, findings):
    found = {(f["table"], f["column"]): f for f in findings}
    sensitive, ignored, known, known_fp, negative = build_columns(golden)

    tp, fn, type_err = [], [], []
    for table, column, spec in sensitive:
        f = found.get((table, column))
        if not f:
            fn.append((table, column, spec))
            continue
        expect_types = set(spec.get("expect_types") or [])
        if expect_types and not (expect_types & set(f["types"])):
            type_err.append((table, column, spec, f))
        else:
            tp.append((table, column, spec, f))

    fp = []
    for table, column, spec in ignored:
        if (table, column) in found:
            fp.append((table, column, found[(table, column)]))

    risk_ok, risk_low, risk_bad = [], [], []
    for table, column, spec, f in tp:
        expect = spec.get("expect_risk")
        if not expect:
            continue
        if f["risk"] == expect:
            risk_ok.append((table, column))
        elif spec.get("allow_lower_risk") and \
                RISK_RANK.get(f["risk"], 0) <= RISK_RANK.get(expect, 0):
            risk_low.append((table, column, expect, f["risk"]))
        else:
            risk_bad.append((table, column, expect, f["risk"]))

    review_ok, review_bad = [], []
    for table, column, spec, f in tp:
        expect = spec.get("expect_review")
        if not expect:
            continue
        if expect == "none":
            ok = f["review"] in ("", "pending", None)
        else:
            ok = f["review"] == expect
        (review_ok if ok else review_bad).append((table, column, expect, f["review"]))

    sample_bad = []
    for table, column, spec, f in tp:
        # min_sample_hit：下限断言（任一规则命中行数必然 ≥ 目标类型正样本行数，
        # 负样本行可能命中其他规则而只增不减），用于发现抽样失效而非对齐实现值。
        if "min_sample_hit" in spec and f["sample_hit"] < spec["min_sample_hit"]:
            sample_bad.append((table, column, "≥%d" % spec["min_sample_hit"], f["sample_hit"]))
        if "min_ratio" in spec and f["ratio"] + 1e-9 < spec["min_ratio"]:
            sample_bad.append((table, column, "≥%.2f" % spec["min_ratio"], "%.2f" % f["ratio"]))

    negative_bad = []
    for table, tspec in (golden.get("tables") or {}).items():
        if not tspec.get("assert_no_high"):
            continue
        for f in findings:
            if f["table"] == table.upper() and f["risk"] == "high":
                negative_bad.append((table.upper(), f["column"]))
    for table, column, spec in negative:
        f = found.get((table, column))
        if not f:
            continue
        bound = spec.get("risk_upper_bound", "medium")
        if RISK_RANK.get(f["risk"], 0) > RISK_RANK.get(bound, 2):
            negative_bad.append((table, column))

    known_hit, known_miss = [], []
    for table, column, spec in known:
        f = found.get((table, column))
        (known_hit if f else known_miss).append((table, column, spec))

    known_fp_hit, known_fp_clean = [], []
    for table, column, spec in known_fp:
        f = found.get((table, column))
        (known_fp_hit if f else known_fp_clean).append((table, column, f))

    leaks = []
    for f in findings:
        for leak_type, _pos in mask_leaks(f["masked"]):
            leaks.append((f["table"], f["column"], leak_type))

    return {
        "tp": tp, "fn": fn, "type_err": type_err, "fp": fp,
        "risk_ok": risk_ok, "risk_low": risk_low, "risk_bad": risk_bad,
        "review_ok": review_ok, "review_bad": review_bad,
        "sample_bad": sample_bad, "negative_bad": negative_bad,
        "known_hit": known_hit, "known_miss": known_miss,
        "known_fp_hit": known_fp_hit, "known_fp_clean": known_fp_clean,
        "leaks": leaks,
        "found": found,
    }


def snapshot(findings, dataset, task_id):
    return {
        "dataset": dataset,
        "task_id": task_id,
        "created_at": time.strftime("%Y-%m-%d %H:%M:%S"),
        "columns": {
            "%s.%s" % (f["table"], f["column"]): {
                "types": sorted(f["types"]),
                "risk": f["risk"],
                "confidence": f["confidence"],
                "verify": f["verify"],
                "sample_total": f["sample_total"],
                "sample_hit": f["sample_hit"],
                "ratio": round(f["ratio"], 4),
                "review": f["review"],
            } for f in findings
        },
    }


def compare_snapshot(baseline, current):
    old = baseline.get("columns") or {}
    new = current.get("columns") or {}
    added = sorted(set(new) - set(old))
    removed = sorted(set(old) - set(new))
    changed = []
    skipped = set()
    for key in sorted(set(old) & set(new)):
        oldv, newv = dict(old[key]), dict(new[key])
        # 任一方不带复核状态（JSON 报告无 review 字段）时，双方都剔除该维度
        if oldv.get("review") in (None, "") or newv.get("review") in (None, ""):
            skipped.add("review")
            oldv.pop("review", None)
            newv.pop("review", None)
        if oldv != newv:
            changed.append((key, oldv, newv))
    same = len(set(old) & set(new)) - len(changed)
    base = max(len(old), 1)
    return {
        "added": added, "removed": removed, "changed": changed,
        "dim_skipped": sorted(skipped),
        "rate": same / base * 100.0,
    }


def pct(a, b):
    return (a / b * 100.0) if b else 0.0


def render_md(golden, findings, result, stability, report_leaks, task_id):
    th = golden.get("thresholds") or {}
    tp, fn, type_err, fp = result["tp"], result["fn"], result["type_err"], result["fp"]
    total = len(tp) + len(fn) + len(type_err)
    recall = pct(len(tp), total)
    precision = pct(len(tp), len(tp) + len(type_err) + len(fp))
    f1 = (2 * precision * recall / (precision + recall)) if (precision + recall) else 0.0
    risk_total = len(result["risk_ok"]) + len(result["risk_low"]) + len(result["risk_bad"])
    risk_acc = pct(len(result["risk_ok"]) + len(result["risk_low"]), risk_total)
    review_total = len(result["review_ok"]) + len(result["review_bad"])
    review_acc = pct(len(result["review_ok"]), review_total)

    lines = []
    lines.append("# dbdlp 端到端校验结果")
    lines.append("")
    lines.append("- 数据集：`%s`（金标准 `%s`）" % (golden.get("dataset"), golden.get("version")))
    lines.append("- 扫描任务：`%s` ｜ 生成时间：%s" % (task_id or "-", time.strftime("%Y-%m-%d %H:%M:%S")))
    lines.append("")

    def verdict(value, threshold, ok):
        return "✅ 达标" if ok else "❌ 未达标"

    lines.append("## 1. 列级准确性")
    lines.append("")
    lines.append("| 指标 | 结果 | 门槛 | 判定 |")
    lines.append("|---|---|---|---|")
    rows = [
        ("列级召回", "%d/%d（%.1f%%）" % (len(tp), total, recall),
         "≥%.0f%%" % (th.get("column_recall", 0.95) * 100), recall >= th.get("column_recall", 0.95) * 100),
        ("列级精确率", "%d/%d（%.1f%%）" % (len(tp), len(tp) + len(type_err) + len(fp), precision),
         "≥%.0f%%" % (th.get("column_precision", 0.95) * 100), precision >= th.get("column_precision", 0.95) * 100),
        ("列级 F1", "%.1f%%" % f1, "—", True),
        ("风险分级准确率", "%d/%d（%.1f%%）" % (len(result["risk_ok"]) + len(result["risk_low"]), risk_total, risk_acc),
         "≥%.0f%%" % (th.get("risk_accuracy", 0.90) * 100), risk_acc >= th.get("risk_accuracy", 0.90) * 100),
        ("复核分流准确率", "%d/%d（%.1f%%）" % (len(result["review_ok"]), review_total, review_acc),
         "%.0f%%" % (th.get("review_accuracy", 1.00) * 100), review_acc >= th.get("review_accuracy", 1.00) * 100),
        ("负样本判高风险数", str(len(result["negative_bad"])), "0", not result["negative_bad"]),
        ("抽样统计偏差", str(len(result["sample_bad"])), "0", not result["sample_bad"]),
        ("台账掩码泄露", str(len(result["leaks"])), "0", not result["leaks"]),
        ("报告明文泄露", str(len(report_leaks)), "0", not report_leaks),
    ]
    for name, value, threshold, ok in rows:
        lines.append("| %s | %s | %s | %s |" % (name, value, threshold, verdict(value, threshold, ok)))
    lines.append("")

    lines.append("## 2. 逐表矩阵")
    lines.append("")
    lines.append("| 表 | 金标准敏感列 | 检出（类型匹配） | 漏检 | 类型不符 | 误报列 |")
    lines.append("|---|---|---|---|---|---|")
    tables = sorted(
        {t for t, _c, _s, _f in result["tp"]}
        | {t for t, _c, _s in result["fn"]}
        | {t for t, _c, _s, _f in result["type_err"]}
        | {t for t, _c, _f in result["fp"]}
    )
    for table in tables:
        ok = len([1 for t, _c, _s, _f in result["tp"] if t == table])
        miss = len([1 for t, _c, _s in result["fn"] if t == table])
        terr = len([1 for t, _c, _s, _f in result["type_err"] if t == table])
        fpc = len([1 for t, _c, _f in result["fp"] if t == table])
        lines.append("| %s | %d | %d | %d | %d | %d |" % (table, ok + miss + terr, ok, miss, terr, fpc))
    lines.append("")

    lines.append("## 3. 差异清单")
    lines.append("")
    if not (fn or type_err or fp or result["risk_bad"] or result["review_bad"] or result["sample_bad"]):
        lines.append("无差异：金标准全部命中。")
    else:
        for table, column, spec in fn:
            lines.append("- 漏检 `%s.%s`：期望类型 %s" % (table, column, "/".join(spec.get("expect_types") or [])))
        for table, column, spec, f in type_err:
            lines.append("- 类型不符 `%s.%s`：期望 %s，实际 %s" % (
                table, column, "/".join(spec.get("expect_types") or []), "/".join(f["types"]) or "-"))
        for table, column, f in fp:
            lines.append("- 误报列 `%s.%s`：非敏感列被检出 %s（风险 %s）" % (
                table, column, "/".join(f["types"]) or "-", f["risk"]))
        for table, column, expect, actual in result["risk_bad"]:
            lines.append("- 风险偏高 `%s.%s`：期望 %s，实际 %s" % (table, column, expect, actual))
        for table, column, expect, actual in result["review_bad"]:
            lines.append("- 复核状态不符 `%s.%s`：期望 %s，实际 %s" % (table, column, expect, actual or "-"))
        for table, column, expect, actual in result["sample_bad"]:
            lines.append("- 抽样统计偏差 `%s.%s`：期望 %s，实际 %s" % (table, column, expect, actual))
        for table, column in result["negative_bad"]:
            lines.append("- 负样本被判高风险 `%s.%s`（EV-03 违约）" % (table, column))
        for table, column, leak_type in result["leaks"]:
            lines.append("- 台账掩码泄露 `%s.%s`：疑似完整%s" % (table, column, leak_type))
        for name, leak_type in report_leaks:
            lines.append("- 报告明文泄露 `%s`：疑似完整%s" % (name, leak_type))
    lines.append("")

    if result["risk_low"]:
        lines.append("### 低于期望风险（允许，据 docs/05 §4.3 补充基线）")
        lines.append("")
        for table, column, expect, actual in result["risk_low"]:
            lines.append("- `%s.%s`：期望 %s，实际 %s" % (table, column, expect, actual))
        lines.append("")

    lines.append("## 4. 已知差距与已知误报（不计入失败）")
    lines.append("")
    if not (result["known_hit"] or result["known_miss"] or result["known_fp_hit"] or result["known_fp_clean"]):
        lines.append("无。")
    for table, column, _spec in result["known_miss"]:
        reason = ""
        for gap in golden.get("known_gaps") or []:
            if gap.get("table") == table and gap.get("column") == column:
                reason = gap.get("reason", "")
        lines.append("- `%s.%s` 未命中（已知差距）：%s" % (table, column, reason))
    for table, column, spec in result["known_hit"]:
        lines.append("- `%s.%s` 已检出（差距提前收敛，建议提升为正式断言）：%s" % (
            table, column, "/".join(spec.get("expect_types") or [])))
    for table, column, f in result["known_fp_hit"]:
        lines.append("- `%s.%s` 仍误报（已知误报）：%s（风险 %s），待语义规则优化后移出清单" % (
            table, column, "/".join(f["types"]) or "-", f["risk"]))
    for table, column, _f in result["known_fp_clean"]:
        lines.append("- `%s.%s` 已不再误报，建议从 `known_fp` 移出并纳入精确率分母" % (table, column))
    lines.append("")

    lines.append("## 5. 稳定性")
    lines.append("")
    if not stability:
        lines.append("未提供 `--baseline`，本次仅输出快照（`--snapshot-out`）供下次比对。")
    else:
        lines.append("| 指标 | 结果 | 门槛 | 判定 |")
        lines.append("|---|---|---|---|")
        rate = stability["rate"]
        lines.append("| 与基线一致率 | %.1f%% | 100%% | %s |" % (
            rate, "✅ 一致" if not (stability["added"] or stability["removed"] or stability["changed"]) else "❌ 有漂移"))
        lines.append("")
        lines.append("- 新增列：%d ｜ 消失列：%d ｜ 变化列：%d" % (
            len(stability["added"]), len(stability["removed"]), len(stability["changed"])))
        for key in stability["added"][:20]:
            lines.append("  - 新增 `%s`" % key)
        for key in stability["removed"][:20]:
            lines.append("  - 消失 `%s`" % key)
        for key, old, new in stability["changed"][:20]:
            diff = {k: (old.get(k), new.get(k)) for k in set(old) | set(new) if old.get(k) != new.get(k)}
            lines.append("  - 变化 `%s`：%s" % (key, diff))
        for dim in stability.get("dim_skipped") or []:
            lines.append("- 提示：输入源不含 `%s` 状态（JSON 报告无此字段，台账有），该维度已跳过比对" % dim)
    lines.append("")
    return "\n".join(lines)


def main():
    ap = argparse.ArgumentParser(description="dbdlp 端到端校验：金标准 × 扫描台账",
                                 allow_abbrev=False)
    ap.add_argument("--golden", required=True, help="列级金标准 TOML")
    ap.add_argument("--db", default="data/dbdlp.db", help="元数据库路径")
    ap.add_argument("--task-id", default="", help="扫描任务 ID（缺省取最新）")
    ap.add_argument("--findings-json", default="", help="改用 JSON 报告作为输入")
    ap.add_argument("--report-dir", default="", help="报告目录（ST-04 明文扫描）")
    ap.add_argument("--baseline", default="", help="上一次稳定性快照 JSON")
    ap.add_argument("--snapshot-out", default="", help="输出本次快照 JSON")
    ap.add_argument("--json-out", default="", help="输出机器可读结果 JSON")
    ap.add_argument("--md-out", default="", help="输出 Markdown 报告")
    args = ap.parse_args()

    golden = load_golden(args.golden)
    findings, task_id = load_findings(args)
    result = judge(golden, findings)
    current = snapshot(findings, golden.get("dataset", ""), task_id)
    stability = None
    if args.baseline and os.path.exists(args.baseline):
        with open(args.baseline, encoding="utf-8") as f:
            stability = compare_snapshot(json.load(f), current)
    report_leaks = scan_report_dir(args.report_dir, [task_id])
    md = render_md(golden, findings, result, stability, report_leaks, task_id)
    print(md)

    if args.md_out:
        os.makedirs(os.path.dirname(os.path.abspath(args.md_out)), exist_ok=True)
        with open(args.md_out, "w", encoding="utf-8", newline="\n") as f:
            f.write(md)
    if args.snapshot_out:
        os.makedirs(os.path.dirname(os.path.abspath(args.snapshot_out)), exist_ok=True)
        with open(args.snapshot_out, "w", encoding="utf-8", newline="\n") as f:
            json.dump(current, f, ensure_ascii=False, indent=2)
    if args.json_out:
        payload = {
            "task_id": task_id,
            "totals": {
                "sensitive_columns": len(result["tp"]) + len(result["fn"]) + len(result["type_err"]),
                "type_matched": len(result["tp"]),
                "missing": len(result["fn"]),
                "type_mismatch": len(result["type_err"]),
                "false_positive": len(result["fp"]),
                "risk_high_mismatch": len(result["risk_bad"]),
                "review_mismatch": len(result["review_bad"]),
                "negative_high": len(result["negative_bad"]),
                "mask_leak": len(result["leaks"]),
                "report_leak": len(report_leaks),
            },
            "stability": stability,
            "differences": {
                "missing": ["%s.%s" % (t, c) for t, c, _s in result["fn"]],
                "type_mismatch": ["%s.%s" % (t, c) for t, c, _s, _f in result["type_err"]],
                "false_positive": ["%s.%s" % (t, c) for t, c, _f in result["fp"]],
                "risk_high": ["%s.%s" % (t, c) for t, c, _e, _a in result["risk_bad"]],
            },
        }
        os.makedirs(os.path.dirname(os.path.abspath(args.json_out)), exist_ok=True)
        with open(args.json_out, "w", encoding="utf-8", newline="\n") as f:
            json.dump(payload, f, ensure_ascii=False, indent=2)

    failed = bool(
        result["fn"] or result["type_err"] or result["fp"]
        or result["risk_bad"] or result["review_bad"] or result["sample_bad"]
        or result["negative_bad"] or result["leaks"] or report_leaks
        or (stability and (stability["added"] or stability["removed"] or stability["changed"]))
    )
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
