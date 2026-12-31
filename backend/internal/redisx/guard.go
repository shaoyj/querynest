package redisx

import (
	"fmt"
	"strings"
)

// PermissionError 表示命令超出当前数据源权限模式或被保守拒绝。
type PermissionError struct {
	Mode    string
	Command string
	Reason  string
}

func (e *PermissionError) Error() string {
	label := map[string]string{"readonly": "只读", "normal": "普通", "admin": "管理"}[e.Mode]
	if label == "" {
		label = e.Mode
	}
	cmd := e.Command
	if cmd == "" {
		cmd = "命令"
	}
	return fmt.Sprintf("%s 被权限策略拒绝（当前模式：%s）：%s", cmd, label, e.Reason)
}

type level int

const (
	levelDeny level = iota
	levelRead
	levelWrite
	levelAdmin
)

// 只读命令：任何模式都可以执行。
var readCmds = map[string]bool{
	"PING": true, "ECHO": true, "TIME": true, "DBSIZE": true, "LASTSAVE": true, "ROLE": true,
	"INFO": true, "LOLWUT": true, "RANDOMKEY": true, "COMMAND": true, "PUBSUB": true, "OBJECT": true,
	"TYPE": true, "TTL": true, "PTTL": true, "EXPIRETIME": true, "PEXPIRETIME": true, "EXISTS": true, "TOUCH": true,
	"KEYS": true, "SCAN": true, "DUMP": true,
	"GET": true, "MGET": true, "STRLEN": true, "GETRANGE": true, "SUBSTR": true, "GETBIT": true,
	"BITCOUNT": true, "BITPOS": true, "LCS": true, "BITFIELD_RO": true,
	"HGET": true, "HMGET": true, "HGETALL": true, "HKEYS": true, "HVALS": true, "HLEN": true,
	"HEXISTS": true, "HSTRLEN": true, "HRANDFIELD": true, "HSCAN": true,
	"LLEN": true, "LRANGE": true, "LINDEX": true, "LPOS": true,
	"SMEMBERS": true, "SISMEMBER": true, "SMISMEMBER": true, "SCARD": true, "SRANDMEMBER": true, "SSCAN": true,
	"SINTER": true, "SUNION": true, "SDIFF": true, "SINTERCARD": true,
	"ZCARD": true, "ZCOUNT": true, "ZSCORE": true, "ZMSCORE": true, "ZRANK": true, "ZREVRANK": true,
	"ZRANGE": true, "ZRANGEBYSCORE": true, "ZREVRANGEBYSCORE": true, "ZRANGEBYLEX": true, "ZREVRANGEBYLEX": true,
	"ZLEXCOUNT": true, "ZRANDMEMBER": true, "ZSCAN": true,
	"XRANGE": true, "XREVRANGE": true, "XLEN": true, "XPENDING": true, "XINFO": true,
	"PFCOUNT": true,
	"GEOPOS":  true, "GEODIST": true, "GEOHASH": true, "GEOSEARCH": true, "GEORADIUS_RO": true, "GEORADIUSBYMEMBER_RO": true,
	"SORT_RO": true,
}

