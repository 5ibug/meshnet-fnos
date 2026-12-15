package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

// logFile 是带大小上限的日志文件：超过 maxSize 时把当前文件改名为 .1（只保留一份旧日志）。
// 多个子进程的输出写入同一个 logFile，每行加上时间和来源。
type logFile struct {
	path    string
	maxSize int64
	perm    os.FileMode
	gid     int // 日志文件的属组（网页控制台以应用用户运行，需要能读日志），-1 表示不修改

	mu   sync.Mutex
	f    *os.File
	size int64
}

func openLog(path string, maxSize int64, gid int) (*logFile, error) {
	l := &logFile{path: path, maxSize: maxSize, perm: 0o640, gid: gid}
	if err := l.open(); err != nil {
		return nil, err
	}
	return l, nil
}

func (l *logFile) open() error {
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, l.perm)
	if err != nil {
		return err
	}
	if l.gid >= 0 {
		f.Chown(-1, l.gid)
	}
	f.Chmod(l.perm)
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	l.f, l.size = f, st.Size()
	return nil
}

func (l *logFile) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f == nil {
		return 0, os.ErrClosed
	}
	if l.size+int64(len(p)) > l.maxSize {
		l.f.Close()
		os.Rename(l.path, l.path+".1")
		if err := l.open(); err != nil {
			l.f = nil
			return 0, err
		}
	}
	n, err := l.f.Write(p)
	l.size += int64(n)
	return n, err
}

func (l *logFile) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f == nil {
		return nil
	}
	err := l.f.Close()
	l.f = nil
	return err
}

// Printf 写一行守护进程自己的日志。
func (l *logFile) Printf(format string, a ...any) {
	l.line("fnos", []byte(fmt.Sprintf(format, a...)))
}

func (l *logFile) line(tag string, b []byte) {
	var buf bytes.Buffer
	buf.WriteString(time.Now().Format("2006-01-02 15:04:05 "))
	buf.WriteString("[" + tag + "] ")
	buf.Write(bytes.TrimRight(b, "\r\n"))
	buf.WriteByte('\n')
	l.Write(buf.Bytes())
}

// prefixWriter 返回一个按行加前缀写入日志的 io.WriteCloser（用作子进程的标准输出）。
func (l *logFile) prefixWriter(tag string) io.WriteCloser {
	pr, pw := io.Pipe()
	go func() {
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 64*1024), 1024*1024)
		for sc.Scan() {
			l.line(tag, sc.Bytes())
		}
		io.Copy(io.Discard, pr) // 超长行：丢弃剩余内容，避免子进程阻塞
	}()
	return pw
}

// tailFile 返回文件最后 n 行（文件大时只读最后 256KB）。
func tailFile(path string, n int) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	const window = 256 * 1024
	off := int64(0)
	if st.Size() > window {
		off = st.Size() - window
	}
	b := make([]byte, st.Size()-off)
	if _, err := f.ReadAt(b, off); err != nil && err != io.EOF {
		return nil, err
	}
	if off > 0 {
		if i := bytes.IndexByte(b, '\n'); i >= 0 {
			b = b[i+1:] // 去掉不完整的第一行
		}
	}
	lines := bytes.Split(bytes.TrimRight(b, "\n"), []byte("\n"))
	if len(lines) == 1 && len(lines[0]) == 0 {
		return []string{}, nil
	}
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	out := make([]string, len(lines))
	for i, ln := range lines {
		out[i] = string(ln)
	}
	return out, nil
}
