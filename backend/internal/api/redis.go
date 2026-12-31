package api

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"querynest/internal/config"
	"querynest/internal/redisx"
)

const (
	redisMinTimeoutMs  = 1000
	redisMaxTimeoutMs  = 300000
	redisExecCmdMax    = 500
	redisKeyItemLimit  = 500 // 键详情中单个集合类值最多展示的条目数
	redisKeyPatternMax = 512
)

// redisConfig 由数据源配置构造 Redis 连接参数。
func redisConfig(c config.Connection, password string) redisx.Config {
	timeout := time.Duration(c.ConnectTimeout) * time.Second
	if timeout <= 0 {
		timeout = 8 * time.Second
	}
	return redisx.Config{Host: c.Host, Port: c.Port, Username: c.User, Password: password, Timeout: timeout}
}

func respondRedisError(w http.ResponseWriter, err error) {
	var re *redisx.PermissionError
	if errors.As(err, &re) {
		writeError(w, http.StatusForbidden, "PERMISSION_DENIED", re.Error())
		return
	}
	var ae *httpError
	if errors.As(err, &ae) {
		writeError(w, ae.status, ae.code, ae.message)
		return
	}
	writeError(w, http.StatusBadRequest, "DB_ERROR", redisx.FriendlyError(err))
}

func redisReplyErr(rep redisx.Reply) error {
	if rep.Type == "error" {
		return &httpError{status: http.StatusBadRequest, code: "DB_ERROR", message: rep.Text}
	}
	return nil
}

// parseRedisDBParam 解析请求里的逻辑库序号；为空时退回数据源默认库。
func parseRedisDBParam(dbStr, fallback string) (int, error) {
	s := strings.TrimSpace(dbStr)
	if s == "" {
		s = strings.TrimSpace(fallback)
	}
	if s == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 || n > 63 {
		return 0, badRequest("Redis 逻辑库序号无效：应为 0-63 的整数")
	}
	return n, nil
}

// resolveRedis 解析请求中的 Redis 数据源（路径参数 id 或查询参数 connectionId）。
func (s *Server) resolveRedis(connID, dbStr string) (config.Connection, string, int, error) {
	c, pwd, err := s.resolveConn(connID)
	if err != nil {
		return c, "", 0, err
	}
	if c.Type != config.EngineRedis {
		return c, "", 0, badRequest("该数据源不是 Redis 数据源")
	}
	db, err := parseRedisDBParam(dbStr, c.Database)
	if err != nil {
		return c, "", 0, err
	}
	return c, pwd, db, nil
}

type redisExecReq struct {
	QueryID      string   `json:"queryId"`
	ConnectionID string   `json:"connectionId"`
	DB           string   `json:"db"`
	Args         []string `json:"args"`
	Command      string   `json:"command"`
	TimeoutMs    int      `json:"timeoutMs"`
}

type redisExecResp struct {
	Reply     *redisx.Reply `json:"reply,omitempty"`
	Error     *apiError     `json:"error,omitempty"`
	ElapsedMs int64         `json:"elapsedMs"`
	Canceled  bool          `json:"canceled,omitempty"`
	Command   string        `json:"command,omitempty"`
}

// redisExecArgs 规范化命令：优先使用结构化参数数组，否则解析命令行文本。
func redisExecArgs(req redisExecReq) ([]string, error) {
	if len(req.Args) > 0 {
		if len(req.Args) > redisExecCmdMax {
			return nil, badRequest("命令参数过多")
		}
		args := make([]string, len(req.Args))
		total := 0
		for i, a := range req.Args {
			if len(a) > 1<<20 {
				return nil, badRequest("单个参数长度不能超过 1MB")
			}
			total += len(a)
			args[i] = a
		}
		if total > 2<<20 {
			return nil, badRequest("命令总长度不能超过 2MB")
		}
		if strings.TrimSpace(args[0]) == "" {
			return nil, badRequest("命令不能为空")
		}
		return args, nil
	}
	line := strings.TrimSpace(req.Command)
	if line == "" {
		return nil, badRequest("请输入 Redis 命令")
	}
	if len(line) > 64<<10 {
		return nil, badRequest("命令过长")
	}
	args, err := redisx.ParseCommandLine(line)
	if err != nil {
		return nil, badRequest("命令解析失败：" + err.Error())
	}
	return args, nil
}

