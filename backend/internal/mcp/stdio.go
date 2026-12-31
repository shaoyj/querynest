package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// Bridge 是 stdio MCP 桥接：逐行读取 stdin 的 JSON-RPC 消息，转发到运行中的 QueryNest
// /api/mcp 接口（附带会话令牌），并把响应逐行写回 stdout。
func Bridge(ctx context.Context, baseURL, token string, in io.Reader, out io.Writer) error {
	endpoint := strings.TrimRight(baseURL, "/") + "/api/mcp"
	client := &http.Client{}
	reader := bufio.NewReaderSize(in, 64*1024)
	for {
		line, readErr := reader.ReadBytes('\n')
		msg := bytes.TrimSpace(line)
		if len(msg) > 0 {
			resp, err := forward(ctx, client, endpoint, token, msg)
			if err != nil {
				resp = bridgeError(msg, err)
			}
			if len(resp) > 0 {
				if _, err := out.Write(append(resp, '\n')); err != nil {
					return err
				}
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				return nil
			}
			return readErr
		}
	}
}

func forward(ctx context.Context, client *http.Client, endpoint, token string, msg []byte) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(msg))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-App-Token", token)
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("无法连接 QueryNest 本地服务（%s），请先启动 QueryNest: %v", endpoint, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, err
	}
	body = bytes.TrimSpace(body)
	// 通知（202）无响应体，不需要回写
	if resp.StatusCode == http.StatusAccepted || resp.StatusCode == http.StatusNoContent || len(body) == 0 {
		return nil, nil
	}
	if resp.StatusCode >= 400 {
		var probe struct {
			JSONRPC string `json:"jsonrpc"`
		}
		if json.Unmarshal(body, &probe) == nil && probe.JSONRPC == "2.0" {
			return body, nil
		}
		return nil, fmt.Errorf("本地服务返回 HTTP %d: %s", resp.StatusCode, string(body))
	}
	return body, nil
}

// bridgeError 为请求合成 JSON-RPC 错误响应；通知消息（无 id）不回复。
func bridgeError(msg []byte, err error) []byte {
	var probe struct {
		ID json.RawMessage `json:"id"`
	}
	if json.Unmarshal(msg, &probe) != nil || len(probe.ID) == 0 {
		return nil
	}
	raw, _ := json.Marshal(rpcResponse{
		JSONRPC: "2.0",
		ID:      probe.ID,
		Error:   &rpcError{Code: -32000, Message: err.Error()},
	})
	return raw
}
