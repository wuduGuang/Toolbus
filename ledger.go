package toolbus

import (
	"bytes"
	"encoding/json"
	"os"
	"sync"
)

// LedgerRaw 是工具日志里的一次调用记录，对应一次调用。
type LedgerRaw struct {
	Id    int    `json:"id"`
	Name  string `json:"name"`
	Ok    bool   `json:"ok"`
	Ms    int64  `json:"ms"`
	Error string `json:"error"`
}

// Ledger 是JSONL 工具日志。nextId 在打开时从文件最后一行算出，之后只在内存里递增。
type Ledger struct {
	mu     sync.Mutex
	file   *os.File
	nextId int
}

// searchLastId 从文件尾部往回读，找到最后一行并返回它的 id。空文件返回 0。
func (l *Ledger) searchLastId() (int, error) {
	f := l.file
	info, err := f.Stat()
	if err != nil {
		return 0, err
	}
	size := info.Size()
	if size == 0 {
		return 0, nil
	}
	chunk := int64(4096)
	var line []byte
	for {
		if chunk > size {
			chunk = size
		}
		buf := make([]byte, chunk)
		_, err = f.ReadAt(buf, size-chunk)
		if err != nil {
			return 0, err
		}
		buf = bytes.TrimRight(buf, "\r\n")
		index := bytes.LastIndexByte(buf, '\n')
		if index != -1 {
			line = buf[index+1:]
			break
		}
		if chunk == size {
			line = buf
			break
		}
		chunk *= 2
	}
	var rec LedgerRaw
	if err := json.Unmarshal(line, &rec); err != nil {
		return 0, err
	}
	return rec.Id, nil
}

// openLedger 打开或创建账本文件，调用searchLastId读出最后一行的 id。
func openLedger(path string) (*Ledger, error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		return nil, err
	}
	l := &Ledger{file: f}
	lastId, err := l.searchLastId()
	if err != nil {
		f.Close()
		return nil, err
	}
	l.nextId = lastId + 1
	return l, nil
}

// write 给这一行分配 id 并追加到文件末尾。写成功后 id 才递增。
func (l *Ledger) write(rec LedgerRaw) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	rec.Id = l.nextId
	data, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if _, err := l.file.Write(data); err != nil {
		return err
	}
	l.nextId++
	return nil
}

// Close 关闭工具日志文件。
func (l *Ledger) Close() error {
	return l.file.Close()
}
