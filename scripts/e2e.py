#!/usr/bin/env python3
"""QueryNest 后端端到端验证脚本（真实 MySQL 8 + MariaDB 11）。

前置条件：
  1. 本机 Docker 中运行两个数据库容器并映射端口：
       MySQL 8  : 127.0.0.1:13306  root / rootpass（含 testdb 库）
       MariaDB  : 127.0.0.1:13307  root / rootpass（含 testdb 库）
  2. 使用干净的数据目录启动 QueryNest（端口 18080）：
       ./querynest --no-browser --port 18080 --data-dir /tmp/querynest-e2e-data
  3. 运行：python3 scripts/e2e.py
脚本会自动从首页 <meta name="app-token"> 读取会话令牌，结束时清理自己创建的连接与数据库。
"""
import json, urllib.request, urllib.error, re, sys, time, threading

BASE = "http://127.0.0.1:18080"
PASS, FAIL = 0, 0
FAILS = []
CONN_IDS = []

def check(name, cond, extra=""):
    global PASS, FAIL
    if cond:
        PASS += 1
        print(f"  PASS  {name}")
    else:
        FAIL += 1
        FAILS.append(f"{name} :: {extra}")
        print(f"  FAIL  {name}  {extra}")

def raw_req(method, path, body=None, headers=None, timeout=60):
    url = BASE + path
    data = None
    hdrs = {"X-App-Token": TOKEN}
    if body is not None:
        data = json.dumps(body).encode()
        hdrs["Content-Type"] = "application/json"
    if headers:
        for k, v in headers.items():
            if v is None:
                hdrs.pop(k, None)
            else:
                hdrs[k] = v
    r = urllib.request.Request(url, data=data, method=method, headers=hdrs)
    try:
        with urllib.request.urlopen(r, timeout=timeout) as resp:
            return resp.status, resp.read(), dict(resp.headers)
    except urllib.error.HTTPError as e:
        return e.code, e.read(), dict(e.headers)

def api(method, path, body=None, headers=None, timeout=60):
    status, raw, hdrs = raw_req(method, path, body, headers, timeout)
    try:
        j = json.loads(raw.decode()) if raw else None
    except Exception:
        j = {"_raw": raw[:500].decode(errors="replace")}
    return status, j

with urllib.request.urlopen(BASE + "/") as r:
    html = r.read().decode()
m = re.search(r'name="app-token" content="([0-9a-f]+)"', html)
TOKEN = m.group(1) if m else ""
print("token len:", len(TOKEN))

# ---------- 1. 安全校验 ----------
print("\n== 1. 本地 API 安全 ==")
st, j = api("GET", "/api/connections", headers={"X-App-Token": None})
check("无令牌访问 API → 401", st == 401 and j["error"]["code"] == "UNAUTHORIZED", f"{st} {j}")
st, j = api("GET", "/api/connections", headers={"X-App-Token": "deadbeef"})
check("错误令牌 → 401", st == 401, f"{st}")
st, j = api("GET", "/api/connections", headers={"Origin": "http://evil.example"})
check("跨站 Origin → 403", st == 403 and j["error"]["code"] == "FORBIDDEN_ORIGIN", f"{st} {j}")
st, j = api("GET", "/api/connections", headers={"Sec-Fetch-Site": "cross-site"})
check("Sec-Fetch-Site cross-site → 403", st == 403, f"{st}")
st, raw, _ = raw_req("GET", "/", headers={"Host": "evil.example:18080"})
check("DNS Rebinding Host → 403", st == 403, f"{st}")
st, j = api("GET", "/api/meta")
check("同源带令牌可访问", st == 200 and j.get("version") == "0.1.0", f"{st} {j}")
_, raw, hdrs = raw_req("GET", "/")
csp = hdrs.get("Content-Security-Policy", "")
check("安全响应头存在", "default-src 'self'" in csp and hdrs.get("X-Frame-Options") == "DENY", csp)
st, j = api("POST", "/api/connections", {"name": "x", "host": "127.0.0.1", "port": 13306, "user": "root", "password": "p", "accessMode": "superuser"})
check("非法权限模式被拒绝", st == 400, f"{st} {j}")

# ---------- 2. 数据源管理 ----------
print("\n== 2. 数据源管理 ==")
def mkconn(name, port, mode, password="rootpass", user="root", host="127.0.0.1", db=""):
    st, j = api("POST", "/api/connections", {
        "name": name, "host": host, "port": port, "user": user, "password": password,
        "database": db, "charset": "utf8mb4", "connectTimeout": 5, "accessMode": mode})
    if st == 201:
        CONN_IDS.append(j["connection"]["id"])
    return st, j

st, j = mkconn("MySQL-Admin", 13306, "admin")
check("创建 admin 连接 201", st == 201, f"{st} {j}")
ADMIN_MYSQL = j["connection"]["id"]
check("返回不含密码字段", "password" not in j["connection"] and j["connection"]["hasPassword"] is True, str(j["connection"].keys()))
st, j = mkconn("MySQL-Readonly", 13306, "readonly")
RO_MYSQL = j["connection"]["id"]
st, j = mkconn("MySQL-Normal", 13306, "normal")
NORMAL_MYSQL = j["connection"]["id"]
st, j = mkconn("MariaDB-Admin", 13307, "admin")
ADMIN_MARIA = j["connection"]["id"]
st, j = mkconn("Bad", 13306, "readonly", password="wrongpass")
BAD_ID = j["connection"]["id"]
st, j = api("POST", "/api/connections/test", {"host": "127.0.0.1", "port": 13306, "user": "root", "password": "wrongpass"})
check("测试错误密码 → ok=false 且有可读信息", st == 200 and j["ok"] is False and "1045" in j["message"], f"{st} {j}")
st, j = api("POST", "/api/connections/test", {"host": "127.0.0.1", "port": 13306, "user": "root", "password": "rootpass"})
check("测试正确连接 → ok=true 且返回版本", st == 200 and j["ok"] is True and "8.0" in j["version"], f"{st} {j}")
st, j = api("POST", "/api/connections/test", {"id": ADMIN_MYSQL, "host": "127.0.0.1", "port": 13306, "user": "root", "password": "", "name": "x"})
check("编辑态测试可复用已存密码", st == 200 and j["ok"] is True, f"{st} {j}")
st, j = api("POST", f"/api/connections/{ADMIN_MYSQL}/ping")
check("ping 已保存连接", st == 200 and j["ok"] is True, f"{st} {j}")
st, j = api("DELETE", f"/api/connections/{BAD_ID}")
check("删除连接", st == 200 and j["ok"] is True, f"{st} {j}")
CONN_IDS.remove(BAD_ID)
st, j = api("GET", "/api/connections")
conns = j["connections"]
check("连接列表数量与内容（无密码）", st == 200 and len(conns) == 4 and all("password" not in c for c in conns), f"{len(conns)}")
st, j = api("PUT", f"/api/connections/{RO_MYSQL}", {
    "name": "MySQL-Readonly", "host": "127.0.0.1", "port": 13306, "user": "root",
    "password": "", "database": "", "charset": "utf8mb4", "connectTimeout": 5, "accessMode": "readonly"})
