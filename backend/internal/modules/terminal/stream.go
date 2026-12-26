package terminal

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"strings"
	"time"
)

type Channel interface {
	Run(string) bool
	Close()
}
type stream struct {
	net.Conn
	reader *bufio.Reader
	stop   func() bool
}

func Result(op string) string {
	switch op {
	case "uid":
		return "33"
	case "pwd":
		return "/data"
	case "tty":
		return "PTY"
	}
	var rows, cols int
	if len(op) <= 12 && strings.HasPrefix(op, "size ") {
		if n, e := fmt.Sscanf(op, "size %d %d", &rows, &cols); e == nil && n == 2 && rows >= 8 && rows <= 80 && cols >= 20 && cols <= 240 && op == fmt.Sprintf("size %d %d", rows, cols) {
			return op[5:]
		}
	}
	return ""
}
func Connect(ctx context.Context, target Target) (Channel, error) {
	conn, err := (&net.Dialer{Timeout: time.Second}).DialContext(ctx, "unix", "/run/homelabs-console.sock")
	if err != nil {
		return nil, err
	}
	c := &stream{Conn: conn, reader: bufio.NewReaderSize(conn, 64), stop: context.AfterFunc(ctx, func() { conn.Close() })}
	if conn.SetDeadline(time.Now().Add(8*time.Second)) != nil || json.NewEncoder(conn).Encode(struct{ Name, Revision string }{target.Name, target.Revision}) != nil || !c.ready() {
		c.Close()
		return nil, io.ErrUnexpectedEOF
	}
	return c, nil
}
func (c *stream) ready() bool {
	line, err := c.reader.ReadSlice('\n')
	return err == nil && string(line) == "OK\n"
}
func (c *stream) Run(op string) bool {
	if Result(op) == "" || c.SetDeadline(time.Now().Add(5*time.Second)) != nil {
		return false
	}
	_, err := fmt.Fprintln(c.Conn, op)
	return err == nil && c.ready()
}
func (c *stream) Close() { c.stop(); c.Conn.Close() }
