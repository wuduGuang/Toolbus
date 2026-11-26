package toolbus

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// ManifestParam 是说明书里的一个参数，对应 SchemaSpec。
type ManifestParam struct {
	Name     string   `json:"name"`
	Type     string   `json:"type"`
	Required bool     `json:"required"`
	Enum     []string `json:"enum"`
	Min      *float64 `json:"min,omitempty"`
	Max      *float64 `json:"max,omitempty"`
	NonEmpty bool     `json:"nonEmpty,omitempty"`
	Message  string   `json:"message,omitempty"`
}

// manifestEntry 是 JSON 解出来的原始项。ReadOnly 用指针，区分没写和写了 false。
type ManifestEntry struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	ReadOnly    *bool           `json:"readOnly"`
	Method      string          `json:"method"`
	Path        string          `json:"path"`
	Parameters  []ManifestParam `json:"parameters"`
}

// preparedEntry 是检查通过、等待登记的一项。参数只留 Schema。
type preparedEntry struct {
	name        string
	description string
	readOnly    bool
	method      string
	path        string
	schema      Schema
}

// addManifest 把一份说明书追加到现有登记表。失败时撤回这一次加上的名字。
func addManifest(data []byte, base string, bus *Bus) ([]string, error) {
	mfs, err := decodeManifest(data)
	if err != nil {
		return nil, err
	}
	client := &http.Client{}
	prepared := make([]preparedEntry, 0, len(mfs))
	seen := map[string]bool{}
	for _, mf := range mfs {
		pf, err := prepareEntry(mf)
		if err != nil {
			return nil, err
		}
		if seen[pf.name] {
			return nil, fmt.Errorf("工具 %s 重复注册", pf.name)
		}
		if _, exists := bus.tools[pf.name]; exists {
			return nil, fmt.Errorf("工具 %s 重复注册", pf.name)
		}
		seen[pf.name] = true
		prepared = append(prepared, pf)
	}
	added := make([]string, 0, len(prepared))
	for _, pf := range prepared {
		tool := struct {
			client *http.Client
			base   string
			method string
			path   string
		}{client: client, base: base, method: pf.method, path: pf.path}
		bus.tools[pf.name] = registeredTool{
			description: pf.description,
			schema:      pf.schema,
			readOnly:    pf.readOnly,
			fn: func(ctx context.Context, args map[string]any) (string, error) {
				return forwardHTTP(ctx, tool.client, tool.base, tool.method, tool.path, args)
			},
		}
		added = append(added, pf.name)
	}
	return added, nil
}

// rollback 删除本份已经登记的名字。
func rollback(bus *Bus, names []string) {
	for _, name := range names {
		delete(bus.tools, name)
	}
}

// 校验data 必须是 JSON 数组
func decodeManifest(data []byte) ([]ManifestEntry, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '[' {
		return nil, errors.New("说明书不是合法的工具数组")
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	var entries []ManifestEntry
	if err := dec.Decode(&entries); err != nil {
		return nil, fmt.Errorf("说明书不是合法的工具数组: %w", err)
	}
	if dec.More() {
		return nil, errors.New("说明书不是合法的工具数组")
	}
	return entries, nil
}

// loopbackBase 只接受回环地址，并去掉末尾的斜杠。
func loopbackBase(baseURL string) (string, error) {
	base, err := normalizeBase(baseURL)
	if err != nil {
		return "", err
	}
	u, err := url.Parse(base)
	if err != nil {
		return "", fmt.Errorf("基地址不合格: %s", baseURL)
	}
	switch strings.ToLower(u.Hostname()) {
	case "127.0.0.1", "localhost", "::1":
		return base, nil
	default:
		return "", fmt.Errorf("基地址必须是回环地址: %s", baseURL)
	}
}

// 检查基地址是带主机的 http 或 https，去掉末尾的斜杠。
func normalizeBase(baseURL string) (string, error) {
	u, err := url.Parse(baseURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("基地址不合格: %s", baseURL)
	}
	return strings.TrimRight(u.String(), "/"), nil
}

// schemaFromParams 把参数收成 Schema
func schemaFromParams(toolName string, params []ManifestParam) (Schema, error) {
	var schema Schema
	seen := map[string]bool{}
	for _, param := range params {
		name := strings.TrimSpace(param.Name)
		if name == "" {
			return Schema{}, fmt.Errorf("工具 %s 的参数缺少 name", toolName)
		}
		parts := strings.Split(name, ".")
		if len(parts) > 4 {
			return Schema{}, fmt.Errorf("工具 %s 的参数 %s 嵌套超过 4 层", toolName, name)
		}
		for _, part := range parts {
			if part == "" {
				return Schema{}, fmt.Errorf("工具 %s 的参数 %s 的路径不能有空段", toolName, name)
			}
		}
		if seen[name] {
			return Schema{}, fmt.Errorf("工具 %s 的参数 %s 重复", toolName, name)
		}
		seen[name] = true
		field := SchemaSpec{
			Name: name, Type: param.Type, Required: param.Required, Enum: param.Enum,
			Min: param.Min, Max: param.Max, NonEmpty: param.NonEmpty, Message: param.Message,
		}
		switch param.Type {
		case "string":
			if param.Min != nil || param.Max != nil {
				return Schema{}, fmt.Errorf("工具 %s 的参数 %s 不能设置 min 或 max", toolName, name)
			}
		case "number", "integer":
			if len(param.Enum) > 0 {
				return Schema{}, fmt.Errorf("工具 %s 的参数 %s 不能使用 enum", toolName, name)
			}
			if param.NonEmpty {
				return Schema{}, fmt.Errorf("工具 %s 的参数 %s 不能设置 nonEmpty", toolName, name)
			}
		default:
			return Schema{}, fmt.Errorf("工具 %s 的参数 %s 的 type 只能是 string、number 或 integer", toolName, name)
		}
		if param.Min != nil && param.Max != nil && *param.Min > *param.Max {
			return Schema{}, fmt.Errorf("工具 %s 的参数 %s 的 min 不能大于 max", toolName, name)
		}
		schema.Fields = append(schema.Fields, field)
	}
	return schema, nil
}

// prepareEntry 检查工具是否符合规范
func prepareEntry(entry ManifestEntry) (preparedEntry, error) {
	name := strings.TrimSpace(entry.Name)
	if name == "" {
		return preparedEntry{}, fmt.Errorf("工具 %s 的 name 不能为空", entry.Name)
	}
	if entry.ReadOnly == nil {
		return preparedEntry{}, fmt.Errorf("工具 %s 的 readOnly 不能为空", entry.Name)
	}
	if entry.Method != http.MethodGet && entry.Method != http.MethodPost {
		return preparedEntry{}, fmt.Errorf("工具 %s 的 method 只能是 GET 或 POST", entry.Name)
	}
	if !strings.HasPrefix(entry.Path, "/") {
		return preparedEntry{}, fmt.Errorf("工具 %s 的 path 必须以 / 开头", entry.Name)
	}
	if entry.Path == "//" {
		return preparedEntry{}, fmt.Errorf("工具 %s 的 path 不能是 //", entry.Name)
	}
	if strings.TrimSpace(entry.Description) == "" {
		return preparedEntry{}, fmt.Errorf("工具 %s 的 description 不能为空", name)
	}
	schema, err := schemaFromParams(name, entry.Parameters)
	if err != nil {
		return preparedEntry{}, err
	}
	return preparedEntry{
		name:        name,
		description: entry.Description,
		readOnly:    *entry.ReadOnly,
		method:      entry.Method,
		path:        entry.Path,
		schema:      schema,
	}, nil
}