check("编辑连接（密码留空不改）", st == 200 and j["connection"]["hasPassword"] is True, f"{st} {j}")
st, j = api("PUT", f"/api/connections/{NORMAL_MYSQL}", {
    "name": "MySQL-普通权限", "host": "127.0.0.1", "port": 13306, "user": "root",
    "password": "", "database": "", "charset": "utf8mb4", "connectTimeout": 5, "accessMode": "normal"})
check("编辑连接改名保持权限", st == 200 and j["connection"]["name"] == "MySQL-普通权限" and j["connection"]["accessMode"] == "normal", f"{st} {j}")
st, j = api("PUT", f"/api/connections/{NORMAL_MYSQL}", {
    "name": "MySQL-普通权限", "host": "127.0.0.1", "port": 13306, "user": "root",
    "password": "", "clearPassword": True, "charset": "utf8mb4", "accessMode": "normal"})
check("清除密码后 hasPassword=false", st == 200 and j["connection"]["hasPassword"] is False, f"{st} {j}")
st, j = api("POST", f"/api/connections/{NORMAL_MYSQL}/ping")
check("清除密码后连接失败（无密码无法认证）", st == 200 and j["ok"] is False, f"{st} {j}")
st, j = api("PUT", f"/api/connections/{NORMAL_MYSQL}", {
    "name": "MySQL-普通权限", "host": "127.0.0.1", "port": 13306, "user": "root",
    "password": "rootpass", "charset": "utf8mb4", "accessMode": "normal"})
check("重新设置密码恢复可用", st == 200 and j["connection"]["hasPassword"] is True, f"{st} {j}")

# ---------- 3. 数据库管理 ----------
print("\n== 3. 数据库管理 ==")
st, j = api("GET", f"/api/connections/{ADMIN_MYSQL}/databases")
check("列出数据库与版本", st == 200 and "8.0" in j["version"] and any(d["name"] == "testdb" for d in j["databases"]), f"{st} {str(j)[:200]}")
st, j = api("POST", f"/api/connections/{RO_MYSQL}/databases", {"name": "gd_ro_try"})
check("只读连接建库 → 403", st == 403 and j["error"]["code"] == "PERMISSION_DENIED", f"{st} {j}")
st, j = api("POST", f"/api/connections/{NORMAL_MYSQL}/databases", {"name": "gd_normal_try"})
check("普通连接建库 → 403", st == 403, f"{st} {j}")
st, j = api("POST", f"/api/connections/{ADMIN_MYSQL}/databases", {"name": "gd_test", "charset": "utf8mb4", "collation": "utf8mb4_general_ci"})
check("admin 建库成功并返回 SQL", st == 200 and j["ok"] and "CREATE DATABASE `gd_test`" in j["sql"], f"{st} {j}")
st, j = api("GET", f"/api/connections/{ADMIN_MYSQL}/databases/gd_test/info")
check("库信息 charset/collation/DDL", st == 200 and j["info"]["charset"] == "utf8mb4" and "CREATE DATABASE" in j["ddl"], f"{st} {str(j)[:200]}")
st, j = api("DELETE", f"/api/connections/{ADMIN_MYSQL}/databases/gd_test?confirm=wrong")
check("删库 confirm 不一致 → 400", st == 400, f"{st} {j}")
st, j = api("DELETE", f"/api/connections/{ADMIN_MYSQL}/databases/mysql?confirm=mysql")
check("禁止删除系统库", st == 400 and "系统数据库" in j["error"]["message"], f"{st} {j}")

# ---------- 4. 数据表结构与 DDL ----------
print("\n== 4. 数据表结构与 DDL ==")
DB = "gd_test"
def tpath(suffix, conn=None, db=DB):
    return f"/api/connections/{conn or ADMIN_MYSQL}/databases/{db}/tables{suffix}"
def objs(conn=None, db=DB):
    return api("GET", f"/api/connections/{conn or ADMIN_MYSQL}/databases/{db}/objects")

table_def = {
    "name": "users", "comment": "用户表",
    "columns": [
        {"name": "id", "type": "int", "notNull": True, "defaultMode": "none", "autoIncrement": True, "comment": "主键"},
        {"name": "name", "type": "varchar(50)", "notNull": True, "defaultMode": "none", "comment": "姓名"},
        {"name": "email", "type": "varchar(100)", "notNull": False, "defaultMode": "null"},
        {"name": "age", "type": "int", "notNull": False, "defaultMode": "value", "defaultValue": "18"},
        {"name": "avatar", "type": "blob", "notNull": False, "defaultMode": "null"},
        {"name": "profile", "type": "json", "notNull": False, "defaultMode": "null"},
        {"name": "created_at", "type": "datetime", "notNull": True, "defaultMode": "expr", "defaultValue": "CURRENT_TIMESTAMP"},
        {"name": "score", "type": "decimal(10,2)", "notNull": False, "defaultMode": "value", "defaultValue": "0.00"},
    ],
    "indexes": [
        {"name": "PRIMARY", "primary": True, "columns": [{"name": "id"}]},
        {"name": "uk_email", "unique": True, "columns": [{"name": "email"}]},
        {"name": "idx_name_age", "columns": [{"name": "name"}, {"name": "age"}]},
    ],
}
st, j = api("POST", f"/api/connections/{NORMAL_MYSQL}/databases/{DB}/tables?preview=1", table_def)
check("普通模式建表 → 403", st == 403, f"{st} {j}")
st, j = api("POST", tpath("?preview=1"), table_def)
check("建表预览返回 SQL 未执行", st == 200 and j["executed"] is False and "CREATE TABLE `gd_test`.`users`" in j["sql"][0], f"{st} {str(j)[:300]}")
st, j = objs()
check("预览后表未被创建", st == 200 and len(j["tables"]) == 0, f"{st} {j}")
st, j = api("POST", tpath(""), table_def)
check("admin 执行建表", st == 200 and j["executed"] is True, f"{st} {str(j)[:300]}")
st, j = api("GET", tpath(""))
check("GET /tables 返回对象列表含 users", st == 200 and len(j["tables"]) == 1 and j["tables"][0]["name"] == "users", f"{st} {j}")
st, j = api("GET", tpath("/users/structure"))
check("表结构：字段/主键/索引/DDL", st == 200 and len(j["columns"]) == 8 and j["primaryKey"] == ["id"] and j["autoIncrement"] == "id" and len(j["indexes"]) == 3 and "CREATE TABLE" in j["ddl"] and j["comment"] == "用户表", f"{st} {str(j)[:300]}")
col_types = {c["name"]: c["type"] for c in j["columns"]}
check("字段类型正确", col_types.get("name") == "varchar(50)" and col_types.get("score") == "decimal(10,2)", str(col_types))
idx_names = sorted(i["name"] for i in j["indexes"])
check("索引名称正确", idx_names == ["PRIMARY", "idx_name_age", "uk_email"], str(idx_names))

