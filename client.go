package toolbus

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// forwardCalls 记录 forwardHTTP 被调用的次数，测试用来确认没有第二份实现。
var forwardCalls atomic.Uint64

// forwardHTTP 按方法和路径发一次请求，把响应正文当作结果。
func forwardHTTP(ctx context.Context, client *http.Client, base, method, path string, args map[string]any) (string, error) {
	forwardCalls.Add(1)
	target := base + path
	var body io.Reader
	ctx, cancel := context.WithTimeout(ctx, 180*time.Second)
	defer cancel()
	if method == http.MethodGet {
		query := url.Values{}
		for key, value := range args {
			if value == nil {
				continue
			}
			query.Set(key, queryValue(value))
		}
		if len(query) > 0 {
			target += "?" + query.Encode()
		}
	} else {
		if args == nil {
			args = map[string]any{}
		}
		raw, err := json.Marshal(args)
		if err != nil {
			return "", fmt.Errorf("参数无法转成 JSON: %w", err)
		}
		body = bytes.NewReader(raw)
	}
	netReq, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return "", fmt.Errorf("无法创建请求: %w", err)
	}
	if body != nil {
		netReq.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(netReq)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("读取响应失败: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	return string(raw), nil
}

// queryValue 把参数值转成查询串里的字符串。
func queryValue(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(typed)
	default:
		raw, _ := json.Marshal(typed)
		return string(raw)
	}
}
