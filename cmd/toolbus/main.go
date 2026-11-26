package main

import (
	"fmt"
	"os"

	"toolbus"
)

// main 启动总线，登记工具，再按帧调度调用。
func main() {
	bus, err := toolbus.New("calls.jsonl")
	if err != nil {
		fmt.Fprintln(os.Stderr, "启动失败:", err)
		os.Exit(1)
	}
	defer bus.Close()

	if err := registerTools(bus); err != nil {
		fmt.Fprintln(os.Stderr, "登记失败:", err)
		os.Exit(1)
	}
	serve(bus)
}