ops = [
    {"action": "add_column", "column": {"name": "nickname", "type": "varchar(30)", "notNull": False, "defaultMode": "null", "after": "name", "comment": "昵称"}},
    {"action": "modify_column", "originalName": "nickname", "column": {"name": "nick", "type": "varchar(40)", "notNull": False, "defaultMode": "value", "defaultValue": "n/a", "after": "name", "comment": "昵称2"}},
    {"action": "add_index", "index": {"name": "idx_nick", "columns": [{"name": "nick"}]}},
    {"action": "drop_index", "name": "idx_name_age"},
    {"action": "comment", "comment": "用户表（改）"},
    {"action": "rename_table", "newName": "users_tmp"},
]
st, j = api("POST", tpath("/users/alter?preview=1"), {"ops": ops})
check("alter 预览返回 6 条 SQL 且未执行", st == 200 and j["executed"] is False and len(j["sql"]) == 6 and "CHANGE COLUMN `nickname` `nick`" in j["sql"][1] and "ADD COLUMN `nickname`" in j["sql"][0] and "ADD INDEX `idx_nick`" in j["sql"][2], f"{st} {str(j)[:400]}")
st, j = api("GET", tpath("/users/structure"))
check("预览不改变结构", st == 200 and "nickname" not in [c["name"] for c in j["columns"]] and j["comment"] == "用户表", "")
st, j = api("POST", tpath("/users/alter"), {"ops": ops})
check("alter 执行成功", st == 200 and j["executed"] is True, f"{st} {str(j)[:300]}")
st, j = api("GET", tpath("/users_tmp/structure"))
st2, j2 = api("GET", tpath("/users/structure"))
check("rename 后旧表名不存在", st2 == 400 and "不存在" in j2["error"]["message"], f"{st2} {j2}")
check("alter 后新表结构正确", st == 200 and "nick" in [c["name"] for c in j["columns"]] and "nickname" not in [c["name"] for c in j["columns"]] and "idx_name_age" not in [i["name"] for i in j["indexes"]] and "idx_nick" in [i["name"] for i in j["indexes"]] and j["comment"] == "用户表（改）", f"{st} {[c['name'] for c in j.get('columns', [])]}")
st, j = api("POST", tpath("/users_tmp/alter"), {"ops": [{"action": "rename_table", "newName": "users"}, {"action": "drop_column", "name": "nick"}]})
check("rename 回 users 并删列", st == 200 and j["executed"] is True, f"{st} {j}")
st, j = api("GET", tpath("/users/structure"))
check("删列后字段恢复 8 列", st == 200 and len(j["columns"]) == 8 and "nick" not in [c["name"] for c in j["columns"]], f"{st}")
# 注入类
for op, why in [
    ({"action": "add_column", "column": {"name": "x", "type": "int; DROP TABLE users", "notNull": False}}, "列类型注入"),
    ({"action": "modify_column", "column": {"name": "age", "type": "int", "notNull": False, "defaultMode": "expr", "defaultValue": "SLEEP(1)"}}, "默认值表达式注入"),
    ({"action": "add_column", "column": {"name": "c1", "type": "int", "notNull": False, "defaultMode": "null", "after": "不存在`列"}}, "位置列通过 DDL 执行时由 DB 拒绝"),
]:
    st, j = api("POST", tpath("/users/alter?preview=1"), {"ops": [op]})
    if why == "位置列通过 DDL 执行时由 DB 拒绝":
        check("after 列名被安全引用（预览 SQL 使用反引号）", st == 200 and "AFTER `不存在``列`" in j["sql"][0], f"{st} {j}")
    else:
        check(f"{why}被拒绝", st == 400, f"{st} {j}")
st, j = api("POST", tpath("/users/alter?preview=1"), {"ops": [{"action": "add_index", "index": {"name": "bad", "columns": [{"name": "a) , DROP TABLE x --"}]}}]})
check("索引列名被反引号安全转义", st == 200 and "`a) , DROP TABLE x --`" in j["sql"][0], f"{st} {str(j)[:200]}")
st, j = api("POST", tpath("/users/alter"), {"ops": [{"action": "rename_table", "newName": "users"}]})
check("改名为同名表被拒绝", st == 400, f"{st} {j}")

# ---------- 5. DML ----------
print("\n== 5. 数据记录 DML ==")
def rows_api(suffix, method="POST", body=None, conn=None):
    return api(method, tpath(f"/users{suffix}", conn), body)

st, j = rows_api("/rows", "POST", {"values": {"name": {"set": True, "value": "x"}}}, conn=RO_MYSQL)
check("只读连接新增记录 → 403", st == 403, f"{st} {j}")
st, j = rows_api("/rows/query", "POST", {}, conn=RO_MYSQL)
check("只读连接查询数据 → 200", st == 200 and "rows" in j, f"{st} {str(j)[:200]}")

st, j = rows_api("/rows", "POST", {"values": {
    "name": {"set": True, "value": "Alice"}, "email": {"set": True, "value": "alice@example.com"},
    "age": {"set": True, "value": "30"}, "avatar": {"set": True, "null": True},
    "profile": {"set": True, "value": '{"city":"Shanghai","tags":["a","b"]}'}, "score": {"set": True, "value": "88.50"}}}, conn=NORMAL_MYSQL)
check("普通模式插入记录（id/created_at 走默认）", st == 200 and j["lastInsertId"] == 1, f"{st} {j}")
st, j = rows_api("/rows", "POST", {"values": {"name": {"set": True, "value": "Bob"}, "email": {"set": True, "value": "bob@example.com"}, "age": {"set": True, "null": True}}})
check("插入第二行（age NULL）", st == 200 and j["lastInsertId"] == 2, f"{st} {j}")
st, j = rows_api("/rows", "POST", {"values": {"name": {"set": True, "value": "Bin"}, "avatar": {"set": True, "value": "raw-bytes-test"}}})
check("插入含二进制字符串的行", st == 200 and j["lastInsertId"] == 3, f"{st} {j}")
st, j = rows_api("/rows", "POST", {"values": {"name": {"set": True, "value": "Dup"}, "email": {"set": True, "value": "alice@example.com"}}})
check("唯一索引冲突返回可读 DB 错误", st == 400 and "1062" in j["error"]["message"], f"{st} {j}")
st, j = rows_api("/rows", "POST", {"values": {"name": {"set": True, "value": ""}}})
check("NOT NULL 但无默认值：空字符串可插入", st == 200, f"{st} {j}")
LAST_EMPTY = j.get("lastInsertId")
st, j = rows_api("/rows", "POST", {"values": {"id": {"set": True, "value": "100"}, "name": {"set": True, "value": "Hundred"}}})
check("显式指定主键可插入", st == 200, f"{st} {j}")
st, j = rows_api("/rows", "POST", {"values": {"id": {"set": True, "value": "101"}}})
check("缺少 NOT NULL 无默认列 → 可读错误 1364", st == 400 and "1364" in j["error"]["message"], f"{st} {j}")

