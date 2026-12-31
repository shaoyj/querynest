// Package redisx 提供轻量 Redis 客户端：RESP2 协议编解码、连接复用、命令解析与权限守卫。
// 仅依赖标准库，支持单机（standalone）Redis，认证方式覆盖 AUTH password 与 Redis 6 ACL 用户名+密码。
package redisx

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
)

// Reply 是 Redis 协议回复的统一结构，可直接序列化为 JSON 供前端按类型渲染。
// Type 取值：simple / error / integer / bulk / nil / array。
type Reply struct {
	Type      string  `json:"type"`
	Text      string  `json:"text,omitempty"`
	Int       int64   `json:"int,omitempty"`
	Items     []Reply `json:"items,omitempty"`
	Truncated bool    `json:"truncated,omitempty"`
	Size      int     `json:"size,omitempty"` // 批量字符串被截断前的原始字节数
}

const (
	maxBulkCapture = 256 << 10 // 单个批量字符串最多回传 256KB，超出部分读取后丢弃
	maxBulkSkip    = 64 << 20  // 超过 64MB 视为异常
	maxArrayItems  = 5000      // 数组最多回传 5000 个元素
	maxArraySkip   = 1 << 20   // 数组长度硬上限，防御异常服务端
	maxNesting     = 32
)

// writeCommand 以 RESP2 数组格式写入一条命令。
func writeCommand(w *bufio.Writer, args [][]byte) error {
	if _, err := fmt.Fprintf(w, "*%d\r\n", len(args)); err != nil {
		return err
	}
	for _, a := range args {
		if _, err := fmt.Fprintf(w, "$%d\r\n", len(a)); err != nil {
			return err
		}
		if _, err := w.Write(a); err != nil {
			return err
		}
		if _, err := w.WriteString("\r\n"); err != nil {
			return err
		}
	}
	return w.Flush()
}

func readReply(r *bufio.Reader) (Reply, error) {
	return readReplyDepth(r, 0)
}

func readLine(r *bufio.Reader) (string, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return "", err
	}
	if len(line) < 2 || line[len(line)-2] != '\r' {
		return "", errors.New("Redis 协议回复格式错误")
	}
	return line[:len(line)-2], nil
}

func skipCRLF(r *bufio.Reader) error {
	var b [2]byte
	if _, err := io.ReadFull(r, b[:]); err != nil {
		return err
	}
	if b[0] != '\r' || b[1] != '\n' {
		return errors.New("Redis 协议回复缺少结束符")
	}
	return nil
}

func readReplyDepth(r *bufio.Reader, depth int) (Reply, error) {
	if depth > maxNesting {
		return Reply{}, errors.New("Redis 回复嵌套层级过深")
	}
	line, err := readLine(r)
	if err != nil {
		return Reply{}, err
	}
	if line == "" {
		return Reply{}, errors.New("Redis 协议回复为空")
	}
	typ, body := line[0], line[1:]
	switch typ {
	case '+':
		return Reply{Type: "simple", Text: body}, nil
	case '-':
		return Reply{Type: "error", Text: body}, nil
	case ':':
		n, err := strconv.ParseInt(body, 10, 64)
		if err != nil {
			return Reply{}, errors.New("Redis 整数回复格式错误")
		}
		return Reply{Type: "integer", Int: n}, nil
	case '$':
		n, err := strconv.Atoi(body)
		if err != nil {
			return Reply{}, errors.New("Redis 批量字符串长度格式错误")
		}
		if n < 0 {
			return Reply{Type: "nil"}, nil
		}
		if n > maxBulkSkip {
			return Reply{}, fmt.Errorf("Redis 字符串回复过大（%d 字节）", n)
		}
		capture := n
		truncated := false
		if capture > maxBulkCapture {
			capture = maxBulkCapture
			truncated = true
		}
		buf := make([]byte, capture)
		if _, err := io.ReadFull(r, buf); err != nil {
			return Reply{}, err
		}
		if rest := n - capture; rest > 0 {
			if _, err := io.CopyN(io.Discard, r, int64(rest)); err != nil {
				return Reply{}, err
			}
		}
		if err := skipCRLF(r); err != nil {
			return Reply{}, err
		}
		rep := Reply{Type: "bulk", Text: string(buf)}
		if truncated {
			rep.Truncated = true
			rep.Size = n
		}
		return rep, nil
	case '*':
		n, err := strconv.Atoi(body)
		if err != nil {
			return Reply{}, errors.New("Redis 数组长度格式错误")
		}
		if n < 0 {
			return Reply{Type: "nil"}, nil
		}
		if n > maxArraySkip {
			return Reply{}, fmt.Errorf("Redis 数组回复过大（%d 项）", n)
		}
		take := n
		if take > maxArrayItems {
			take = maxArrayItems
		}
		items := make([]Reply, 0, take)
		for i := 0; i < n; i++ {
			item, err := readReplyDepth(r, depth+1)
			if err != nil {
				return Reply{}, err
			}
			if i < take {
				items = append(items, item)
			}
		}
		return Reply{Type: "array", Items: items, Truncated: n > take}, nil
	default:
		return Reply{}, fmt.Errorf("未知的 Redis 协议前缀 %q", typ)
	}
}

// replyText 把标量回复转成字符串，用于键详情等结构化输出。
func replyText(r Reply) string {
	switch r.Type {
	case "bulk", "simple", "error":
		return r.Text
	case "integer":
		return strconv.FormatInt(r.Int, 10)
	case "nil":
		return ""
	}
	return ""
}
