package guard

import (
	"errors"
	"testing"
)

func kinds(t *testing.T, sql string) []Statement {
	t.Helper()
	res, err := Analyze(ModeAdmin, sql)
	if err != nil {
		t.Fatalf("analyze %q: %v", sql, err)
	}
	return res.Statements
}

func TestReadStatements(t *testing.T) {
	cases := []string{
		"SELECT 1",
		"select * from t where a = 1;",
		"  /* c */ SELECT * FROM t",
		"-- line comment\nSELECT 1",
		"# hash comment\nselect 1",
		"SHOW TABLES",
		"DESC users",
		"DESCRIBE users",
		"EXPLAIN SELECT * FROM t",
		"USE testdb",
		"WITH a AS (SELECT 1), b AS (SELECT 2) SELECT * FROM a, b",
		"WITH RECURSIVE r(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM r WHERE n<3) SELECT * FROM r",
		"SELECT 'DROP TABLE x; DELETE FROM y' AS s",
		"SELECT `drop` FROM `delete`",
		"TABLE t",
		"VALUES ROW(1,2)",
	}
	for _, sql := range cases {
		for _, mode := range []string{ModeReadonly, ModeNormal, ModeAdmin} {
			if _, err := Check(mode, sql); err != nil {
				t.Errorf("mode=%s sql=%q should be allowed, got %v", mode, sql, err)
			}
		}
	}
}

func TestWriteStatements(t *testing.T) {
	cases := []string{
		"INSERT INTO t (a) VALUES (1)",
		"UPDATE t SET a=1 WHERE id=1",
		"DELETE FROM t WHERE id=1",
		"REPLACE INTO t (a) VALUES (1)",
		"INSERT INTO t VALUES ('a;b')",
		"WITH a AS (SELECT 1) DELETE FROM t WHERE id IN (SELECT 1)",
		"WITH a AS (SELECT 1) UPDATE t SET x=1 WHERE id=1",
	}
	for _, sql := range cases {
		if _, err := Check(ModeReadonly, sql); err == nil {
			t.Errorf("readonly should reject %q", sql)
		} else {
			var pe *PermissionError
			if !errors.As(err, &pe) {
				t.Errorf("expected PermissionError for %q, got %T", sql, err)
			}
		}
		for _, mode := range []string{ModeNormal, ModeAdmin} {
			if _, err := Check(mode, sql); err != nil {
				t.Errorf("mode=%s sql=%q should be allowed, got %v", mode, sql, err)
			}
		}
	}
}

func TestDDLStatements(t *testing.T) {
	cases := []string{
		"CREATE DATABASE foo",
		"CREATE TABLE t (id int primary key)",
		"CREATE TABLE IF NOT EXISTS t (id int)",
		"ALTER TABLE t ADD COLUMN c int",
		"ALTER DATABASE foo CHARACTER SET utf8mb4",
		"DROP TABLE t",
		"DROP DATABASE foo",
		"DROP VIEW v",
		"CREATE INDEX idx ON t (a)",
		"CREATE UNIQUE INDEX idx ON t (a)",
		"CREATE OR REPLACE VIEW v AS SELECT 1",
		"RENAME TABLE a TO b",
		"TRUNCATE TABLE t",
		"TRUNCATE t",
		"ALTER TABLE t DROP COLUMN c",
		"DROP TABLE IF EXISTS t",
		"DROP TEMPORARY TABLE IF EXISTS t",
		"CREATE TEMPORARY TABLE tmp (id int)",
	}
	for _, sql := range cases {
		for _, mode := range []string{ModeReadonly, ModeNormal} {
			if _, err := Check(mode, sql); err == nil {
				t.Errorf("mode=%s should reject %q", mode, sql)
			}
		}
		if _, err := Check(ModeAdmin, sql); err != nil {
			t.Errorf("admin should allow %q, got %v", sql, err)
		}
	}
}

