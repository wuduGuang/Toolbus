package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"toolbus"
)

// serve 从标准输入读帧，并把每一帧交给库里的 HandleFrame。
func serve(bus *toolbus.Bus) {
	reader := bufio.NewReader(os.Stdin)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
		err := toolbus.HandleFrame(reader, os.Stdout, func(data []byte) ([]byte, error) {
			return toolbus.Handle(ctx, bus, data)
		})
		cancel()
		if err == nil {
			continue
		}
		if err == io.EOF {
			return
		}
		fmt.Fprintln(os.Stderr, err)
		if errors.Is(err, toolbus.ErrWriteFrame) {
			return
		}
	}
}