func (s *Server) handleRedisExec(w http.ResponseWriter, r *http.Request) {
	var req redisExecReq
	if err := decodeBody(r, &req); err != nil {
		respondError(w, err)
		return
	}
	if req.ConnectionID == "" {
		respondError(w, badRequest("请选择数据源"))
		return
	}
	args, err := redisExecArgs(req)
	if err != nil {
		respondRedisError(w, err)
		return
	}
	c, pwd, db, err := s.resolveRedis(req.ConnectionID, req.DB)
	if err != nil {
		respondRedisError(w, err)
		return
	}
	// 权限判定在服务端完成，任何前端界面都无法绕过。
	if err := redisx.Check(c.AccessMode, args); err != nil {
		respondRedisError(w, err)
		return
	}
	timeoutMs := req.TimeoutMs
	if timeoutMs == 0 {
		timeoutMs = 30000
	}
	if timeoutMs < redisMinTimeoutMs {
		timeoutMs = redisMinTimeoutMs
	}
	if timeoutMs > redisMaxTimeoutMs {
		timeoutMs = redisMaxTimeoutMs
	}

	start := time.Now()
	ctx, cancel := context.WithTimeout(r.Context(), time.Duration(timeoutMs)*time.Millisecond)
	defer cancel()
	if req.QueryID != "" {
		s.queries.add(req.QueryID, cancel)
		defer s.queries.remove(req.QueryID)
	}
	cmdLine := redisx.FormatCommand(args)
	resp := redisExecResp{Command: cmdLine}
	reply, execErr := s.rpool.Do(ctx, c.ID, redisConfig(c, pwd), db, redisx.ArgsToBytes(args))
	resp.ElapsedMs = time.Since(start).Milliseconds()
	success := true
	if execErr != nil {
		success = false
		switch {
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			resp.Error = &apiError{Code: "QUERY_TIMEOUT", Message: "命令执行超时，已自动取消"}
		case errors.Is(ctx.Err(), context.Canceled):
			resp.Canceled = true
			resp.Error = &apiError{Code: "QUERY_CANCELED", Message: "命令已取消"}
		default:
			resp.Error = &apiError{Code: "DB_ERROR", Message: redisx.FriendlyError(execErr)}
		}
	} else {
		resp.Reply = &reply
		if reply.Type == "error" {
			success = false
		}
	}
	// 与 SQL 历史共用存储，按 connectionId 隔离。
	text := cmdLine
	if len([]rune(text)) > 5000 {
		text = string([]rune(text)[:5000]) + " …"
	}
	_ = s.store.AddHistory(config.HistoryItem{
		ID:           config.NewID("h"),
		ConnectionID: req.ConnectionID,
		Database:     strconv.Itoa(db),
		SQL:          text,
		Success:      success,
		ElapsedMs:    resp.ElapsedMs,
		ExecutedAt:   time.Now(),
	})
	writeJSON(w, http.StatusOK, resp)
}

type redisKeyItem struct {
	Key  string `json:"key"`
	Type string `json:"type"`
	TTL  int64  `json:"ttl"`
}

// parseScanArray 解析 SCAN / HSCAN / SSCAN 的 [cursor, [items...]] 回复。
func parseScanArray(rep redisx.Reply) (string, []string, error) {
	if rep.Type != "array" || len(rep.Items) != 2 {
		return "", nil, errors.New("回复不是 [游标, 元素列表] 结构")
	}
	curRep := rep.Items[0]
	cursor := curRep.Text
	if curRep.Type == "integer" {
		cursor = strconv.FormatInt(curRep.Int, 10)
	}
	arr := rep.Items[1]
	if arr.Type == "nil" {
		return cursor, []string{}, nil
	}
	if arr.Type != "array" {
		return "", nil, errors.New("扫描结果不是数组")
	}
	items := make([]string, 0, len(arr.Items))
	for _, it := range arr.Items {
		items = append(items, it.Text)
	}
	return cursor, items, nil
}

// scanFlat 使用 HSCAN / SSCAN 收集键内元素，返回扁平字符串序列（perItem=2 表示字段与值成对）。
func (s *Server) scanFlat(ctx context.Context, connID string, cfg redisx.Config, db int, cmd, key string, perItem, limit int) ([]string, bool, error) {
	out := make([]string, 0, limit*perItem)
	cursor := "0"
	for round := 0; round < 8; round++ {
		rep, err := s.rpool.Do(ctx, connID, cfg, db, redisx.ArgsToBytes([]string{cmd, key, cursor, "COUNT", "500"}))
		if err != nil {
			return nil, false, err
		}
		if err := redisReplyErr(rep); err != nil {
			return nil, false, err
		}
		next, items, err := parseScanArray(rep)
		if err != nil {
			return nil, false, badRequest("Redis 扫描回复格式异常：" + err.Error())
		}
		out = append(out, items...)
		cursor = next
		if cursor == "0" || len(out) >= limit*perItem {
			break
		}
	}
	truncated := cursor != "0"
	if max := limit * perItem; len(out) > max {
		out = out[:max]
		truncated = true
	}
	return out, truncated, nil
}

