// Package guard 在服务端对 SQL 语句做词法级分析并按数据源权限模式裁决。
// 它不依赖数据库账号权限（数据库权限始终是最终限制），只回答「本次应用是否允许执行」。
//
// 设计原则：
//   - 不用字符串包含判断语句类型；先做完整的词法切分（字符串、反引号、注释、条件注释），再按词分类。
//   - 多语句逐条判定，任一条超出权限则整批拒绝。
//   - 无法可靠识别的语句一律拒绝（保守策略）。
package guard

import (
	"fmt"
	"strings"
)

const (
	ModeReadonly = "readonly"
	ModeNormal   = "normal"
	ModeAdmin    = "admin"
)

// Kind 是语句所需的权限级别。
type Kind int

const (
	KindDeny Kind = iota
	KindRead
	KindWrite
	KindDDL
)

// Statement 是一条被切分并分类后的 SQL。
type Statement struct {
	Text      string // 单条 SQL 原文（已去除首尾空白）
	Kind      Kind
	Type      string // SELECT / INSERT / UPDATE / CREATE TABLE ...
	Dangerous bool   // 可能造成大范围影响，需要前端二次确认
	Warning   string
}

// Result 是一次分析的完整结果。
type Result struct {
	Mode       string
	Statements []Statement
}

// PermissionError 表示语句超出当前数据源权限或被保守拒绝。
type PermissionError struct {
	Mode    string
	Index   int // 第几条语句（从 1 开始）
	Type    string
	Reason  string
	Summary string
}

func (e *PermissionError) Error() string {
	where := ""
	if e.Index > 0 {
		where = fmt.Sprintf("第 %d 条语句", e.Index)
	}
	label := e.Type
	if label == "" {
		label = "SQL"
	}
	msg := fmt.Sprintf("%s%s 被权限策略拒绝（当前模式：%s）：%s", where, label, modeLabel(e.Mode), e.Reason)
	if e.Summary != "" {
		msg += "。语句：" + e.Summary
	}
	return msg
}

func modeLabel(m string) string {
	switch m {
	case ModeReadonly:
		return "只读"
	case ModeNormal:
		return "普通"
	case ModeAdmin:
		return "管理"
	}
	return m
}

func summary(text string) string {
	s := strings.Join(strings.Fields(text), " ")
	if len([]rune(s)) > 80 {
		s = string([]rune(s)[:80]) + "…"
	}
	return s
}

// Check 分析 SQL 并按权限模式裁决；返回每条语句的分类（用于执行与前端提示）。
func Check(mode, sql string) (*Result, error) {
	res, err := Analyze(mode, sql)
	if err != nil {
		return nil, err
	}
	if len(res.Statements) == 0 {
		return nil, &PermissionError{Mode: mode, Reason: "没有可执行的 SQL 语句"}
	}
	required := map[Kind]string{
		KindRead:  "只读模式仅允许查询语句",
		KindWrite: "只读模式禁止数据修改（INSERT/UPDATE/DELETE/REPLACE）",
		KindDDL:   "",
	}
	for i, st := range res.Statements {
		switch st.Kind {
		case KindDeny:
			if st.Warning != "" {
				return nil, &PermissionError{Mode: mode, Index: i + 1, Type: st.Type, Reason: st.Warning, Summary: summary(st.Text)}
			}
			return nil, &PermissionError{Mode: mode, Index: i + 1, Type: st.Type, Reason: "无法可靠识别的语句，按保守策略拒绝", Summary: summary(st.Text)}
		case KindRead:
			// 所有模式允许。
		case KindWrite:
			if mode == ModeReadonly {
				return nil, &PermissionError{Mode: mode, Index: i + 1, Type: st.Type, Reason: required[KindWrite], Summary: summary(st.Text)}
			}
		case KindDDL:
			if mode != ModeAdmin {
				reason := "普通操作模式禁止库表结构与账号权限管理操作"
				if mode == ModeReadonly {
					reason = "只读模式禁止库表与账号权限管理操作"
				}
				return nil, &PermissionError{Mode: mode, Index: i + 1, Type: st.Type, Reason: reason, Summary: summary(st.Text)}
			}
		}
	}
	return res, nil
}

