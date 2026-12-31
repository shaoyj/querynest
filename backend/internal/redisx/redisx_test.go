package redisx

import (
	"bufio"
	"strings"
	"testing"
)

func TestParseCommandLine(t *testing.T) {
	cases := []struct {
		line string
		want []string
	}{
		{`GET user:1`, []string{"GET", "user:1"}},
		{`SET  greet "hello world"`, []string{"SET", "greet", "hello world"}},
		{`SET path 'a b\'c'`, []string{"SET", "path", `a b'c`}},
		{`SET k "line1\nline2"`, []string{"SET", "k", "line1\nline2"}},
		{`SET empty ""`, []string{"SET", "empty", ""}},
		{`  HSET user:1 name 张三  age 18  `, []string{"HSET", "user:1", "name", "张三", "age", "18"}},
	}
	for _, c := range cases {
		got, err := ParseCommandLine(c.line)
		if err != nil {
			t.Fatalf("parse %q: %v", c.line, err)
		}
		if strings.Join(got, "\x00") != strings.Join(c.want, "\x00") {
			t.Errorf("parse %q = %q, want %q", c.line, got, c.want)
		}
	}
	for _, bad := range []string{"", "   ", `SET a "unterminated`, `GET 'x`} {
		if _, err := ParseCommandLine(bad); err == nil {
			t.Errorf("expected error for %q", bad)
		}
	}
}

func TestFormatCommandRoundTrip(t *testing.T) {
	args := []string{"SET", "greet", "hello world", `a"b`, "", "中文 值"}
	line := FormatCommand(args)
	back, err := ParseCommandLine(line)
	if err != nil {
		t.Fatalf("re-parse %q: %v", line, err)
	}
	if len(back) != len(args) {
		t.Fatalf("arg count = %d, want %d (%q)", len(back), len(args), line)
	}
	for i := range args {
		if back[i] != args[i] {
			t.Errorf("arg %d = %q, want %q", i, back[i], args[i])
		}
	}
}

func TestGuardLevels(t *testing.T) {
	allowedRead := [][]string{
		{"GET", "k"}, {"HGETALL", "h"}, {"SCAN", "0"}, {"TYPE", "k"}, {"TTL", "k"},
		{"INFO"}, {"DBSIZE"}, {"CONFIG", "GET", "databases"}, {"SLOWLOG", "GET"}, {"ACL", "WHOAMI"},
		{"CLIENT", "LIST"}, {"MEMORY", "USAGE", "k"}, {"SORT", "list"}, {"EVAL_RO", "return 1", "0"},
		{"XINFO", "STREAM", "s"}, {"PUBSUB", "CHANNELS"},
	}
	for _, args := range allowedRead {
		for _, mode := range []string{"readonly", "normal", "admin"} {
			if err := Check(mode, args); err != nil {
				t.Errorf("mode=%s args=%v should be allowed: %v", mode, args, err)
			}
		}
	}
	allowedWrite := [][]string{
		{"SET", "k", "v"}, {"HSET", "h", "f", "v"}, {"DEL", "k"}, {"EXPIRE", "k", "60"},
		{"LPUSH", "l", "a"}, {"ZADD", "z", "1", "m"}, {"SADD", "s", "a"}, {"PUBLISH", "ch", "msg"},
		{"XADD", "st", "*", "f", "v"}, {"SORT", "l", "STORE", "dst"},
	}
	for _, args := range allowedWrite {
		if err := Check("readonly", args); err == nil {
			t.Errorf("readonly should reject %v", args)
		}
		for _, mode := range []string{"normal", "admin"} {
			if err := Check(mode, args); err != nil {
				t.Errorf("mode=%s args=%v should be allowed: %v", mode, args, err)
			}
		}
	}
	allowedAdmin := [][]string{
		{"FLUSHDB"}, {"FLUSHALL"}, {"CONFIG", "REWRITE"}, {"CONFIG", "SET", "maxmemory", "100mb"}, {"ACL", "SETUSER", "u"},
		{"EVAL", "return 1", "0"}, {"SCRIPT", "FLUSH"}, {"SWAPDB", "0", "1"}, {"REPLICAOF", "NO", "ONE"}, {"SLOWLOG", "RESET"},
	}
	for _, args := range allowedAdmin {
		for _, mode := range []string{"readonly", "normal"} {
			if err := Check(mode, args); err == nil {
				t.Errorf("mode=%s should reject %v", mode, args)
			}
		}
		if err := Check("admin", args); err != nil {
			t.Errorf("admin should allow %v: %v", args, err)
		}
	}
	denied := [][]string{
		{"SELECT", "1"}, {"AUTH", "pwd"}, {"MULTI"}, {"EXEC"}, {"SUBSCRIBE", "ch"}, {"BLPOP", "k", "0"},
		{"SHUTDOWN"}, {"DEBUG", "SLEEP", "1"}, {"MONITOR"}, {"CLUSTER", "FAILOVER"}, {"CLIENT", "KILL", "ID", "1"},
		{"FLUSH?"}, {"MODULE", "LIST"}, {"SYNC"}, {"GETALL", "k"},
	}
	for _, args := range denied {
		for _, mode := range []string{"readonly", "normal", "admin"} {
			if err := Check(mode, args); err == nil {
				t.Errorf("mode=%s should deny %v", mode, args)
			}
		}
	}
	// 非拒绝但需管理权限的写法
	for _, mode := range []string{"readonly", "normal"} {
		if err := Check(mode, []string{"CONFIG", "REWRITE"}); err == nil {
			t.Errorf("mode=%s should reject CONFIG REWRITE", mode)
		}
	}
	if err := Check("readonly", []string{"GET"}); err != nil {
		t.Errorf("GET without key passes guard (server returns arity error): %v", err)
	}
}

func TestReadReply(t *testing.T) {
	cases := []struct {
		raw  string
		want Reply
	}{
		{"+OK\r\n", Reply{Type: "simple", Text: "OK"}},
		{"-ERR unknown command\r\n", Reply{Type: "error", Text: "ERR unknown command"}},
		{":42\r\n", Reply{Type: "integer", Int: 42}},
		{"$5\r\nhello\r\n", Reply{Type: "bulk", Text: "hello"}},
		{"$-1\r\n", Reply{Type: "nil"}},
		{"*2\r\n$3\r\nfoo\r\n:7\r\n", Reply{Type: "array", Items: []Reply{{Type: "bulk", Text: "foo"}, {Type: "integer", Int: 7}}}},
	}
	for _, c := range cases {
		got, err := readReply(bufio.NewReader(strings.NewReader(c.raw)))
		if err != nil {
			t.Fatalf("read %q: %v", c.raw, err)
		}
		if got.Type != c.want.Type || got.Text != c.want.Text || got.Int != c.want.Int || len(got.Items) != len(c.want.Items) {
			t.Errorf("read %q = %+v, want %+v", c.raw, got, c.want)
		}
	}
	// 超长批量字符串截断并标记原始大小
	big := strings.Repeat("a", maxBulkCapture+10)
	raw := "$" + itoa(len(big)) + "\r\n" + big + "\r\n"
	got, err := readReply(bufio.NewReader(strings.NewReader(raw)))
	if err != nil {
		t.Fatal(err)
	}
	if !got.Truncated || got.Size != len(big) || len(got.Text) != maxBulkCapture {
		t.Errorf("bulk truncation failed: truncated=%v size=%d len=%d", got.Truncated, got.Size, len(got.Text))
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
