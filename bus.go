package toolbus

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"
)

type Func func(ctx context.Context, args map[string]any) (string, error)

type registeredTool struct {
	description string
	schema      Schema
	fn          Func
	readOnly    bool // 说明书标记。true 表示这次调用不改对方状态。
}

// Bus 是工具总线。ledger 为 nil 时不记日志。
type Bus struct {
	tools  map[string]registeredTool
	ledger *Ledger // 工具日志
}

// listedParam 是 工具清单tools/list 里的一个工具参数。
type listedParam struct {
	Name      string   `json:"name"`
	Type      string   `json:"type"`
	Message   string   `json:"message,omitempty"`
	Required  bool     `json:"required"`
	Enum      []string `json:"enum,omitempty"`
	Min       *float64 `json:"min,omitempty"`
	Max       *float64 `json:"max,omitempty"`
	NonEmpty  bool     `json:"nonEmpty,omitempty"`
	ItemsType string   `json:"itemsType,omitempty"`
	ItemsEnum []string `json:"itemsEnum,omitempty"`
	MinItems  *int     `json:"minItems,omitempty"`
	MaxItems  *int     `json:"maxItems,omitempty"`
}

// listedTool 是 工具清单tools/list 里的一个工具。
type listedTool struct {
	Name        string        `json:"name"`
	Description string        `json:"description"`
	ReadOnly    bool          `json:"readOnly"`
	Parameters  []listedParam `json:"parameters"`
}

// New 创建新工具总线，参数为工具日志文件路径。路径为空则不记账。
func New(ledgerPath string) (*Bus, error) {
	b := &Bus{tools: make(map[string]registeredTool)}
	if ledgerPath == "" {
		return b, nil
	}
	l, err := openLedger(ledgerPath)
	if err != nil {
		return nil, fmt.Errorf("打开工具日志失败: %w", err)
	}
	b.ledger = l
	return b, nil
}

// Close 关闭工具日志。
func (b *Bus) Close() error {
	if b.ledger == nil {
		return nil
	}
	return b.ledger.Close()
}

// Handle 处理一帧里的 JSON-RPC 正文，返回要写回的 JSON 字节。工具结果放在 result.text。注意：ReqParams 是 JSON-RPC 对应方法的请求参数
func Handle(ctx context.Context, bus *Bus, data []byte) ([]byte, error) {
	var req struct {
		ID        json.RawMessage `json:"id"`
		Method    string          `json:"method"`
		ReqParams json.RawMessage `json:"params"`
	}
	if err := json.Unmarshal(data, &req); err != nil {
		return json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      json.RawMessage("null"),
			"error":   map[string]string{"message": err.Error()},
		})
	}
	if len(req.ID) == 0 {
		req.ID = json.RawMessage("null")
	}
	resp := map[string]any{"jsonrpc": "2.0", "id": req.ID}
	switch req.Method {
	case "tools/list":
		resp["result"] = map[string]any{"tools": bus.List()}
		return json.Marshal(resp)
	case "tools/call":
		var params struct {
			Name string         `json:"name"`
			Args map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(req.ReqParams, &params); err != nil {
			resp["error"] = map[string]string{"message": err.Error()}
			return json.Marshal(resp)
		}
		text, err := bus.Call(ctx, params.Name, params.Args)
		if err != nil {
			resp["error"] = map[string]string{"message": err.Error()}
		} else {
			resp["result"] = map[string]string{"text": text}
		}
		return json.Marshal(resp)
	case "tools/register":
		var params struct {
			BaseURL  string          `json:"baseURL"`
			Manifest json.RawMessage `json:"manifest"`
		}
		if err := json.Unmarshal(req.ReqParams, &params); err != nil {
			resp["error"] = map[string]string{"message": err.Error()}
			return json.Marshal(resp)
		}
		names, err := bus.Register(params.Manifest, params.BaseURL)
		if err != nil {
			resp["error"] = map[string]string{"message": err.Error()}
		} else {
			resp["result"] = map[string]any{"tools": names}
		}
		return json.Marshal(resp)
	default:
		resp["error"] = map[string]string{"message": fmt.Sprintf("未知方法 %s", req.Method)}
		return json.Marshal(resp)
	}
}

// Register 解析说明书并追加登记。同进程和帧都走这里。基地址只接受回环。失败记一行，检查失败时还没写入，旧表不动。
func (b *Bus) Register(data []byte, base string) ([]string, error) {
	if b == nil {
		return nil, fmt.Errorf("bus 不能为 nil")
	}
	fail := func(err error) ([]string, error) {
		if b.ledger != nil {
			werr := b.ledger.write(LedgerRaw{Name: "tools/register", Ok: false, Error: err.Error()})
			if werr != nil {
				err = errors.Join(err, fmt.Errorf("工具调用日志记录失败: %w", werr))
			}
		}
		return nil, err
	}
	base, err := loopbackBase(base)
	if err != nil {
		return fail(err)
	}
	names, err := addManifest(data, base, b)
	if err != nil {
		return fail(err)
	}
	return names, nil
}

// 进程内调用，点名执行工具，成功和失败都记一行日志。先写日志再返回；写日志失败时返回写日志的错误。
func (b *Bus) Call(ctx context.Context, name string, args map[string]any) (string, error) {
	start := time.Now()
	result, err := b.run(ctx, name, args)
	if b.ledger == nil {
		return result, err
	}
	rec := LedgerRaw{Name: name, Ok: err == nil, Ms: time.Since(start).Milliseconds()}
	if err != nil {
		rec.Error = err.Error()
	}
	if werr := b.ledger.write(rec); werr != nil {
		return "", errors.Join(err, fmt.Errorf("工具调用日志记录失败: %w", werr))
	}
	return result, err
}

// list 返回已登记工具的名字、用途、参数和 readOnly。按名字排序。
func (b *Bus) List() []listedTool {
	names := make([]string, 0, len(b.tools))
	for name := range b.tools {
		names = append(names, name)
	}
	sort.Strings(names)
	out := make([]listedTool, 0, len(names))
	for _, name := range names {
		item := b.tools[name]
		params := make([]listedParam, 0, len(item.schema.Fields))
		for _, field := range item.schema.Fields {
			params = append(params, listedParam{
				Name: field.Name, Type: field.Type, Message: field.Message, Required: field.Required, Enum: field.Enum,
				Min: field.Min, Max: field.Max, NonEmpty: field.NonEmpty,
				ItemsType: field.ItemsType, ItemsEnum: field.ItemsEnum, MinItems: field.MinItems, MaxItems: field.MaxItems,
			})
		}
		out = append(out, listedTool{
			Name: name, Description: item.description, ReadOnly: item.readOnly, Parameters: params,
		})
	}
	return out
}

// stopErr 分类ctx.err()的详细原因
func stopErr(ctx context.Context) error {
	if ctx.Err() == nil {
		return nil
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		return errors.New("已取消")
	}
	return errors.New("超时")
}

// run 查找、校验并执行工具。
func (b *Bus) run(ctx context.Context, name string, args map[string]any) (string, error) {
	item, ok := b.tools[name]
	if !ok {
		return "", fmt.Errorf("工具 %s 未找到", name)
	}
	if err := item.schema.check(args); err != nil {
		return "", err
	}
	if err := stopErr(ctx); err != nil {
		return "", err
	}
	result, err := item.fn(ctx, args)
	if err != nil {
		if serr := stopErr(ctx); serr != nil {
			return "", serr
		}
		return "", fmt.Errorf("工具 %s 执行失败:%w", name, err)
	}
	return result, nil
}