// Analyze 只做切分与分类，不做模式裁决。
func Analyze(mode, sql string) (*Result, error) {
	stmts, err := split(sql)
	if err != nil {
		return nil, &PermissionError{Mode: mode, Reason: err.Error(), Summary: summary(sql)}
	}
	res := &Result{Mode: mode}
	for _, s := range stmts {
		st := classify(s.tokens)
		st.Text = strings.TrimSpace(s.text)
		res.Statements = append(res.Statements, st)
	}
	return res, nil
}

// ---------- 词法切分 ----------

type tokKind int

const (
	tWord  tokKind = iota // 未加引号的关键字或标识符
	tIdent                // 反引号标识符
	tStr                  // 字符串字面量
	tNum                  // 数字
	tSym                  // 符号
)

type token struct {
	kind tokKind
	val  string // 原文
	up   string // 大写（仅 tWord）
}

type rawStmt struct {
	text   string
	tokens []token
}

func isIdentStart(r byte) bool {
	return r == '_' || r == '$' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r >= 0x80
}

func isIdentPart(r byte) bool {
	return isIdentStart(r) || (r >= '0' && r <= '9')
}

func isSpace(r byte) bool {
	return r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\f' || r == '\v'
}

// split 按顶层分号把文本切成语句，同时产出每条语句的 token 序列。
func split(sql string) ([]rawStmt, error) {
	var out []rawStmt
	var toks []token
	start := 0
	flush := func(end int) {
		if len(toks) > 0 {
			out = append(out, rawStmt{text: sql[start:end], tokens: toks})
		}
		toks = nil
	}
	n := len(sql)
	i := 0
	inConditional := false
	for i < n {
		c := sql[i]
		// 注释与空白
		if isSpace(c) {
			i++
			continue
		}
		if c == '#' {
			for i < n && sql[i] != '\n' {
				i++
			}
			continue
		}
		if c == '-' && i+1 < n && sql[i+1] == '-' && (i+2 >= n || isSpace(sql[i+2])) {
			for i < n && sql[i] != '\n' {
				i++
			}
			continue
		}
		if c == '/' && i+1 < n && sql[i+1] == '*' {
			if i+2 < n && sql[i+2] == '!' {
				// MySQL 条件注释：内容会被服务器执行，必须作为代码参与分析。
				i += 3
				for i < n && sql[i] >= '0' && sql[i] <= '9' {
					i++
				}
				inConditional = true
				continue
			}
			end := strings.Index(sql[i+2:], "*/")
			if end < 0 {
				return nil, fmt.Errorf("块注释未闭合")
			}
			i += 2 + end + 2
			continue
		}
		if inConditional && c == '*' && i+1 < n && sql[i+1] == '/' {
			inConditional = false
			i += 2
			continue
		}
		// 字符串
		if c == '\'' || c == '"' {
			j := i + 1
			closed := false
			for j < n {
				ch := sql[j]
				if ch == '\\' {
					j += 2
					continue
				}
				if ch == c {
					if j+1 < n && sql[j+1] == c {
						j += 2
						continue
					}
					closed = true
					j++
					break
				}
				j++
			}
			if !closed {
				return nil, fmt.Errorf("字符串字面量未闭合")
			}
			toks = append(toks, token{kind: tStr, val: sql[i:j]})
			i = j
			continue
		}
		// 反引号标识符
		if c == '`' {
			j := i + 1
			closed := false
			for j < n {
				if sql[j] == '`' {
					if j+1 < n && sql[j+1] == '`' {
						j += 2
						continue
					}
					closed = true
					j++
					break
				}
				j++
			}
			if !closed {
				return nil, fmt.Errorf("反引号标识符未闭合")
			}
			toks = append(toks, token{kind: tIdent, val: sql[i:j], up: strings.ToUpper(sql[i:j])})
			i = j
			continue
		}
		// 数字
		if c >= '0' && c <= '9' {
			j := i
			for j < n && (sql[j] >= '0' && sql[j] <= '9' || sql[j] == '.' || sql[j] == 'e' || sql[j] == 'E' || sql[j] == 'x' || sql[j] == 'X' || (sql[j] >= 'a' && sql[j] <= 'f') || (sql[j] >= 'A' && sql[j] <= 'F') || sql[j] == '_') {
				// 结束在明显非数字处；简单扫描
				j++
			}
			toks = append(toks, token{kind: tNum, val: sql[i:j]})
			i = j
			continue
		}
		// 标识符/关键字
		if isIdentStart(c) {
			j := i + 1
			for j < n && isIdentPart(sql[j]) {
				j++
			}
			w := sql[i:j]
			toks = append(toks, token{kind: tWord, val: w, up: strings.ToUpper(w)})
			i = j
			continue
		}
		// 分号切句
		if c == ';' {
			// 例程/触发器/事件体内部包含分号：保守地把 CREATE PROCEDURE/FUNCTION/TRIGGER/EVENT 之后的内容合并为一条，
			// 后续整条按「例程管理」拒绝，避免把过程体内的写操作误当成独立语句放行。
			if isRoutineCreate(toks) {
				i++
				continue
			}
			flush(i)
			i++
			start = i
			continue
		}
		toks = append(toks, token{kind: tSym, val: string(c)})
		i++
	}
	if inConditional {
		return nil, fmt.Errorf("条件注释未闭合")
	}
	flush(n)
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

// isRoutineCreate 判断当前累积的 token 是否以 CREATE [DEFINER=...] PROCEDURE|FUNCTION|TRIGGER|EVENT 开头。
func isRoutineCreate(toks []token) bool {
	if len(toks) == 0 || toks[0].kind != tWord || toks[0].up != "CREATE" {
		return false
	}
	limit := len(toks)
	if limit > 8 {
		limit = 8
	}
	for i := 1; i < limit; i++ {
		if toks[i].kind == tWord {
			switch toks[i].up {
			case "PROCEDURE", "FUNCTION", "TRIGGER", "EVENT":
				return true
			case "DEFINER", "OR", "REPLACE", "TEMPORARY", "AGGREGATE":
				continue
			}
		}
	}
	return false
}

// ---------- 语句分类 ----------

// 明确禁止的首词：会话/事务控制、账号与权限、服务器管理、例程执行、文件导入。
var deniedFirst = map[string]string{
	"SET":        "不支持 SET / 会话变量类语句",
	"CALL":       "不支持 CALL 存储过程（无法判定其内部操作）",
	"DO":         "无法判定 DO 的副作用",
	"HANDLER":    "不支持 HANDLER 语句",
	"LOAD":       "不支持 LOAD DATA / LOAD XML 导入",
	"RESET":      "不支持服务器管理语句",
	"PURGE":      "不支持服务器管理语句",
	"KILL":       "不支持 KILL 语句",
	"SHUTDOWN":   "不支持 SHUTDOWN",
	"INSTALL":    "不支持 INSTALL / UNINSTALL",
	"UNINSTALL":  "不支持 INSTALL / UNINSTALL",
	"PREPARE":    "不支持预处理语句",
	"EXECUTE":    "不支持预处理语句",
	"DEALLOCATE": "不支持预处理语句",
	"LOCK":       "不支持 LOCK / UNLOCK",
	"UNLOCK":     "不支持 LOCK / UNLOCK",
	"XA":         "不支持 XA 事务",
	"CHANGE":     "不支持复制管理语句",
	"START":      "不支持事务/复制控制语句",
	"BEGIN":      "不支持事务控制语句",
	"COMMIT":     "不支持事务控制语句",
	"ROLLBACK":   "不支持事务控制语句",
	"SAVEPOINT":  "不支持事务控制语句",
	"RELEASE":    "不支持事务控制语句",
	"ANALYZE":    "不支持 ANALYZE 语句",
	"OPTIMIZE":   "不支持 OPTIMIZE 语句",
	"REPAIR":     "不支持 REPAIR 语句",
	"CHECKSUM":   "不支持 CHECKSUM 语句",
	"DELIMITER":  "不支持客户端 DELIMITER 指令",
	"SOURCE":     "不支持客户端 SOURCE 指令",
	"COMMENT":    "不支持的语句",
	"IMPORT":     "不支持 IMPORT 语句",
	"RESTART":    "不支持 RESTART",
	"CLONE":      "不支持 CLONE",
	"BINLOG":     "不支持 BINLOG 语句",
	"CACHE":      "不支持 CACHE INDEX 语句",
	"HELP":       "不支持 HELP",
	"SIGNAL":     "不支持的语句",
	"RESIGNAL":   "不支持的语句",
	"GET":        "不支持的语句",
	"DECLARE":    "不支持的语句",
}

// 例程 / 服务器对象：作为 CREATE / DROP / ALTER 的目标时拒绝。
// 账号与权限相关语句（CREATE/ALTER/DROP/RENAME USER、GRANT、REVOKE、FLUSH PRIVILEGES）在管理模式放行，见 classify。
var deniedObjects = map[string]bool{
	"USER": true, "ROLE": true, "TABLESPACE": true, "SERVER": true, "LOGFILE": true,
	"PROCEDURE": true, "FUNCTION": true, "TRIGGER": true, "EVENT": true,
	"INSTANCE": true, "RESOURCE": true, "SPATIAL": false, "UNDO": true,
}

func deny(st Statement, typ, reason string) Statement {
	st.Kind = KindDeny
	st.Type = typ
	st.Warning = reason
	return st
}

// classify 根据词法 token 识别语句类型并计算所需权限。
func classify(toks []token) Statement {
	st := Statement{}
	if len(toks) == 0 {
		return deny(st, "SQL", "空语句")
	}
	first := toks[0]
	if first.kind != tWord {
		return deny(st, "SQL", "无法识别的语句开头")
	}
	head := first.up
	second := ""
	if len(toks) > 1 && toks[1].kind == tWord {
		second = toks[1].up
	}

	if reason, bad := deniedFirst[head]; bad {
		return deny(st, head, reason)
	}

	switch head {
	case "SELECT", "TABLE", "VALUES":
		st.Kind = KindRead
		st.Type = head
		if head == "SELECT" {
			if w := selectRisk(toks); w != "" {
				st.Kind = KindDeny
				st.Warning = w
			}
		}
		return st
	case "SHOW", "DESCRIBE", "DESC", "USE":
		st.Kind = KindRead
		st.Type = head
		return st
	case "EXPLAIN":
		st.Kind = KindRead
		st.Type = "EXPLAIN"
		// EXPLAIN ANALYZE 在某些版本/引擎会实际执行语句；遇到写语句关键字时保守拒绝。
		for _, t := range toks[1:] {
			if t.kind == tWord && t.up == "ANALYZE" {
				for _, w := range toks {
					if w.kind == tWord && (w.up == "UPDATE" || w.up == "DELETE" || w.up == "INSERT" || w.up == "REPLACE") {
						return deny(st, "EXPLAIN ANALYZE", "EXPLAIN ANALYZE 可能实际执行写语句")
					}
				}
				break
			}
		}
		return st
	case "WITH":
		main := cteMainKeyword(toks)
		switch main {
		case "SELECT":
			st.Kind = KindRead
			st.Type = "WITH ... SELECT"
			return st
		case "INSERT", "UPDATE", "DELETE", "REPLACE":
			st.Kind = KindWrite
			st.Type = "WITH ... " + main
			if (main == "UPDATE" || main == "DELETE") && !hasTopLevelWord(toks, "WHERE") {
				st.Dangerous = true
				st.Warning = main + " 未包含 WHERE 条件，可能影响整张表"
			}
			return st
		default:
			return deny(st, "WITH", "无法确定 CTE 后的主语句类型")
		}
	case "INSERT", "UPDATE", "DELETE", "REPLACE":
		st.Kind = KindWrite
		st.Type = head
		if head == "UPDATE" || head == "DELETE" {
			if !hasTopLevelWord(toks, "WHERE") {
				st.Dangerous = true
				st.Warning = head + " 未包含 WHERE 条件，可能影响整张表"
			}
		}
		return st
	case "GRANT", "REVOKE":
		st.Kind = KindDDL
		st.Type = head
		return st
	case "FLUSH":
		if second == "PRIVILEGES" {
			st.Kind = KindDDL
			st.Type = "FLUSH PRIVILEGES"
			return st
		}
		return deny(st, "FLUSH", "不支持服务器管理语句")
	case "CREATE":
		// CREATE [OR REPLACE] [DEFINER=..] [ALGORITHM=..] [SQL SECURITY ..] [UNIQUE|FULLTEXT|SPATIAL] [TEMPORARY] TABLE/INDEX/VIEW/DATABASE...
		obj := findObjectKeyword(toks)
		if obj == "USER" {
			if isRoutineCreate(toks) {
				return deny(st, "CREATE ROUTINE", "不支持创建存储过程/函数/触发器/事件")
			}
			st.Kind = KindDDL
			st.Type = "CREATE USER"
			return st
		}
		if deniedObjects[obj] {
			return deny(st, "CREATE "+obj, "不支持通过工具创建账号/例程/服务器对象")
		}
		switch obj {
		case "TABLE", "INDEX", "VIEW", "DATABASE", "SCHEMA", "UNIQUE", "FULLTEXT", "SPATIAL":
			if isRoutineCreate(toks) {
				return deny(st, "CREATE ROUTINE", "不支持创建存储过程/函数/触发器/事件")
			}
			st.Kind = KindDDL
			st.Type = "CREATE " + obj
			return st
		}
		if isRoutineCreate(toks) {
			return deny(st, "CREATE ROUTINE", "不支持创建存储过程/函数/触发器/事件")
		}
		return deny(st, "CREATE", "无法识别的 CREATE 对象")
	case "ALTER":
		obj := ""
		if len(toks) > 1 && toks[1].kind == tWord {
			obj = toks[1].up
		}
		if obj == "TABLE" || obj == "DATABASE" || obj == "SCHEMA" || obj == "VIEW" ||
			obj == "ONLINE" || obj == "OFFLINE" || obj == "IGNORE" || obj == "ALGORITHM" {
			st.Kind = KindDDL
			st.Type = "ALTER " + obj
			return st
		}
		if obj == "USER" {
			st.Kind = KindDDL
			st.Type = "ALTER USER"
			return st
		}
		if deniedObjects[obj] {
			return deny(st, "ALTER "+obj, "不支持通过工具管理账号/例程/服务器对象")
		}
		return deny(st, "ALTER", "无法识别的 ALTER 对象")
	case "DROP":
		obj := ""
		if len(toks) > 1 && toks[1].kind == tWord {
			obj = toks[1].up
		}
		if obj == "TEMPORARY" && len(toks) > 2 && toks[2].kind == tWord {
			obj = toks[2].up
		}
		if obj == "USER" {
			st.Kind = KindDDL
			st.Type = "DROP USER"
			st.Dangerous = true
			st.Warning = "DROP USER 会删除数据库账号，请确认目标账号"
			return st
		}
		if deniedObjects[obj] {
			return deny(st, "DROP "+obj, "不支持通过工具管理账号/例程/服务器对象")
		}
		switch obj {
		case "TABLE", "VIEW", "INDEX", "DATABASE", "SCHEMA":
			st.Kind = KindDDL
			st.Type = "DROP " + obj
			st.Dangerous = true
			st.Warning = "DROP " + obj + " 会永久删除对象，请确认目标名称"
			return st
		}
		return deny(st, "DROP", "无法识别的 DROP 对象")
	case "TRUNCATE":
		st.Kind = KindDDL
		st.Type = "TRUNCATE"
		st.Dangerous = true
		st.Warning = "TRUNCATE 会清空整张表的数据"
		return st
	case "RENAME":
		if second == "TABLE" || (len(toks) > 1 && toks[1].kind == tSym) {
			st.Kind = KindDDL
			st.Type = "RENAME TABLE"
			return st
		}
		if second == "USER" {
			st.Kind = KindDDL
			st.Type = "RENAME USER"
			return st
		}
		return deny(st, "RENAME", "无法识别的 RENAME 目标")
	}
	return deny(st, head, "无法可靠识别的语句类型，按保守策略拒绝")
}

// selectRisk 检查只读 SELECT 中的高风险子句：导出文件到服务器、加锁读。
func selectRisk(toks []token) string {
	depth := 0
	for i, t := range toks {
		switch t.kind {
		case tSym:
			switch t.val {
			case "(":
				depth++
			case ")":
				if depth > 0 {
					depth--
				}
			}
		case tWord:
			if depth != 0 {
				continue
			}
			if t.up == "INTO" && i+1 < len(toks) && toks[i+1].kind == tWord {
				if n := toks[i+1].up; n == "OUTFILE" || n == "DUMPFILE" {
					return "SELECT ... INTO OUTFILE/DUMPFILE 会写入服务器文件，已禁止"
				}
			}
			if t.up == "FOR" && i+1 < len(toks) && toks[i+1].kind == tWord && (toks[i+1].up == "UPDATE" || toks[i+1].up == "SHARE") {
				return "SELECT ... FOR UPDATE/SHARE 会加锁，不在只读模式允许范围内"
			}
			if t.up == "LOCK" && i+1 < len(toks) && toks[i+1].kind == tWord && toks[i+1].up == "IN" {
				return "SELECT ... LOCK IN SHARE MODE 会加锁，已禁止"
			}
		}
	}
	return ""
}

// hasTopLevelWord 判断顶层（括号外）是否出现指定关键字。
func hasTopLevelWord(toks []token, word string) bool {
	depth := 0
	for _, t := range toks {
		if t.kind == tSym {
			switch t.val {
			case "(":
				depth++
			case ")":
				if depth > 0 {
					depth--
				}
			}
			continue
		}
		if depth == 0 && t.kind == tWord && t.up == word {
			return true
		}
	}
	return false
}

// findObjectKeyword 在 CREATE / DROP 后的若干 token 中找出对象关键字。
func findObjectKeyword(toks []token) string {
	for i := 1; i < len(toks) && i < 12; i++ {
		t := toks[i]
		if t.kind != tWord {
			continue
		}
		switch t.up {
		case "TABLE", "INDEX", "VIEW", "DATABASE", "SCHEMA", "UNIQUE", "FULLTEXT", "SPATIAL",
			"PROCEDURE", "FUNCTION", "TRIGGER", "EVENT", "USER", "ROLE", "TABLESPACE", "SERVER", "INSTANCE", "LOGFILE":
			return t.up
		case "OR", "REPLACE", "TEMPORARY", "DEFINER", "ALGORITHM", "SQL", "SECURITY", "AGGREGATE", "IF", "NOT", "EXISTS":
			continue
		}
	}
	return ""
}

// cteMainKeyword 跳过 WITH [RECURSIVE] name [(cols)] AS ( ... ) [, ...]，返回主语句关键字。
func cteMainKeyword(toks []token) string {
	i := 1
	if i < len(toks) && toks[i].kind == tWord && toks[i].up == "RECURSIVE" {
		i++
	}
	for {
		// CTE 名称
		if i >= len(toks) || (toks[i].kind != tWord && toks[i].kind != tIdent) {
			return ""
		}
		i++
		// 可选列列表
		if i < len(toks) && toks[i].kind == tSym && toks[i].val == "(" {
			next, ok := skipParens(toks, i)
			if !ok {
				return ""
			}
			i = next
		}
		// AS
		if i >= len(toks) || toks[i].kind != tWord || toks[i].up != "AS" {
			return ""
		}
		i++
		// 可选 MATERIALIZED / NOT MATERIALIZED（MySQL 不支持，容错跳过）
		for i < len(toks) && toks[i].kind == tWord && (toks[i].up == "MATERIALIZED" || toks[i].up == "NOT") {
			i++
		}
		if i >= len(toks) || toks[i].kind != tSym || toks[i].val != "(" {
			return ""
		}
		next, ok := skipParens(toks, i)
		if !ok {
			return ""
		}
		i = next
		// 逗号则继续下一个 CTE
		if i < len(toks) && toks[i].kind == tSym && toks[i].val == "," {
			i++
			continue
		}
		break
	}
	if i >= len(toks) || toks[i].kind != tWord {
		return ""
	}
	return toks[i].up
}

// skipParens 从 toks[i] == "(" 出发，返回与之匹配的 ")" 之后的位置。
func skipParens(toks []token, i int) (int, bool) {
	if i >= len(toks) || toks[i].kind != tSym || toks[i].val != "(" {
		return i, false
	}
	depth := 0
	for ; i < len(toks); i++ {
		if toks[i].kind != tSym {
			continue
		}
		if toks[i].val == "(" {
			depth++
		} else if toks[i].val == ")" {
			depth--
			if depth == 0 {
				return i + 1, true
			}
		}
	}
	return i, false
}
