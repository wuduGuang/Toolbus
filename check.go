package toolbus

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
)

// SchemaSpec 是一个参数的说明书。Enum、min、max 和 nonEmpty 只按类型使用。
type SchemaSpec struct {
	Name     string   `json:"name"` // 可写成 ground.color，只往对象里走
	Type     string   `json:"type"` // 只能是 "string"、"number"、"integer"
	Required bool     `json:"required"`
	Enum     []string `json:"enum,omitempty"` // 仅 string
	Min      *float64 `json:"min,omitempty"`  // 仅 number、integer
	Max      *float64 `json:"max,omitempty"`
	NonEmpty bool     `json:"nonEmpty,omitempty"` // 仅 string，去掉空白后为空就拒绝
	Message  string   `json:"message,omitempty"`  // 参数校验的错误消息
}

// Schema 是一个工具参数的说明书。
type Schema struct {
	Fields []SchemaSpec
}

// 固定的四句错误。测试用完整句子比较。
const (
	errMissingFmt   = "缺少 %s"
	errNotStringFmt = "%s 必须是字符串"
	errNotNumberFmt = "%s 必须是数字"
	errNotInEnumFmt = "%s 不在允许的值里"
)

// check 按说明书检查 args。第一个不通过的字段就返回错误。通过返回 nil。失败时调用方不得执行工具函数。
func (s Schema) check(args map[string]any) error {
	for _, field := range s.Fields {
		if err := field.check(args); err != nil {
			return err
		}
	}
	return nil
}

func inEnum(value string, allowed []string) bool {
	for _, a := range allowed {
		if a == value {
			return true
		}
	}
	return false
}

// fail 在说明书写了 Message 时用这一句代替具体错误。没写则保留原来的句子。
func (f SchemaSpec) fail(err error) error {
	if f.Message != "" {
		return errors.New(f.Message)
	}
	return err
}

// check 检查一个参数：必填、类型、枚举、非空、整数和范围。Name 里的点号表示往对象里走。
func (f SchemaSpec) check(args map[string]any) error {
	arg, ok := lookup(args, f.Name)
	if !ok {
		if f.Required {
			return f.fail(fmt.Errorf(errMissingFmt, f.Name))
		}
		return nil
	}
	switch f.Type {
	case "string":
		text, ok := arg.(string)
		if !ok {
			return f.fail(fmt.Errorf(errNotStringFmt, f.Name))
		}
		if len(f.Enum) > 0 && !inEnum(text, f.Enum) {
			return f.fail(fmt.Errorf(errNotInEnumFmt, f.Name))
		}
		if f.NonEmpty {
			if err := checkNonEmpty(f.Name, text); err != nil {
				return f.fail(err)
			}
		}
	case "number", "integer":
		value, ok := arg.(float64)
		if !ok {
			return f.fail(fmt.Errorf(errNotNumberFmt, f.Name))
		}
		if f.Type == "integer" && value != math.Trunc(value) {
			return f.fail(fmt.Errorf("%s 必须是整数", f.Name))
		}
		if err := checkRange(f.Name, value, f.Min, f.Max); err != nil {
			return f.fail(err)
		}
	}
	return nil
}

// checkObject 在 JSON 文本进入总线之前拒绝「不是对象」的输入，例如数组。
func checkObject(raw []byte) error {
	var args map[string]any
	if err := json.Unmarshal(raw, &args); err != nil {
		return err
	}
	if args == nil { // JSON 的 null 解码后是 nil map，也不是对象
		return errors.New("参数必须是 JSON 对象")
	}
	return nil
}

// checkRange 按说明书里的上下界检查数字。没写的那一侧不检查。
func checkRange(name string, value float64, min, max *float64) error {
	if min != nil && value < *min {
		return fmt.Errorf("%s 必须大于等于 %g", name, *min)
	}
	if max != nil && value > *max {
		return fmt.Errorf("%s 必须小于等于 %g", name, *max)
	}
	return nil
}

// checkNonEmpty 去掉空白后为空就拒绝。
func checkNonEmpty(name, value string) error {
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("%s 不能为空", name)
	}
	return nil
}

// lookup 按点号路径往对象里找。中途缺键、值为 null，或某一层不是对象，都算没出现。不展开数组。
func lookup(args map[string]any, name string) (any, bool) {
	current := any(args)
	for _, part := range strings.Split(name, ".") {
		obj, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		next, ok := obj[part]
		if !ok || next == nil {
			return nil, false
		}
		current = next
	}
	return current, true
}
