#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""测试集 SQL → 多方言目标（SQLite 直写库 / MySQL / PostgreSQL / 达梦 出脚本）。

设计取舍：数据真源仍是 testdata/oracle/dbdlp_testdata_oracle.sql，本脚本只做
「语法降级 + 落库或出脚本」，不复制一份数据定义，避免双份维护漂移。

处理三类 Oracle 专有写法：
  1. PL/SQL 匿名块（DROP 清理、TEXT_LOB 行2 的超长文本生成）→ 跳过，超长文本由
     Python 按同一语义复刻（见 synth_long_text）；
  2. EMPTY_CLOB() → 空串；
  3. INSERT ... SELECT ... CONNECT BY（BIGTABLE 1000 行）→ 按 LEVEL 表达式复刻。

用法：
  # SQLite：直接落库（本机离线端到端）
  python testdata/tools/dataset_to_sql.py --format sqlite --out build/e2e/target.db

  # MySQL / PostgreSQL / 达梦：输出可装载脚本
  python testdata/tools/dataset_to_sql.py --format mysql \
      --out testdata/mysql/dbdlp_testdata_mysql.sql
"""
import argparse
import os
import re
import sqlite3

# README「表与数据总览」的行数，用于装载后自检
EXPECTED_ROWS = {
    "T_DBDLP_TEST_CUSTOMER": 22,
    "T_DBDLP_TEST_PERSON": 22,
    "T_DBDLP_TEST_ENTERPRISE": 22,
    "T_DBDLP_TEST_NETWORK": 22,
    "T_DBDLP_TEST_VEHICLE": 22,
    "T_DBDLP_TEST_TEXT_LOB": 6,
    "T_DBDLP_TEST_NEGATIVE": 20,
    "T_DBDLP_TEST_BIGTABLE": 1000,
}

# TEXT_LOB 行2 的超长文本（复刻 SQL 中 DECLARE 块语义）：
# RPAD(3000) + 自拼一次 + 末尾埋点，总长约 6000+ 字符，用于验证 maxTextLen 截断。
LONG_TEXT_SEED = "这是一段用于撑长的中文业务说明文本，模拟真实系统中的日志或备注内容。"
LONG_TEXT_FILL = "内容含多种信息但不构成完整敏感数据。"
LONG_TEXT_TAIL = "联系人张三，手机13812345678，身份证110101199003071006，请尽快联系。"

SUPPORTED = ("sqlite", "mysql", "pg", "dm")


def rpad(s, width, fill):
    """Oracle RPAD 语义：用 fill 循环填充到 width 个字符。"""
    if len(s) >= width:
        return s[:width]
    need = width - len(s)
    reps = need // len(fill) + 1
    return s + (fill * reps)[:need]


def synth_long_text():
    text = rpad(LONG_TEXT_SEED, 3000, LONG_TEXT_FILL)
    text = text + text
    return text + LONG_TEXT_TAIL


def strip_plsql_blocks(text):
    """去掉 BEGIN/DECLARE ... END; 匿名块（以单独一行 / 结束）。"""
    out, skipping, count = [], False, 0
    for line in text.splitlines():
        s = line.strip()
        if not skipping and (s.upper().startswith("BEGIN") or s.upper().startswith("DECLARE")):
            skipping = True
            count += 1
            continue
        if skipping:
            if s == "/":
                skipping = False
            continue
        out.append(line)
    return "\n".join(out), count


def strip_line_comments(text):
    """去掉整行 `--` 注释（测试集注释均在独立行，值内不含 `--`）。"""
    out = []
    for line in text.splitlines():
        if line.strip().startswith("--"):
            continue
        out.append(line)
    return "\n".join(out)


def split_statements(text):
    """按分号切语句，忽略单引号内的分号。"""
    stmts, buf, in_quote = [], [], False
    i = 0
    while i < len(text):
        ch = text[i]
        if ch == "'":
            if in_quote and i + 1 < len(text) and text[i + 1] == "'":
                buf.append("''")
                i += 2
                continue
            in_quote = not in_quote
            buf.append(ch)
        elif ch == ";" and not in_quote:
            stmt = "".join(buf).strip()
            if stmt:
                stmts.append(stmt)
            buf = []
        else:
            buf.append(ch)
        i += 1
    tail = "".join(buf).strip()
    if tail:
        stmts.append(tail)
    return stmts


def split_top_level(body):
    """按顶层逗号切分（忽略括号内逗号），用于列定义与 VALUES 列表。"""
    parts, buf, depth, in_quote = [], [], 0, False
    i = 0
    while i < len(body):
        ch = body[i]
        if ch == "'":
            if in_quote and i + 1 < len(body) and body[i + 1] == "'":
                buf.append("''")
                i += 2
                continue
            in_quote = not in_quote
            buf.append(ch)
        elif not in_quote and ch == "(":
            depth += 1
            buf.append(ch)
        elif not in_quote and ch == ")":
            depth -= 1
            buf.append(ch)
        elif ch == "," and depth == 0 and not in_quote:
            parts.append("".join(buf).strip())
            buf = []
        else:
            buf.append(ch)
        i += 1
    if "".join(buf).strip():
        parts.append("".join(buf).strip())
    return parts


def convert_value(token):
    t = token.strip()
    if t.upper() == "NULL":
        return None
    if t.upper() in ("EMPTY_CLOB()", "EMPTY_BLOB()"):
        return ""
    if len(t) >= 2 and t[0] == "'" and t[-1] == "'":
        return t[1:-1].replace("''", "'")
    try:
        return int(t)
    except ValueError:
        return t


def parse_schema(text):
    """返回 (tables, inserts, skipped)：tables={name:[(col,is_pk)]}。"""
    tables, inserts, skipped = {}, [], []
    for stmt in split_statements(text):
        m = re.match(r"CREATE\s+TABLE\s+(\w+)\s*\((.*)\)\s*$", stmt, re.S | re.I)
        if m:
            cols = []
            for part in split_top_level(m.group(2)):
                if not part:
                    continue
                up = part.upper()
                if up.startswith("PRIMARY KEY") or up.startswith("CONSTRAINT"):
                    continue
                name = part.split()[0].strip('"')
                cols.append((name, "PRIMARY KEY" in up))
            tables[m.group(1).upper()] = cols
            continue
        m = re.match(r"INSERT\s+INTO\s+(\w+)\s*(?:\(([^)]*)\))?\s*VALUES\s*\((.*)\)\s*$",
                     stmt, re.S | re.I)
        if m:
            table = m.group(1).upper()
            cols = [c.strip() for c in m.group(2).split(",")] if m.group(2) else []
            values = [convert_value(v) for v in split_top_level(m.group(3))]
            inserts.append((table, cols, values))
            continue
        m = re.match(r"INSERT\s+INTO\s+(\w+).*?\bSELECT\b", stmt, re.S | re.I)
        if m:
            inserts.append((m.group(1).upper(), [], "GENERATED"))
            continue
        if stmt.upper().startswith(("COMMENT", "SELECT", "CREATE INDEX", "EXIT", "COMMIT", "CREATE UNIQUE")):
            continue
        skipped.append(stmt.splitlines()[0][:80])
    return tables, inserts, skipped


def column_order(table, cols, tables):
    """显式列名优先；否则取建表顺序。"""
    if cols:
        return [c.upper() for c in cols]
    return [c for c, _ in tables.get(table, [])]


def gen_bigtable_rows():
    rows = []
    for level in range(1, 1001):
        rows.append((
            level,
            "139" + str(10000000 + level).zfill(8),
            "user%d@example.com" % level,
            "10.0.%d.%d" % (level // 256, level % 256),
            "SO2026" + str(level).zfill(10),
            level % 3 + 1,
        ))
    return rows


def load_dataset(sql_path):
    """解析 SQL，返回 (tables, rows_by_table, stats)。"""
    with open(sql_path, encoding="utf-8") as f:
        raw = f.read()
    text, plsql_blocks = strip_plsql_blocks(raw)
    text = strip_line_comments(text)
    tables, inserts, skipped = parse_schema(text)

    rows_by_table = {name: [] for name in tables}
    for table, cols, values in inserts:
        if values == "GENERATED":
            continue
        order = column_order(table, cols, tables)
        if len(order) != len(values):
            raise SystemExit("列数与值数不一致：%s 列=%s 值=%s" % (table, order, values))
        rows_by_table[table].append(values)

    if "T_DBDLP_TEST_BIGTABLE" in rows_by_table:
        rows_by_table["T_DBDLP_TEST_BIGTABLE"] = gen_bigtable_rows()

    if "T_DBDLP_TEST_TEXT_LOB" in rows_by_table:
        updated = []
        for row in rows_by_table["T_DBDLP_TEST_TEXT_LOB"]:
            row = list(row)
            if row and int(row[0]) == 2:
                idx = [c for c, _ in tables["T_DBDLP_TEST_TEXT_LOB"]].index("LONG_TEXT")
                row[idx] = synth_long_text()
            updated.append(row)
        rows_by_table["T_DBDLP_TEST_TEXT_LOB"] = updated

    stats = {"plsql_blocks": plsql_blocks, "skipped": skipped}
    return tables, rows_by_table, stats


def sql_literal(value):
    if value is None:
        return "NULL"
    if isinstance(value, int):
        return str(value)
    return "'" + str(value).replace("'", "''") + "'"


def quote(dialect, name):
    if dialect == "mysql":
        return "`%s`" % name
    return '"%s"' % name


def column_type(dialect, is_pk, is_long):
    if is_pk:
        return {"sqlite": "INTEGER PRIMARY KEY", "mysql": "INT NOT NULL PRIMARY KEY",
                "pg": "INTEGER PRIMARY KEY", "dm": "INT PRIMARY KEY"}[dialect]
    if dialect == "mysql":
        return "LONGTEXT"
    if dialect == "pg":
        return "TEXT"
    if dialect == "dm":
        return "CLOB"
    return "TEXT"


def drop_stmt(dialect, table):
    if dialect == "dm":
        return ("BEGIN\n  EXECUTE IMMEDIATE 'DROP TABLE \"%s\"';\n"
                "EXCEPTION WHEN OTHERS THEN NULL;\nEND;\n/\n" % table)
    return "DROP TABLE IF EXISTS %s;\n" % quote(dialect, table)


def header(dialect, dbname, version_note):
    lines = [
        "-- 由 testdata/tools/dataset_to_sql.py 从 oracle 版测试集生成，勿手工编辑。",
        "-- 方言：%s ｜ 行数自检见脚本输出 ｜ 数据真源：testdata/oracle/dbdlp_testdata_oracle.sql" % dialect,
        "-- %s" % version_note,
        "",
    ]
    if dialect == "mysql":
        lines += ["SET NAMES utf8mb4;",
                  "CREATE DATABASE IF NOT EXISTS `%s` DEFAULT CHARACTER SET utf8mb4;" % dbname,
                  "USE `%s`;" % dbname, ""]
    elif dialect == "pg":
        lines += ["SET client_encoding = 'UTF8';", ""]
    return "\n".join(lines) + "\n"


def render_sql(dialect, tables, rows_by_table, dbname):
    out = [header(dialect, dbname, "生成时间请以文件 mtime 为准")]
    for table, cols in tables.items():
        out.append(drop_stmt(dialect, table))
        defs = []
        for col, is_pk in cols:
            is_long = col in ("LONG_TEXT", "JSON_PAYLOAD", "PLAIN_TEXT", "BUSINESS_SCOPE")
            defs.append("%s %s" % (quote(dialect, col), column_type(dialect, is_pk, is_long)))
        out.append("CREATE TABLE %s (\n  %s\n);\n" % (quote(dialect, table), ",\n  ".join(defs)))
        names = [c for c, _ in cols]
        collist = ", ".join(quote(dialect, c) for c in names)
        for row in rows_by_table.get(table, []):
            vals = ", ".join(sql_literal(v) for v in row)
            out.append("INSERT INTO %s (%s) VALUES (%s);\n" % (quote(dialect, table), collist, vals))
        out.append("\n")
    if dialect == "mysql":
        out.append("COMMIT;\n")
    elif dialect == "dm":
        out.append("COMMIT;\nEXIT;\n")
    return "".join(out)


def write_sqlite(out_path, tables, rows_by_table):
    if os.path.exists(out_path):
        os.remove(out_path)
    conn = sqlite3.connect(out_path)
    cur = conn.cursor()
    for name, cols in tables.items():
        defs = []
        for col, is_pk in cols:
            defs.append('"%s" %s' % (col, column_type("sqlite", is_pk, False)))
        cur.execute('CREATE TABLE "%s" (%s)' % (name, ", ".join(defs)))
    for table, cols in tables.items():
        names = [c for c, _ in cols]
        collist = ", ".join('"%s"' % c for c in names)
        cur.executemany(
            'INSERT INTO "%s" (%s) VALUES (%s)' % (table, collist, ", ".join("?" * len(names))),
            rows_by_table.get(table, []))
    conn.commit()
    conn.close()


def main():
    ap = argparse.ArgumentParser(description="测试集 SQL → SQLite/MySQL/PG/达梦")
    ap.add_argument("--sql", default="testdata/oracle/dbdlp_testdata_oracle.sql",
                    help="Oracle 版测试集 SQL 路径")
    ap.add_argument("--format", default="sqlite", choices=SUPPORTED, help="目标方言")
    ap.add_argument("--out", required=True, help="sqlite 为 .db 路径；其他为 .sql 路径")
    ap.add_argument("--database", default="dbdlp_test", help="MySQL 库名（其他方言忽略）")
    args = ap.parse_args()

    tables, rows_by_table, stats = load_dataset(args.sql)
    os.makedirs(os.path.dirname(os.path.abspath(args.out)), exist_ok=True)

    if args.format == "sqlite":
        write_sqlite(args.out, tables, rows_by_table)
    else:
        with open(args.out, "w", encoding="utf-8", newline="\n") as f:
            f.write(render_sql(args.format, tables, rows_by_table, args.database))

    print("已生成 %s 目标：%s" % (args.format, os.path.abspath(args.out)))
    print("表 %d 张，跳过 PL/SQL 匿名块 %d 个" % (len(tables), stats["plsql_blocks"]))
    if stats["skipped"]:
        print("未识别语句 %d 条：%s" % (len(stats["skipped"]), "; ".join(stats["skipped"][:5])))
    bad = 0
    for name, expect in EXPECTED_ROWS.items():
        actual = len(rows_by_table.get(name, []))
        flag = "OK" if actual == expect else "MISMATCH"
        if actual != expect:
            bad += 1
        print("  %-28s %5d 行（期望 %5d）%s" % (name, actual, expect, flag))
    if bad:
        raise SystemExit("有 %d 张表行数与 testdata/README.md 不一致" % bad)


if __name__ == "__main__":
    main()