func TestObfuscatedAndMultiStatements(t *testing.T) {
	// 注释 + 大小写混淆
	if _, err := Check(ModeReadonly, "/* SELECT */ dRoP tAbLe x"); err == nil {
		t.Error("comment-obfuscated DROP should be rejected in readonly")
	}
	// 多语句：第一条只读，第二条 DDL → 整批拒绝
	if _, err := Check(ModeReadonly, "SELECT 1; DROP TABLE t"); err == nil {
		t.Error("multi-statement with DROP should be rejected in readonly")
	}
	if _, err := Check(ModeNormal, "SELECT 1; DROP TABLE t"); err == nil {
		t.Error("multi-statement with DROP should be rejected in normal")
	}
	res, err := Check(ModeAdmin, "SELECT 1; DROP TABLE t; SELECT 2")
	if err != nil {
		t.Fatalf("admin multi should pass: %v", err)
	}
	if len(res.Statements) != 3 {
		t.Fatalf("expected 3 statements, got %d", len(res.Statements))
	}
	// 分号在字符串内不切分
	single := kinds(t, "INSERT INTO t VALUES ('a;b'); SELECT 1")
	if len(single) != 2 {
		t.Fatalf("expected 2 statements, got %d", len(single))
	}
	// 条件注释内容按代码解析
	if _, err := Check(ModeReadonly, "/*!50000 DROP TABLE t */"); err == nil {
		t.Error("conditional comment DROP should be rejected in readonly")
	}
	if _, err := Check(ModeAdmin, "/*!50000 DROP TABLE t */"); err != nil {
		t.Errorf("conditional comment DROP should be allowed in admin: %v", err)
	}
}

func TestAlwaysDenied(t *testing.T) {
	cases := []string{
		"CALL p()",
		"SET @a=1",
		"SET GLOBAL max_connections=1000",
		"LOAD DATA INFILE '/etc/passwd' INTO TABLE t",
		"SELECT * FROM t INTO OUTFILE '/tmp/x'",
		"SELECT * FROM t FOR UPDATE",
		"SELECT * FROM t LOCK IN SHARE MODE",
		"EXPLAIN ANALYZE DELETE FROM t",
		"CREATE PROCEDURE p() BEGIN DELETE FROM t; END",
		"CREATE PROCEDURE p() BEGIN DELETE FROM t; END; SELECT 1",
		"CREATE DEFINER=`root`@`localhost` TRIGGER tr BEFORE INSERT ON t FOR EACH ROW SET NEW.a=1",
		"CREATE EVENT e ON SCHEDULE EVERY 1 DAY DO DELETE FROM t",
		"CREATE FUNCTION f() RETURNS int RETURN 1",
		"DROP FUNCTION f",
		"START TRANSACTION",
		"BEGIN",
		"COMMIT",
		"ROLLBACK",
		"LOCK TABLES t WRITE",
		"KILL 1",
		"SHUTDOWN",
		"FLUSH TABLES",
		"FLUSH LOGS",
		"PREPARE s FROM 'SELECT 1'",
		"EXECUTE s",
		"HANDLER t OPEN",
		"INSTALL PLUGIN x SONAME 'y.so'",
		"DELIMITER //",
		"FOO BAR BAZ",
		"OPTIMIZE TABLE t",
		"ANALYZE TABLE t",
		"CREATE TABLESPACE ts ADD DATAFILE 'x'",
		"DROP TABLESPACE ts",
		"ALTER INSTANCE ROTATE INNODB MASTER KEY",
		"XA START 'x'",
	}
	for _, sql := range cases {
		for _, mode := range []string{ModeReadonly, ModeNormal, ModeAdmin} {
			if _, err := Check(mode, sql); err == nil {
				t.Errorf("mode=%s should deny %q", mode, sql)
			}
		}
	}
}