// 写入命令：普通模式与管理模式可以执行，只读模式拒绝。
var writeCmds = map[string]bool{
	"SET": true, "SETNX": true, "SETEX": true, "PSETEX": true, "MSET": true, "MSETNX": true,
	"GETSET": true, "GETDEL": true, "GETEX": true, "APPEND": true, "SETRANGE": true, "SETBIT": true,
	"BITOP": true, "BITFIELD": true, "INCR": true, "INCRBY": true, "INCRBYFLOAT": true, "DECR": true, "DECRBY": true,
	"DEL": true, "UNLINK": true, "EXPIRE": true, "PEXPIRE": true, "EXPIREAT": true, "PEXPIREAT": true, "PERSIST": true,
	"RENAME": true, "RENAMENX": true, "COPY": true, "MOVE": true, "RESTORE": true,
	"HSET": true, "HSETNX": true, "HMSET": true, "HDEL": true, "HINCRBY": true, "HINCRBYFLOAT": true,
	"LPUSH": true, "LPUSHX": true, "RPUSH": true, "RPUSHX": true, "LPOP": true, "RPOP": true,
	"LSET": true, "LREM": true, "LTRIM": true, "LINSERT": true, "LMOVE": true, "RPOPLPUSH": true, "LMPOP": true,
	"SADD": true, "SREM": true, "SPOP": true, "SMOVE": true, "SUNIONSTORE": true, "SINTERSTORE": true, "SDIFFSTORE": true,
	"ZADD": true, "ZREM": true, "ZINCRBY": true, "ZREMRANGEBYSCORE": true, "ZREMRANGEBYRANK": true, "ZREMRANGEBYLEX": true,
	"ZPOPMIN": true, "ZPOPMAX": true, "ZMPOP": true, "ZUNIONSTORE": true, "ZINTERSTORE": true, "ZDIFFSTORE": true, "ZRANGESTORE": true,
	"XADD": true, "XDEL": true, "XTRIM": true, "XGROUP": true, "XACK": true, "XCLAIM": true, "XAUTOCLAIM": true, "XSETID": true,
	"PFADD": true, "PFMERGE": true, "PUBLISH": true, "SPUBLISH": true,
	"GEOSEARCHSTORE": true, "GEORADIUS": true, "GEORADIUSBYMEMBER": true,
}

// 管理命令：仅管理模式允许。
var adminCmds = map[string]bool{
	"FLUSHDB": true, "FLUSHALL": true, "BGSAVE": true, "BGREWRITEAOF": true, "SAVE": true,
	"REPLICAOF": true, "SLAVEOF": true, "FAILOVER": true, "SWAPDB": true, "MIGRATE": true,
	"EVAL": true, "EVALSHA": true, "FCALL": true, "SCRIPT": true, "FUNCTION": true,
}

var denyCmds = map[string]string{
	"AUTH":         "连接已通过数据源配置完成认证，无需手动执行 AUTH",
	"SELECT":       "请在界面顶部切换逻辑数据库，无需执行 SELECT",
	"HELLO":        "不支持会话握手命令",
	"RESET":        "不支持会话控制命令",
	"QUIT":         "无需手动断开连接",
	"READONLY":     "不支持副本只读控制命令",
	"READWRITE":    "不支持副本读写控制命令",
	"ASKING":       "不支持集群询问命令",
	"MULTI":        "不支持事务类命令，每条命令独立执行",
	"EXEC":         "不支持事务类命令，每条命令独立执行",
	"DISCARD":      "不支持事务类命令，每条命令独立执行",
	"WATCH":        "不支持事务类命令，每条命令独立执行",
	"UNWATCH":      "不支持事务类命令，每条命令独立执行",
	"SUBSCRIBE":    "不支持订阅类阻塞命令",
	"PSUBSCRIBE":   "不支持订阅类阻塞命令",
	"SSUBSCRIBE":   "不支持订阅类阻塞命令",
	"UNSUBSCRIBE":  "不支持订阅类阻塞命令",
	"PUNSUBSCRIBE": "不支持订阅类阻塞命令",
	"SUNSUBSCRIBE": "不支持订阅类阻塞命令",
	"BLPOP":        "不支持阻塞类命令，避免长时间占用连接",
	"BRPOP":        "不支持阻塞类命令，避免长时间占用连接",
	"BRPOPLPUSH":   "不支持阻塞类命令，避免长时间占用连接",
	"BLMOVE":       "不支持阻塞类命令，避免长时间占用连接",
	"BLMPOP":       "不支持阻塞类命令，避免长时间占用连接",
	"BZPOPMIN":     "不支持阻塞类命令，避免长时间占用连接",
	"BZPOPMAX":     "不支持阻塞类命令，避免长时间占用连接",
	"BZMPOP":       "不支持阻塞类命令，避免长时间占用连接",
	"XREAD":        "不支持阻塞类读取命令，可使用 XRANGE",
	"XREADGROUP":   "不支持阻塞类读取命令，可使用 XRANGE",
	"WAIT":         "不支持阻塞等待复制确认的命令",
	"WAITAOF":      "不支持阻塞等待持久化确认的命令",
	"MONITOR":      "为保护服务端安全，已禁止该命令",
	"SYNC":         "为保护服务端安全，已禁止该命令",
	"PSYNC":        "为保护服务端安全，已禁止该命令",
	"REPLCONF":     "为保护服务端安全，已禁止该命令",
	"SHUTDOWN":     "为保护服务端安全，已禁止该命令",
	"DEBUG":        "为保护服务端安全，已禁止该命令",
	"MODULE":       "为保护服务端安全，已禁止该命令",
	"PFDEBUG":      "为保护服务端安全，已禁止该命令",
}