st, j = rows_api("/rows/query", "POST", {"page": 1, "pageSize": 10})
check("分页查询 total=5 且含列元数据", st == 200 and j["total"] == 5 and len(j["rows"]) == 5 and j["hasPrimaryKey"] is True and len(j["columns"]) == 8, f"{st} {str(j)[:300]}")
rows = [dict(zip([c["name"] for c in j["columns"]], r)) for r in j["rows"]]
row_alice = next(r for r in rows if r["name"] == "Alice")
row_bin = next(r for r in rows if r["name"] == "Bin")
check("NULL 以 null 返回（avatar）", row_alice["avatar"] is None and row_alice["age"] == 30, str(row_alice))
check("JSON 列以字符串返回", row_alice["profile"] == '{"city": "Shanghai", "tags": ["a", "b"]}', str(row_alice["profile"]))
check("BLOB 列返回 $binary 对象", isinstance(row_bin["avatar"], dict) and row_bin["avatar"]["$binary"] == "0x" + "raw-bytes-test".encode().hex().upper() and row_bin["avatar"]["$size"] == 14, str(row_bin["avatar"]))

st, j = rows_api("/rows/query", "POST", {"filters": [{"column": "name", "op": "like", "value": "ali"}]})
check("LIKE 筛选", st == 200 and j["total"] == 1 and j["rows"][0][1] == "Alice", f"{st} {j.get('total')}")
st, j = rows_api("/rows/query", "POST", {"filters": [{"column": "age", "op": "is null", "value": ""}]})
check("IS NULL 筛选", st == 200 and j["total"] == 1 and j["rows"][0][1] == "Bob", f"{st} {j.get('total')}")
st, j = rows_api("/rows/query", "POST", {"filters": [{"column": "id", "op": "in", "value": "1, 3"}]})
check("IN 筛选", st == 200 and j["total"] == 2, f"{st} {j.get('total')}")
st, j = rows_api("/rows/query", "POST", {"filters": [{"column": "age", "op": "between", "value": "20", "value2": "40"}]})
check("BETWEEN 筛选", st == 200 and j["total"] == 1, f"{st} {j.get('total')}")
st, j = rows_api("/rows/query", "POST", {"search": "bob"})
check("全局搜索", st == 200 and j["total"] == 1 and j["rows"][0][1] == "Bob", f"{st} {j.get('total')}")
st, j = rows_api("/rows/query", "POST", {"sort": [{"column": "name", "desc": True}], "page": 1, "pageSize": 2})
check("排序+分页 pageSize=2", st == 200 and len(j["rows"]) == 2 and [r[1] for r in j["rows"]] == ["Hundred", "Bob"] and j["total"] == 5, f"{st} {str(j.get('rows'))[:200]}")
st, j = rows_api("/rows/query", "POST", {"filters": [{"column": "name", "op": "=", "value": "100%_x"}]})
check("LIKE 通配符转义：精确匹配不到", st == 200 and j["total"] == 0, f"{st} {j.get('total')}")
st, j = rows_api("/rows/query", "POST", {"filters": [{"column": "name; DROP TABLE users", "op": "=", "value": "x"}]})
check("筛选列名不存在被拒绝", st == 400, f"{st} {j}")
st, j = rows_api("/rows/query", "POST", {"filters": [{"column": "name", "op": "= 1 OR 1=1 --", "value": "x"}]})
check("非法操作符被拒绝", st == 400, f"{st} {j}")

# 主键定位更新
old_row = row_alice
st, j = rows_api("/rows", "PUT", {"old": old_row, "changes": {"name": {"set": True, "value": "Alicia"}, "age": {"set": True, "null": True}, "email": {"set": False}}})
check("主键定位更新", st == 200 and j["affected"] == 1, f"{st} {j}")
st, j = rows_api("/rows/query", "POST", {"filters": [{"column": "id", "op": "=", "value": "1"}]})
r1 = dict(zip([c["name"] for c in j["columns"]], j["rows"][0]))
check("更新结果正确（name 变、age NULL、email 未变）", r1["name"] == "Alicia" and r1["age"] is None and r1["email"] == "alice@example.com", str(r1))
st, j = rows_api("/rows", "PUT", {"old": {"id": 999}, "changes": {"name": {"set": True, "value": "Ghost"}}})
check("主键不匹配时更新失败", st == 400 and "未找到唯一匹配" in j["error"]["message"], f"{st} {j}")
st, j = rows_api("/rows", "PUT", {"old": row_alice, "changes": {"name": {"set": True, "value": "Alicia"}}})
check("旧值已过时但主键仍命中 → 更新成功", st == 200, f"{st} {j}")

# 复制记录
st, j = rows_api("/rows", "POST", {"values": {"name": {"set": True, "value": "Clone"}}})
clone_id = j["lastInsertId"]
st, j = rows_api("/rows/query", "POST", {"filters": [{"column": "id", "op": "=", "value": str(clone_id)}]})
clone_row = dict(zip([c["name"] for c in j["columns"]], j["rows"][0]))
st, j = rows_api("/rows/duplicate", "POST", {"row": clone_row})
check("复制记录成功（自增主键排除、NULL email 不冲突）", st == 200 and j["lastInsertId"] > clone_id, f"{st} {j}")
dup_id = j.get("lastInsertId")
st, j = rows_api("/rows/query", "POST", {"filters": [{"column": "id", "op": "=", "value": "1"}]})
alice_row = dict(zip([c["name"] for c in j["columns"]], j["rows"][0]))
st, j = rows_api("/rows/duplicate", "POST", {"row": alice_row})
check("复制含唯一索引重复值 → 1062 可读错误", st == 400 and "1062" in j["error"]["message"], f"{st} {j}")

# 删除
st, j = rows_api("/rows/query", "POST", {})
before = j["total"]
rows = [dict(zip([c["name"] for c in j["columns"]], r)) for r in j["rows"]]
clone_rows = [r for r in rows if r["id"] == dup_id]
st, j = rows_api("/rows", "DELETE", {"rows": clone_rows})
check("单条删除", st == 200 and j["deleted"] == 1, f"{st} {j}")
st, j = rows_api("/rows/query", "POST", {})
check("删除后总数减 1", st == 200 and j["total"] == before - 1, f"{st} {j.get('total')} vs {before-1}")
st, j = rows_api("/rows", "DELETE", {"rows": [clone_rows[0]]})
check("删除不存在的记录 → 回滚报错", st == 400, f"{st} {j}")
st, j = rows_api("/rows", "DELETE", {"rows": [rows[0], rows[1]]})
check("批量删除 2 条", st == 200 and j["deleted"] == 2, f"{st} {j}")

