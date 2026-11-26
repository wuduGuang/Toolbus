package toolbus

//字节流处理

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

const maxFrameSize = 16 * 1024 * 1024

// ErrWriteFrame 表示响应帧没有写出去。
var ErrWriteFrame = errors.New("写帧失败")

// HandleFrame 从 r 读一帧，把正文交给 handle，再把返回的字节写成响应帧。
func HandleFrame(r *bufio.Reader, w io.Writer, handle func(data []byte) ([]byte, error)) error {
	data, err := ReadFrame(r)
	if err != nil {
		return err
	}
	body, err := handle(data)
	if err != nil {
		return err
	}
	if err := EncodeFrame(w, body); err != nil {
		return fmt.Errorf("%w: %v", ErrWriteFrame, err)
	}
	return nil
}

// readFrame 从 r 读出一字节帧，返回 JSON 正文。
func ReadFrame(r *bufio.Reader) ([]byte, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		if err == io.EOF && line == "" {
			return nil, io.EOF
		}
		return nil, err
	}
	line = strings.TrimRight(line, "\r\n")
	name, value, ok := strings.Cut(line, ":")
	if !ok {
		return nil, fmt.Errorf("没有找到冒号")
	}
	name = strings.TrimSpace(name)
	value = strings.TrimSpace(value)
	if !strings.EqualFold(name, "Content-Length") {
		return nil, fmt.Errorf("这帧坏了")
	}
	valueInt, err := strconv.Atoi(value)
	if err != nil {
		return nil, fmt.Errorf("这帧坏了")
	}
	if valueInt < 0 {
		return nil, fmt.Errorf("这帧坏了")
	}
	// 头和正文之间的空行。
	blank, err := r.ReadString('\n')
	if err != nil && !(err == io.EOF && blank != "") {
		return nil, err
	}
	if strings.TrimRight(blank, "\r\n") != "" {
		return nil, fmt.Errorf("这帧坏了")
	}
	if valueInt < 0 || valueInt > maxFrameSize {
		return nil, fmt.Errorf("这帧坏了")
	}
	buf := make([]byte, valueInt)
	if _, err = io.ReadFull(r, buf); err != nil {
		return nil, err
	}
	if !json.Valid(buf) {
		return nil, fmt.Errorf("这帧坏了")
	}
	return buf, nil
}

// EncodeFrame 把 JSON 正文按照协议写成一字节帧。长度按字节算，头和正文一次写出。
func EncodeFrame(w io.Writer, body []byte) error {
	frame := make([]byte, 0, len(body)+40)
	frame = append(frame, "Content-Length: "...)
	frame = strconv.AppendInt(frame, int64(len(body)), 10)
	frame = append(frame, "\r\n\r\n"...)
	frame = append(frame, body...)
	_, err := w.Write(frame)
	return err
}