func (s *Server) handleRedisKeys(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	c, pwd, db, err := s.resolveRedis(q.Get("connectionId"), q.Get("db"))
	if err != nil {
		respondRedisError(w, err)
		return
	}
	pattern := q.Get("pattern")
	if pattern == "" {
		pattern = "*"
	}
	if len(pattern) > redisKeyPatternMax {
		respondError(w, badRequest("匹配模式过长"))
		return
	}
	cursor := q.Get("cursor")
	if cursor == "" {
		cursor = "0"
	}
	if _, err := strconv.ParseUint(cursor, 10, 64); err != nil {
		respondError(w, badRequest("游标无效"))
		return
	}
	count := 200
	if v := q.Get("count"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 10 || n > 500 {
			respondError(w, badRequest("count 应在 10-500 之间"))
			return
		}
		count = n
	}
	ctx, cancel := reqCtx(r, 20*time.Second)
	defer cancel()
	cfg := redisConfig(c, pwd)
	items := make([]redisKeyItem, 0, count)
	seen := map[string]bool{}
	next := cursor
	for round := 0; round < 8 && len(items) < count; round++ {
		rep, err := s.rpool.Do(ctx, c.ID, cfg, db, redisx.ArgsToBytes([]string{
			"SCAN", next, "MATCH", pattern, "COUNT", strconv.Itoa(count),
		}))
		if err != nil {
			respondRedisError(w, err)
			return
		}
		if err := redisReplyErr(rep); err != nil {
			respondError(w, err)
			return
		}
		nextCursor, keys, err := parseScanArray(rep)
		if err != nil {
			respondError(w, badRequest("Redis 扫描回复格式异常："+err.Error()))
			return
		}
		for _, k := range keys {
			if seen[k] {
				continue
			}
			seen[k] = true
			items = append(items, redisKeyItem{Key: k})
			if len(items) >= count {
				break
			}
		}
		next = nextCursor
		if next == "0" || len(items) >= count {
			break
		}
	}
	if len(items) > 0 {
		cmds := make([][][]byte, 0, len(items)*2)
		for _, it := range items {
			cmds = append(cmds, redisx.ArgsToBytes([]string{"TYPE", it.Key}))
			cmds = append(cmds, redisx.ArgsToBytes([]string{"TTL", it.Key}))
		}
		reps, err := s.rpool.Pipeline(ctx, c.ID, cfg, db, cmds)
		if err != nil {
			respondRedisError(w, err)
			return
		}
		for i := range items {
			if len(reps) <= i*2+1 {
				break
			}
			if t := reps[i*2]; t.Type == "simple" || t.Type == "bulk" {
				items[i].Type = t.Text
			}
			if ttl := reps[i*2+1]; ttl.Type == "integer" {
				items[i].TTL = ttl.Int
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"keys": items, "cursor": next, "done": next == "0",
	})
}

type redisZItem struct {
	Member string `json:"member"`
	Score  string `json:"score"`
}

type redisStreamEntry struct {
	ID     string      `json:"id"`
	Fields [][2]string `json:"fields"`
}

type redisKeyDetail struct {
	Key       string             `json:"key"`
	Type      string             `json:"type"`
	Exists    bool               `json:"exists"`
	TTL       int64              `json:"ttl"`
	Length    int64              `json:"length,omitempty"`
	Truncated bool               `json:"truncated,omitempty"`
	Value     string             `json:"value,omitempty"`
	ValueSize int64              `json:"valueSize,omitempty"`
	Pairs     [][2]string        `json:"pairs,omitempty"`
	List      []string           `json:"list,omitempty"`
	Members   []string           `json:"members,omitempty"`
	ZSet      []redisZItem       `json:"zset,omitempty"`
	Stream    []redisStreamEntry `json:"stream,omitempty"`
}

func (s *Server) handleRedisKey(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	c, pwd, db, err := s.resolveRedis(q.Get("connectionId"), q.Get("db"))
	if err != nil {
		respondRedisError(w, err)
		return
	}
	key := q.Get("key")
	if key == "" {
		respondError(w, badRequest("缺少 key 参数"))
		return
	}
	if len(key) > 1<<20 {
		respondError(w, badRequest("键名过长"))
		return
	}
	ctx, cancel := reqCtx(r, 20*time.Second)
	defer cancel()
	cfg := redisConfig(c, pwd)
	run := func(args ...string) (redisx.Reply, error) {
		rep, err := s.rpool.Do(ctx, c.ID, cfg, db, redisx.ArgsToBytes(args))
		if err != nil {
			return rep, err
		}
		return rep, redisReplyErr(rep)
	}
	head, err := s.rpool.Pipeline(ctx, c.ID, cfg, db, [][][]byte{
		redisx.ArgsToBytes([]string{"TYPE", key}),
		redisx.ArgsToBytes([]string{"TTL", key}),
	})
	if err != nil {
		respondRedisError(w, err)
		return
	}
	if len(head) < 2 {
		respondError(w, badRequest("Redis 回复格式异常"))
		return
	}
	if err := redisReplyErr(head[0]); err != nil {
		respondError(w, err)
		return
	}
	detail := redisKeyDetail{Key: key, Type: head[0].Text, TTL: head[1].Int}
	if detail.Type == "none" || detail.Type == "" {
		detail.Type = "none"
		detail.TTL = -2
		writeJSON(w, http.StatusOK, detail)
		return
	}
	detail.Exists = true
	limit := redisKeyItemLimit
	switch detail.Type {
	case "string":
		reps, err := s.rpool.Pipeline(ctx, c.ID, cfg, db, [][][]byte{
			redisx.ArgsToBytes([]string{"STRLEN", key}),
			redisx.ArgsToBytes([]string{"GET", key}),
		})
		if err != nil {
			respondRedisError(w, err)
			return
		}
		if len(reps) >= 2 {
			if err := redisReplyErr(reps[1]); err != nil {
				respondError(w, err)
				return
			}
			detail.ValueSize = reps[0].Int
			detail.Value = reps[1].Text
			detail.Truncated = reps[1].Truncated
		}
	case "hash":
		lenRep, err := run("HLEN", key)
		if err != nil {
			respondError(w, err)
			return
		}
		detail.Length = lenRep.Int
		flat, truncated, err := s.scanFlat(ctx, c.ID, cfg, db, "HSCAN", key, 2, limit)
		if err != nil {
			respondError(w, err)
			return
		}
		detail.Truncated = truncated
		detail.Pairs = make([][2]string, 0, len(flat)/2)
		for i := 0; i+1 < len(flat); i += 2 {
			detail.Pairs = append(detail.Pairs, [2]string{flat[i], flat[i+1]})
		}
	case "list":
		lenRep, err := run("LLEN", key)
		if err != nil {
			respondError(w, err)
			return
		}
		detail.Length = lenRep.Int
		rep, err := run("LRANGE", key, "0", strconv.Itoa(limit-1))
		if err != nil {
			respondError(w, err)
			return
		}
		detail.List = replyStrings(rep)
		detail.Truncated = detail.Length > int64(len(detail.List))
	case "set":
		lenRep, err := run("SCARD", key)
		if err != nil {
			respondError(w, err)
			return
		}
		detail.Length = lenRep.Int
		flat, truncated, err := s.scanFlat(ctx, c.ID, cfg, db, "SSCAN", key, 1, limit)
		if err != nil {
			respondError(w, err)
			return
		}
		sort.Strings(flat)
		detail.Truncated = truncated
		detail.Members = flat
	case "zset":
		lenRep, err := run("ZCARD", key)
		if err != nil {
			respondError(w, err)
			return
		}
		detail.Length = lenRep.Int
		rep, err := run("ZRANGE", key, "0", strconv.Itoa(limit-1), "WITHSCORES")
		if err != nil {
			respondError(w, err)
			return
		}
		flat := replyStrings(rep)
		detail.ZSet = make([]redisZItem, 0, len(flat)/2)
		for i := 0; i+1 < len(flat); i += 2 {
			detail.ZSet = append(detail.ZSet, redisZItem{Member: flat[i], Score: flat[i+1]})
		}
		detail.Truncated = detail.Length > int64(len(detail.ZSet))
	case "stream":
		lenRep, err := run("XLEN", key)
		if err != nil {
			respondError(w, err)
			return
		}
		detail.Length = lenRep.Int
		rep, err := run("XRANGE", key, "-", "+", "COUNT", "100")
		if err != nil {
			respondError(w, err)
			return
		}
		if rep.Type == "array" {
			for _, entry := range rep.Items {
				if entry.Type != "array" || len(entry.Items) < 2 {
					continue
				}
				e := redisStreamEntry{ID: entry.Items[0].Text}
				flat := replyStrings(entry.Items[1])
				for i := 0; i+1 < len(flat); i += 2 {
					e.Fields = append(e.Fields, [2]string{flat[i], flat[i+1]})
				}
				detail.Stream = append(detail.Stream, e)
			}
		}
		detail.Truncated = detail.Length > int64(len(detail.Stream))
	}
	writeJSON(w, http.StatusOK, detail)
}

func replyStrings(rep redisx.Reply) []string {
	if rep.Type == "nil" {
		return []string{}
	}
	out := make([]string, 0, len(rep.Items))
	for _, it := range rep.Items {
		switch it.Type {
		case "bulk", "simple", "error":
			out = append(out, it.Text)
		case "integer":
			out = append(out, strconv.FormatInt(it.Int, 10))
		case "nil":
			out = append(out, "")
		}
	}
	return out
}