# 导出 CSV
st, raw, hdrs = raw_req("POST", tpath("/users/rows/export"), {"sort": [{"column": "id"}]})
text = raw.decode("utf-8-sig")
lines = [l for l in text.splitlines() if l]
check("CSV 导出含表头与数据行", st == 200 and hdrs.get("Content-Type", "").startswith("text/csv") and lines[0].startswith("id,name,email") and len(lines) >= 2, f"{st} {text[:200]!r}")
check("CSV 导出带 UTF-8 BOM", raw[:3] == b"\xef\xbb\xbf", str(raw[:8]))

# ---------- 6. 无主键表 ----------
print("\n== 6. 无主键表安全处理 ==")
log_def = {"name": "audit_log", "columns": [
    {"name": "msg", "type": "varchar(50)", "notNull": False, "defaultMode": "null"},
    {"name": "lvl", "type": "int", "notNull": False, "defaultMode": "null"}], "indexes": []}
st, j = api("POST", tpath(""), log_def)
check("创建无主键表", st == 200, f"{st} {j}")
st, j = api("POST", tpath("/audit_log/rows"), {"values": {"msg": {"set": True, "value": "a"}, "lvl": {"set": True, "value": "1"}}})
st, j = api("POST", tpath("/audit_log/rows"), {"values": {"msg": {"set": True, "value": "b"}, "lvl": {"set": True, "null": True}}})
st, j = api("POST", tpath("/audit_log/rows/query"), {})
check("无主键表查询 hasPrimaryKey=false", st == 200 and j["hasPrimaryKey"] is False and j["total"] == 2, f"{st} {str(j)[:200]}")
rws = [dict(zip([c["name"] for c in j["columns"]], r)) for r in j["rows"]]
row_a = next(r for r in rws if r["msg"] == "a")
st, j = api("PUT", tpath("/audit_log/rows"), {"old": row_a, "changes": {"msg": {"set": True, "value": "a2"}}})
check("无主键表整行匹配更新", st == 200 and j["affected"] == 1, f"{st} {j}")
st, j = api("POST", tpath("/audit_log/rows/query"), {})
rws = [dict(zip([c["name"] for c in j["columns"]], r)) for r in j["rows"]]
check("无主键表更新生效", any(r["msg"] == "a2" for r in rws), str(rws))
old_a = dict(next(r for r in rws if r["msg"] == "a2"))
st, j = api("DELETE", tpath("/audit_log/rows"), {"rows": [old_a]})
check("无主键表整行匹配删除", st == 200 and j["deleted"] == 1, f"{st} {j}")
st, j = api("DELETE", tpath("/audit_log/rows"), {"rows": [old_a]})
check("无主键表删除已不存在记录 → 回滚报错", st == 400, f"{st} {j}")
st, j = api("POST", tpath("/audit_log/rows"), {"values": {"msg": {"set": True, "value": "b"}, "lvl": {"set": True, "null": True}}})
st, j = api("POST", tpath("/audit_log/rows/query"), {})
rws = [dict(zip([c["name"] for c in j["columns"]], r)) for r in j["rows"]]
check("无主键表重复行总数 2", len(rws) == 2 and all(r["msg"] == "b" for r in rws), str(rws))
st, j = api("PUT", tpath("/audit_log/rows"), {"old": rws[0], "changes": {"lvl": {"set": True, "value": "9"}}})
check("无主键表存在重复行时更新仅影响 1 行", st == 200 and j["affected"] == 1, f"{st} {j}")
st, j = api("POST", tpath("/audit_log/rows/query"), {})
rws = [dict(zip([c["name"] for c in j["columns"]], r)) for r in j["rows"]]
check("重复行表更新后一条 lvl=9、一条 NULL", len(rws) == 2 and sorted(str(r["lvl"]) for r in rws) == ["9", "None"], str(rws))

# ---------- 7. SQL 工作台 ----------
print("\n== 7. SQL 工作台 ==")
def q(conn, sql, database="gd_test", maxRows=0, timeoutMs=0, queryId=""):
    body = {"connectionId": conn, "database": database, "sql": sql}
    if maxRows: body["maxRows"] = maxRows
    if timeoutMs: body["timeoutMs"] = timeoutMs
    if queryId: body["queryId"] = queryId
    return api("POST", "/api/query", body, timeout=120)

st, j = q(ADMIN_MYSQL, "SELECT 1 AS a, 'x' AS b, NULL AS c; SELECT * FROM users ORDER BY id LIMIT 2")
check("工作台多语句返回两个结果", st == 200 and len(j["results"]) == 2, f"{st} {str(j)[:300]}")
check("结果列/行/耗时/消息正确", j["results"][0]["columns"][0]["name"] == "a" and j["results"][0]["rows"] == [[1, "x", None]] and j["results"][0]["elapsedMs"] >= 0 and "返回" in j["results"][0]["message"] and j["results"][1]["rowCount"] == 2, str(j["results"][0])[:200])
st, j = q(ADMIN_MYSQL, "SELECT * FROM no_such_table_xyz")
check("错误 SQL 返回可读错误 1146", st == 200 and j["error"]["code"] == "DB_ERROR" and "1146" in j["error"]["message"], f"{st} {j}")
st, j = q(ADMIN_MYSQL, "UPDATE users SET score = score WHERE id = -1; SELECT ROW_COUNT() AS rc")
check("工作台 DML 影响行数", st == 200 and j.get("error") is None and j["results"][0]["kind"] == "exec" and j["results"][0]["affected"] == 0, f"{st} {str(j)[:300]}")
st, j = q(ADMIN_MYSQL, "SELECT * FROM information_schema.COLUMNS", maxRows=40)
check("结果集截断（maxRows=40 → truncated）", st == 200 and j["results"][0]["rowCount"] == 40 and j["results"][0]["truncated"] is True, f"{st} {j['results'][0].get('rowCount')} {j['results'][0].get('truncated')}")
# 超时
t0 = time.time()
st, j = q(ADMIN_MYSQL, "SELECT SLEEP(6)", timeoutMs=1500)
dt = time.time() - t0
check("查询超时自动取消", st == 200 and j["error"] and j["error"]["code"] == "QUERY_TIMEOUT" and dt < 4.5, f"{st} {j.get('error')} dt={dt:.2f}")
# 取消
res_holder = {}
def run_long():
    res_holder["r"] = q(ADMIN_MYSQL, "SELECT SLEEP(12)", timeoutMs=30000, queryId="q-cancel-1")
