package main

import (
	"fmt"
	"os"

	"toolbus"
)

// registerTools 从命令行读说明书和基地址，登记到总线上。
func registerTools(bus *toolbus.Bus) error {
	if len(os.Args) != 3 {
		return fmt.Errorf("用法: toolbus <说明书路径> <基地址>")
	}
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		return fmt.Errorf("读说明书失败: %w", err)
	}
	_, err = bus.Register(data, os.Args[2])
	return err
}