func TestAccountManagement(t *testing.T) {
	allowedAdmin := []string{
		"CREATE USER IF NOT EXISTS 'app'@'%' IDENTIFIED BY 'p'",
		"ALTER USER 'app'@'%' IDENTIFIED BY 'newp'",
		"DROP USER 'app'@'%'",
		"RENAME USER 'a'@'%' TO 'b'@'%'",
		"GRANT SELECT, INSERT, UPDATE, DELETE ON `db`.* TO 'app'@'%'",
		"GRANT ALL PRIVILEGES ON *.* TO 'admin'@'%' WITH GRANT OPTION",
		"REVOKE INSERT ON `db`.* FROM 'app'@'%'",
		"FLUSH PRIVILEGES",
		"CREATE USER 'x'@'%' IDENTIFIED BY 'p'; GRANT SELECT ON *.* TO 'x'@'%'; FLUSH PRIVILEGES",
	}
	for _, sql := range allowedAdmin {
		for _, mode := range []string{ModeReadonly, ModeNormal} {
			if _, err := Check(mode, sql); err == nil {
				t.Errorf("mode=%s should reject %q", mode, sql)
			}
		}
		if _, err := Check(ModeAdmin, sql); err != nil {
			t.Errorf("admin should allow %q, got %v", sql, err)
		}
	}
	// 注释混淆不能绕过模式限制
	for _, sql := range []string{"/* x */ GRANT ALL ON *.* TO u", "/*!50000 GRANT ALL ON *.* TO u */"} {
		if _, err := Check(ModeNormal, sql); err == nil {
			t.Errorf("normal should reject obfuscated %q", sql)
		}
		if _, err := Check(ModeAdmin, sql); err != nil {
			t.Errorf("admin should allow obfuscated %q: %v", sql, err)
		}
	}
	res, err := Analyze(ModeAdmin, "DROP USER 'x'@'%'")
	if err != nil {
		t.Fatal(err)
	}
	if !res.Statements[0].Dangerous {
		t.Error("DROP USER should be flagged dangerous")
	}
	res, _ = Analyze(ModeAdmin, "GRANT SELECT ON db.* TO 'x'@'%'")
	if res.Statements[0].Dangerous {
		t.Error("GRANT should not be flagged dangerous")
	}
}

func TestDangerFlags(t *testing.T) {
	res, err := Analyze(ModeAdmin, "DELETE FROM t")
	if err != nil {
		t.Fatal(err)
	}
	if !res.Statements[0].Dangerous {
		t.Error("DELETE without WHERE should be flagged dangerous")
	}
	res, _ = Analyze(ModeAdmin, "UPDATE t SET a=1 WHERE id=1")
	if res.Statements[0].Dangerous {
		t.Error("UPDATE with WHERE should not be flagged dangerous")
	}
	res, _ = Analyze(ModeAdmin, "DROP TABLE t")
	if !res.Statements[0].Dangerous {
		t.Error("DROP TABLE should be flagged dangerous")
	}
	res, _ = Analyze(ModeAdmin, "UPDATE t SET a=(SELECT x FROM (SELECT 1 AS x) sub) WHERE id=1")
	if res.Statements[0].Dangerous {
		t.Error("parenthesised WHERE should be recognized")
	}
}

func TestInvalidInput(t *testing.T) {
	if _, err := Check(ModeAdmin, "   "); err == nil {
		t.Error("empty sql should fail")
	}
	if _, err := Check(ModeAdmin, "-- only comment"); err == nil {
		t.Error("comment-only sql should fail")
	}
	if _, err := Check(ModeAdmin, "SELECT 'unterminated"); err == nil {
		t.Error("unterminated string should fail")
	}
	if _, err := Check(ModeAdmin, "SELECT 1 /* unterminated"); err == nil {
		t.Error("unterminated block comment should fail")
	}
	if _, err := Check(ModeAdmin, "SELECT `unterminated"); err == nil {
		t.Error("unterminated backtick should fail")
	}
}