th = threading.Thread(target=run_long); t0 = time.time(); th.start()
time.sleep(1.0)
st, j = api("POST", "/api/query/cancel", {"queryId": "q-cancel-1"})
st2, j2 = api("POST", "/api/query/cancel", {"queryId": "no-such"})
check("取消接口返回 canceled=true/false", st == 200 and j["canceled"] is True and st2 == 200 and j2["canceled"] is False, f"{st} {j} {st2} {j2}")
th.join(timeout=15)
dt = time.time() - t0
rj = res_holder["r"][1]
check("取消后查询快速返回 QUERY_CANCELED", res_holder["r"][0] == 200 and rj.get("canceled") is True and rj["error"]["code"] == "QUERY_CANCELED" and dt < 5, f"{rj.get('error')} dt={dt:.2f}")
# 取消后服务仍可用
st, j = q(ADMIN_MYSQL, "SELECT 42 AS answer")
check("取消后连接池可继续使用", st == 200 and j["results"][0]["rows"] == [[42]], f"{st} {str(j)[:200]}")

# 权限（工作台路径）
st, j = q(RO_MYSQL, "SELECT COUNT(*) FROM users")
check("只读：SELECT 允许", st == 200 and j.get("error") is None, f"{st} {j}")
for sql, label in [
    ("INSERT INTO users (name) VALUES ('hack')", "只读：INSERT"),
    ("DELETE FROM users", "只读：DELETE"),
    ("/* SELECT */ DROP TABLE users", "只读：注释混淆 DROP"),
    ("WITH a AS (SELECT 1) DELETE FROM users WHERE id=1", "只读：CTE DELETE"),
    ("SELECT 1; DROP TABLE users", "只读：多语句夹带 DROP"),
    ("CREATE TABLE hack (id int)", "只读：CREATE TABLE"),
    ("SELECT * FROM users INTO OUTFILE '/tmp/x'", "只读：INTO OUTFILE"),
    ("SELECT * FROM users FOR UPDATE", "只读：FOR UPDATE"),
    ("CALL some_proc()", "只读：CALL"),
    ("SET @a = 1", "只读：SET"),
    ("GRANT ALL ON *.* TO 'x'@'%'", "只读：GRANT"),
    ("CREATE PROCEDURE p() BEGIN DELETE FROM users; END", "只读：存储过程"),
    ("/*!50000 DROP TABLE users */", "只读：条件注释 DROP"),
]:
    st, j = q(RO_MYSQL, sql)
    check(f"{label} → 403", st == 403 and j["error"]["code"] == "PERMISSION_DENIED", f"{st} {j}")
st, j = q(NORMAL_MYSQL, "INSERT INTO users (name, email) VALUES ('normal_ok', 'normal_ok@example.com')")
check("普通：INSERT 允许", st == 200 and j.get("error") is None and j["results"][0]["affected"] == 1, f"{st} {str(j)[:200]}")
st, j = q(NORMAL_MYSQL, "UPDATE users SET name='normal_ok2' WHERE email='normal_ok@example.com'")
check("普通：UPDATE 允许", st == 200 and j.get("error") is None and j["results"][0]["affected"] == 1, f"{st} {str(j)[:200]}")
st, j = q(NORMAL_MYSQL, "DELETE FROM users WHERE email='normal_ok@example.com'")
check("普通：DELETE 允许", st == 200 and j.get("error") is None and j["results"][0]["affected"] == 1, f"{st} {str(j)[:200]}")
for sql, label in [
    ("CREATE TABLE hack2 (id int)", "普通：CREATE TABLE"),
    ("ALTER TABLE users ADD COLUMN zz int", "普通：ALTER TABLE"),
    ("DROP TABLE users", "普通：DROP TABLE"),
    ("TRUNCATE TABLE users", "普通：TRUNCATE"),
    ("DROP DATABASE gd_test", "普通：DROP DATABASE"),
    ("RENAME TABLE users TO users2", "普通：RENAME TABLE"),
    ("CREATE INDEX ix ON users (name)", "普通：CREATE INDEX"),
]:
    st, j = q(NORMAL_MYSQL, sql)
    check(f"{label} → 403", st == 403 and j["error"]["code"] == "PERMISSION_DENIED", f"{st} {j}")
st, j = q(ADMIN_MYSQL, "CREATE TABLE gd_test.wb_tmp (id int PRIMARY KEY, v varchar(10))")
check("管理：CREATE TABLE 允许", st == 200 and j.get("error") is None, f"{st} {str(j)[:200]}")
st, j = q(ADMIN_MYSQL, "ALTER TABLE gd_test.wb_tmp ADD COLUMN extra int")
check("管理：ALTER TABLE 允许", st == 200 and j.get("error") is None, f"{st} {str(j)[:200]}")
st, j = q(ADMIN_MYSQL, "INSERT INTO gd_test.wb_tmp (id, v) VALUES (1, 'a'), (2, 'b')")
st, j = q(ADMIN_MYSQL, "DELETE FROM gd_test.wb_tmp")
check("管理：无 WHERE DELETE 返回危险提示", st == 200 and j.get("warnings") and any("WHERE" in w for w in j["warnings"]), f"{st} {j.get('warnings')}")
st, j = q(ADMIN_MYSQL, "DROP TABLE gd_test.wb_tmp")
check("管理：DROP TABLE 允许且有危险提示", st == 200 and j.get("error") is None and any("DROP" in w for w in j.get("warnings", [])), f"{st} {str(j)[:200]}")
# 字符串内分号不拆分
st, j = q(ADMIN_MYSQL, "SELECT 'a;b' AS v; SELECT 2 AS w")
check("字符串内分号不拆分语句", st == 200 and len(j["results"]) == 2 and j["results"][0]["rows"] == [["a;b"]], f"{st} {str(j)[:300]}")
# USE 语句
st, j = q(ADMIN_MYSQL, "USE testdb; SELECT DATABASE() AS db", database="")
check("USE 切换库生效", st == 200 and j["results"][1]["rows"] == [["testdb"]], f"{st} {str(j)[:300]}")