func classify(args []string) (level, string) {
	cmd := strings.ToUpper(args[0])
	sub := ""
	if len(args) > 1 {
		sub = strings.ToUpper(args[1])
	}
	if reason, bad := denyCmds[cmd]; bad {
		return levelDeny, reason
	}
	switch cmd {
	case "CONFIG":
		if sub == "GET" || sub == "HELP" {
			return levelRead, ""
		}
		return levelAdmin, ""
	case "CLIENT":
		switch sub {
		case "LIST", "INFO", "GETNAME", "ID":
			return levelRead, ""
		}
		return levelDeny, "不支持修改客户端会话"
	case "ACL":
		switch sub {
		case "WHOAMI", "LIST", "GETUSER", "CAT", "USERS", "GENPASS":
			return levelRead, ""
		}
		return levelAdmin, ""
	case "CLUSTER":
		switch sub {
		case "INFO", "NODES", "SLOTS", "SHARDS", "KEYSLOT", "COUNTKEYSINSLOT", "GETKEYSINSLOT", "HELP", "MYID":
			return levelRead, ""
		}
		return levelDeny, "不支持通过本工具执行集群变更命令"
	case "SLOWLOG":
		switch sub {
		case "GET", "LEN", "HELP":
			return levelRead, ""
		case "RESET":
			return levelAdmin, ""
		}
		return levelDeny, "不支持的 SLOWLOG 子命令"
	case "MEMORY":
		switch sub {
		case "USAGE", "STATS", "DOCTOR", "MALLOC-STATS", "HELP":
			return levelRead, ""
		case "PURGE":
			return levelAdmin, ""
		}
		return levelDeny, "不支持的 MEMORY 子命令"
	case "LATENCY":
		if sub == "RESET" {
			return levelAdmin, ""
		}
		return levelRead, ""
	case "SORT":
		for _, a := range args[1:] {
			if strings.EqualFold(a, "STORE") {
				return levelWrite, ""
			}
		}
		return levelRead, ""
	case "EVAL_RO", "EVALSHA_RO", "FCALL_RO":
		return levelRead, ""
	}
	switch {
	case readCmds[cmd]:
		return levelRead, ""
	case writeCmds[cmd]:
		return levelWrite, ""
	case adminCmds[cmd]:
		return levelAdmin, ""
	}
	return levelDeny, "该命令未纳入权限清单，按保守策略拒绝"
}

// Check 按权限模式裁决一条 Redis 命令（参数已切分，首个元素为命令名）。
func Check(mode string, args []string) error {
	if len(args) == 0 {
		return &PermissionError{Mode: mode, Reason: "命令不能为空"}
	}
	if mode == "" {
		mode = "readonly"
	}
	cmd := strings.ToUpper(args[0])
	lv, reason := classify(args)
	switch lv {
	case levelDeny:
		return &PermissionError{Mode: mode, Command: cmd, Reason: reason}
	case levelRead:
		return nil
	case levelWrite:
		if mode == "readonly" {
			return &PermissionError{Mode: mode, Command: cmd, Reason: "只读模式仅允许读取类命令，写入数据需要普通操作模式或管理模式"}
		}
		return nil
	case levelAdmin:
		if mode != "admin" {
			return &PermissionError{Mode: mode, Command: cmd, Reason: "该命令属于管理与危险操作，需要管理模式"}
		}
		return nil
	}
	return nil
}
