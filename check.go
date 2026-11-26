package toolbus

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
)

// SchemaSpec 是一个通过注册的工具的一个参数的说明。
type SchemaSpec struct {
	Name     string   `json:"name"`              // 可写成 ground.color，只往对象里走
	Type     string   `json:"type"`              // 只能是 "string"、"number"、"integer"、"float"、"array"
	Message  string   `json:"message,omitempty"` // 参数说明，包括概述和示例
	Required bool     `json:"required"`
	Enum     []string `json:"enum,omitempty"` // 仅 string
	Min      *float64 `json:"min,omitempty"`  // 仅 number、integer、float
	Max      *float64 `json:"max,omitempty"`
	NonEmpty bool     `json:"nonEmpty,omitempty"` // 仅 string，去掉空白后为空就拒绝

	// 数组约束
	ItemsType string   `json:"itemsType,omitempty"`
	ItemsEnum []string `json:"itemsEnum,omitempty"`
	MinItems  *int     `json:"minItems,omitempty"`
	MaxItems  *int     `json:"maxItems,omitempty"`

	ErrorMessage string `json:"errorMessage,omitempty"` // 写了就用这一句代替具体校验错误

}

// Schema 是一个工具所需调用的所有参数的说明书。
type Schema struct {
	Fields []SchemaSpec
}

// check 按说明书检查 args。第一个不通过的字段就返回错误。通过返回 nil。失败时调用方不得执行工具函数。
func (s Schema) check(args map[string]any) error {
	for _, field := range s.Fields {
		if err := field.check(args); err != nil {
			return err
		}
	}
	return nil
}

// check 在工具调用时检查参数
func (f SchemaSpec) check(args map[string]any) error {
	arg, ok := lookup(args, f.Name)
	if !ok {
		if f.Required {
			return f.fail(fmt.Errorf("缺少 %s", f.Name))
		}
		return nil
	}
	switch f.Type {
	case "string":
		text, ok := arg.(string)
		if !ok {
			return f.fail(fmt.Errorf("%s 必须是字符串", f.Name))
		}
		if len(f.Enum) > 0 && !inEnum(text, f.Enum) {
			return f.fail(fmt.Errorf("%s 不在允许的值里", f.Name))
		}
		if f.NonEmpty {
			if err := checkNonEmpty(f.Name, text); err != nil {
				return f.fail(err)
			}
		}
	case "number", "integer", "float":
		value, ok := arg.(float64)
		if !ok {
			if f.Type == "float" {
				return f.fail(fmt.Errorf("%s 必须是浮点数", f.Name))
			}
			return f.fail(fmt.Errorf("%s 必须是数字", f.Name))
		}
		if f.Type == "integer" && value != math.Trunc(value) {
			return f.fail(fmt.Errorf("%s 必须是整数", f.Name))
		}
		if err := checkRange(f.Name, value, f.Min, f.Max); err != nil {
			return f.fail(err)
		}

	case "array":
		arr, ok := arg.([]any)
		if !ok {
			return f.fail(fmt.Errorf("%s 必须是数组", f.Name))
		}
		if err := checkArrayItem(f.Name, arr, f.ItemsType, f.ItemsEnum, f.MinItems, f.MaxItems); err != nil {
			return f.fail(err)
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

// fail 在说明书写了 ErrorMessage 时用这一句代替具体错误。没写则保留原来的句子。
func (f SchemaSpec) fail(err error) error {
	if f.ErrorMessage != "" {
		return errors.New(f.ErrorMessage)
	}
	return err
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

// checkArrayItem 检查一层数组的长度和元素。元素类型支持 string、number、integer、float。
func checkArrayItem(name string, array []any, itemsType string, enum []string, minItems, maxItems *int) error {
	size := len(array)
	if minItems != nil && size < *minItems {
		return fmt.Errorf("%s 至少需要 %d 个元素", name, *minItems)
	}
	if maxItems != nil && size > *maxItems {
		return fmt.Errorf("%s 最多允许 %d 个元素", name, *maxItems)
	}
	for i, item := range array {
		switch itemsType {
		case "":
			continue
		case "string":
			text, ok := item.(string)
			if !ok {
				return fmt.Errorf("%s[%d] 必须是字符串", name, i)
			}
			if len(enum) > 0 && !inEnum(text, enum) {
				return fmt.Errorf("%s[%d] 不在允许的字符串里", name, i)
			}
		case "number", "float":
			if _, ok := item.(float64); !ok {
				if itemsType == "float" {
					return fmt.Errorf("%s[%d] 必须是浮点数", name, i)
				}
				return fmt.Errorf("%s[%d] 必须是数字", name, i)
			}
		case "integer":
			value, ok := item.(float64)
			if !ok || value != math.Trunc(value) {
				return fmt.Errorf("%s[%d] 必须是整数", name, i)
			}
		default:
			return fmt.Errorf("%s 的元素类型暂只支持 string、number、integer 和 float", name)
		}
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