# ---------- 8. 历史 / 收藏 / 设置 ----------
print("\n== 8. 历史、收藏、设置 ==")
st, j = api("GET", f"/api/history?connectionId={RO_MYSQL}")
check("历史记录含只读连接的执行", st == 200 and len(j["history"]) > 0 and any("SELECT COUNT" in h["sql"] for h in j["history"]), f"{st} {len(j.get('history', []))}")
st, j = api("GET", "/api/history")
check("历史记录含失败记录 success=false", st == 200 and any(h["success"] is False for h in j["history"]), "")
st, j = api("POST", "/api/favorites", {"connectionId": ADMIN_MYSQL, "database": "gd_test", "sql": "SELECT * FROM users ORDER BY id"})
check("添加收藏（自动生成标题）", st == 201 and j["favorite"]["title"].startswith("SELECT * FROM users"), f"{st} {j}")
FAV = j["favorite"]["id"]
st, j = api("GET", "/api/favorites")
check("收藏列表", st == 200 and any(f["id"] == FAV for f in j["favorites"]), f"{st}")
st, j = api("DELETE", f"/api/favorites/{FAV}")
check("删除收藏", st == 200, f"{st} {j}")
st, j = api("PUT", "/api/settings", {"theme": "dark"})
check("保存主题设置", st == 200 and j["theme"] == "dark", f"{st} {j}")
st, j = api("GET", "/api/settings")
check("读取主题设置", st == 200 and j["theme"] == "dark", f"{st} {j}")
st, j = api("PUT", "/api/settings", {"theme": "blue"})
check("非法主题被拒绝", st == 400, f"{st} {j}")
st, j = api("DELETE", "/api/history")
check("清空历史", st == 200 and api("GET", "/api/history")[1]["history"] == [], f"{st} {j}")

# ---------- 9. MariaDB 兼容 ----------
print("\n== 9. MariaDB 11 兼容 ==")
st, j = api("GET", f"/api/connections/{ADMIN_MARIA}/databases")
check("MariaDB 连接与版本", st == 200 and "MariaDB" in j["version"] and any(d["name"] == "testdb" for d in j["databases"]), f"{st} {str(j)[:200]}")
st, j = api("POST", f"/api/connections/{ADMIN_MARIA}/databases", {"name": "gd_maria", "charset": "utf8mb4"})
check("MariaDB 建库", st == 200, f"{st} {j}")
mdef = {"name": "items", "comment": "Maria 表", "columns": [
    {"name": "id", "type": "int", "notNull": True, "defaultMode": "none", "autoIncrement": True},
    {"name": "title", "type": "varchar(60)", "notNull": True, "defaultMode": "none"},
    {"name": "meta", "type": "longtext", "notNull": False, "defaultMode": "null"},
    {"name": "price", "type": "decimal(10,2)", "notNull": False, "defaultMode": "value", "defaultValue": "0"},
], "indexes": [{"name": "PRIMARY", "primary": True, "columns": [{"name": "id"}]}, {"name": "idx_title", "columns": [{"name": "title"}]}]}
st, j = api("POST", f"/api/connections/{ADMIN_MARIA}/databases/gd_maria/tables", mdef)
check("MariaDB 建表", st == 200 and j["executed"], f"{st} {j}")
st, j = api("POST", f"/api/connections/{ADMIN_MARIA}/databases/gd_maria/tables/items/rows", {"values": {"title": {"set": True, "value": "苹果"}, "meta": {"set": True, "value": '{"k":1}'}, "price": {"set": True, "value": "3.50"}}})
check("MariaDB 插入中文数据", st == 200 and j["lastInsertId"] == 1, f"{st} {j}")
st, j = api("POST", f"/api/connections/{ADMIN_MARIA}/databases/gd_maria/tables/items/rows/query", {"search": "苹果"})
check("MariaDB 中文搜索", st == 200 and j["total"] == 1 and j["rows"][0][1] == "苹果", f"{st} {j.get('total')}")
st, j = api("GET", f"/api/connections/{ADMIN_MARIA}/databases/gd_maria/tables/items/structure")
check("MariaDB 表结构（索引/DLL）", st == 200 and len(j["columns"]) == 4 and {i["name"] for i in j["indexes"]} == {"PRIMARY", "idx_title"}, f"{st} {str(j)[:200]}")
st, j = q(ADMIN_MARIA, "SELECT @@version_comment AS v, ROW_NUMBER() OVER (ORDER BY title) AS rn FROM items", database="gd_maria")
check("MariaDB 窗口函数查询", st == 200 and j.get("error") is None and j["results"][0]["rowCount"] == 1, f"{st} {str(j)[:200]}")
st, j = q(ADMIN_MARIA, "WITH RECURSIVE r(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM r WHERE n < 5) SELECT SUM(n) AS s FROM r", database="gd_maria")
check("MariaDB CTE 只读查询", st == 200 and j.get("error") is None and j["results"][0]["rows"] == [["15"]], f"{st} {str(j)[:300]}")
st, j = api("DELETE", f"/api/connections/{ADMIN_MARIA}/databases/gd_maria?confirm=gd_maria")
check("MariaDB 删库", st == 200, f"{st} {j}")

# ---------- 10. 分组与收藏（SQLite 存储） ----------
print("\n== 10. 分组与收藏 ==")
st, j = api("GET", "/api/groups")
check("分组列表可读取", st == 200 and isinstance(j["groups"], list), f"{st} {j}")
st, j = api("POST", "/api/groups", {"kind": "bad", "name": "x"})
check("非法分组类型拒绝", st == 400 and j["error"]["code"] == "BAD_REQUEST", f"{st} {j}")
st, j = api("POST", "/api/groups", {"kind": "connection", "name": "   "})
check("空分组名拒绝", st == 400, f"{st} {j}")
st, j = api("POST", "/api/groups", {"kind": "connection", "name": "生" * 41})
check("过长分组名拒绝", st == 400, f"{st} {j}")
st, j = api("POST", "/api/groups", {"kind": "connection", "name": "生产环境"})
check("创建数据源分组", st == 201 and j["group"]["kind"] == "connection" and j["group"]["name"] == "生产环境", f"{st} {j}")
CG1 = j.get("group", {}).get("id", "")
st, j = api("POST", "/api/groups", {"kind": "connection", "name": "生产环境"})
check("同类型同名分组拒绝", st == 400, f"{st} {j}")
st, j = api("POST", "/api/groups", {"kind": "query", "name": "生产环境"})
check("不同类型允许同名分组", st == 201, f"{st} {j}")
QG1 = j.get("group", {}).get("id", "")
st, j = api("POST", "/api/groups", {"kind": "query", "name": "报表查询"})
check("创建收藏分组", st == 201 and j["group"]["kind"] == "query", f"{st} {j}")
QG2 = j.get("group", {}).get("id", "")
st, j = api("PUT", f"/api/groups/{QG2}", {"name": "日报报表"})
check("重命名收藏分组", st == 200 and j["group"]["name"] == "日报报表", f"{st} {j}")
st, j = api("PUT", f"/api/groups/{QG2}", {"name": "生产环境"})
check("重命名为已存在名称拒绝", st == 400, f"{st} {j}")
st, j = api("PUT", "/api/groups/grp_not_exist", {"name": "x"})
check("重命名不存在分组 404", st == 404, f"{st} {j}")
st, j = api("GET", "/api/groups?kind=query")
check("按类型过滤分组", st == 200 and len(j["groups"]) == 2 and all(g["kind"] == "query" for g in j["groups"]), f"{st} {j}")
st, j = api("GET", "/api/groups?kind=oops")
check("非法分组类型查询拒绝", st == 400, f"{st} {j}")

# 连接的分组字段
st, j = api("POST", "/api/connections", {"name": "gd_grp_conn", "host": "127.0.0.1", "port": 13306, "user": "root", "password": "rootpass", "accessMode": "admin", "groupId": CG1})
check("创建连接并归入分组", st == 201 and j["connection"].get("groupId") == CG1, f"{st} {j}")
GCONN = j.get("connection", {}).get("id", "")
if GCONN:
    CONN_IDS.append(GCONN)
st, j = api("POST", "/api/connections", {"name": "gd_badgrp", "host": "127.0.0.1", "port": 13306, "user": "root", "accessMode": "admin", "groupId": "grp_not_exist"})
check("连接引用不存在分组拒绝", st == 400 and j["error"]["code"] == "BAD_REQUEST", f"{st} {j}")
st, j = api("POST", "/api/connections", {"name": "gd_badgrp2", "host": "127.0.0.1", "port": 13306, "user": "root", "accessMode": "admin", "groupId": QG1})
check("连接引用其他类型分组拒绝", st == 400, f"{st} {j}")
st, j = api("GET", "/api/connections")
found = [c for c in j.get("connections", []) if c["id"] == GCONN]
check("连接列表返回分组", st == 200 and found and found[0].get("groupId") == CG1, f"{st} {found}")
st, j = api("PUT", f"/api/connections/{GCONN}", {"name": "gd_grp_conn", "host": "127.0.0.1", "port": 13306, "user": "root", "password": "", "accessMode": "admin", "groupId": ""})
check("编辑连接移到未分组", st == 200 and not j["connection"].get("groupId"), f"{st} {j}")
st, j = api("PUT", f"/api/connections/{GCONN}", {"name": "gd_grp_conn", "host": "127.0.0.1", "port": 13306, "user": "root", "password": "", "accessMode": "admin", "groupId": CG1})
check("编辑连接重新归组", st == 200 and j["connection"].get("groupId") == CG1, f"{st} {j}")

# 收藏的分组与重命名
st, j = api("POST", "/api/favorites", {"connectionId": GCONN, "database": "testdb", "groupId": QG1, "title": "报表查询", "sql": "SELECT 1 AS a"})
check("收藏 SQL 并保存分组", st == 201 and j["favorite"].get("groupId") == QG1 and j["favorite"]["title"] == "报表查询", f"{st} {j}")
FAV1 = j.get("favorite", {}).get("id", "")
st, j = api("POST", "/api/favorites", {"groupId": "grp_not_exist", "sql": "SELECT 2"})
check("收藏引用不存在分组拒绝", st == 400, f"{st} {j}")
st, j = api("POST", "/api/favorites", {"groupId": CG1, "sql": "SELECT 2"})
check("收藏引用其他类型分组拒绝", st == 400, f"{st} {j}")
st, j = api("POST", "/api/favorites", {"sql": "SELECT 3 AS c"})
check("收藏不分组且自动标题", st == 201 and not j["favorite"].get("groupId") and j["favorite"]["title"] == "SELECT 3 AS c", f"{st} {j}")
FAV2 = j.get("favorite", {}).get("id", "")
st, j = api("PUT", f"/api/favorites/{FAV1}", {"title": "月度报表", "groupId": QG2})
check("重命名并移动收藏到分组", st == 200 and j["favorite"]["title"] == "月度报表" and j["favorite"]["groupId"] == QG2, f"{st} {j}")
st, j = api("PUT", f"/api/favorites/{FAV1}", {"title": "月度报表", "groupId": "grp_not_exist"})
check("移动收藏到不存在分组拒绝", st == 400, f"{st} {j}")
st, j = api("PUT", f"/api/favorites/{FAV2}", {"title": "", "groupId": QG2})
check("收藏移动分组保留原标题", st == 200 and j["favorite"]["title"] == "SELECT 3 AS c" and j["favorite"]["groupId"] == QG2, f"{st} {j}")
st, j = api("PUT", "/api/favorites/fav_not_exist", {"title": "x", "groupId": ""})
check("更新不存在收藏 404", st == 404, f"{st} {j}")
st, j = api("GET", "/api/favorites")
fav_map = {f["id"]: f for f in j.get("favorites", [])}
check("收藏列表包含分组信息", st == 200 and fav_map.get(FAV1, {}).get("groupId") == QG2 and fav_map.get(FAV2, {}).get("groupId") == QG2, f"{st} {j}")

# 删除分组：成员回到未分组，数据保留
st, j = api("DELETE", f"/api/groups/{CG1}")
check("删除数据源分组", st == 200 and j.get("ok") is True, f"{st} {j}")
st, j = api("GET", "/api/connections")
found = [c for c in j.get("connections", []) if c["id"] == GCONN]
check("删除分组后连接未分组且保留", st == 200 and found and not found[0].get("groupId"), f"{st} {found}")
st, j = api("DELETE", f"/api/groups/{QG2}")
check("删除收藏分组", st == 200, f"{st} {j}")
st, j = api("GET", "/api/favorites")
fav_map = {f["id"]: f for f in j.get("favorites", [])}
check("删除分组后收藏未分组且保留", fav_map.get(FAV1, {}).get("groupId", "") == "" and fav_map.get(FAV2, {}).get("groupId", "") == "", f"{st} {j}")
st, j = api("DELETE", f"/api/groups/{QG1}")
check("清理收藏分组", st == 200, f"{st} {j}")
st, j = api("DELETE", "/api/groups/grp_not_exist")
check("删除不存在分组 404", st == 404, f"{st} {j}")
for fid in (FAV1, FAV2):
    if fid:
        api("DELETE", f"/api/favorites/{fid}")

# ---------- 11. 清理 ----------
print("\n== 11. 清理 ==")
st, j = api("DELETE", f"/api/connections/{ADMIN_MYSQL}/databases/gd_test?confirm=gd_test")
check("删除测试库 gd_test", st == 200, f"{st} {j}")
for cid in list(CONN_IDS):
    st, j = api("DELETE", f"/api/connections/{cid}")
    if st != 200:
        check(f"清理连接 {cid}", False, f"{st} {j}")
        continue
    CONN_IDS.remove(cid)
check("清理全部测试连接", len(CONN_IDS) == 0, str(CONN_IDS))
st, j = api("GET", "/api/connections")
check("连接列表为空", st == 200 and len(j["connections"]) == 0, f"{st} {j}")

print(f"\n===== 结果: PASS={PASS} FAIL={FAIL} =====")
for f in FAILS:
    print("  FAILED:", f)
sys.exit(1 if FAIL else 0)
