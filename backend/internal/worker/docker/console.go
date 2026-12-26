package docker

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"github.com/creack/pty"
	"homelabs/internal/modules/applications"
	"homelabs/internal/modules/terminal"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const diagnosticScript = `test -t 1 && test "$PWD" = /data && stty -echo || exit 1
while read -r key real effective rest; do
 if test "$key" = Uid:; then
  test "$real" = 33 && test "$effective" = 33 || exit 1
  break
 fi
done </proc/self/status
test "$key" = Uid: || exit 1
echo READY
while read -r op rows cols; do
 case "$op" in
 uid) echo "$effective";;
 pwd) pwd -P;;
 tty) test -t 1 && echo PTY;;
 size) stty rows "$rows" cols "$cols" && stty size;;
 exit) exit 0;;
 *) exit 1;;
 esac
done`

type consolePTY struct {
	file  *os.File
	lines *bufio.Reader
	done  chan error
	cmd   *exec.Cmd
}

func startPTY(ctx context.Context, id string) (*consolePTY, error) {
	if !regexpID.MatchString(id) {
		return nil, denied
	}
	cmd := exec.CommandContext(ctx, "/usr/bin/docker", "--host", "unix:///run/docker.sock", "--config", "/etc/homelabs/docker-empty", "exec", "-it", "--user", "33:33", "--workdir", "/data", id, "/bin/sh", "-c", `exec timeout 125 /bin/sh -c "$1"`, "diagnostics", diagnosticScript)
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=/nonexistent", "TERM=dumb"}
	file, err := pty.StartWithSize(cmd, &pty.Winsize{Rows: 24, Cols: 80})
	if err != nil {
		return nil, err
	}
	c := &consolePTY{file: file, lines: bufio.NewReaderSize(file, 256), done: make(chan error, 1), cmd: cmd}
	go func() { c.done <- cmd.Wait() }()
	if !c.expect("READY") {
		c.close()
		return nil, denied
	}
	return c, nil
}

func (c *consolePTY) expect(want string) bool {
	timeout := time.AfterFunc(4*time.Second, func() { c.cmd.Process.Kill() })
	defer timeout.Stop()
	line, err := c.lines.ReadSlice('\n')
	return err == nil && strings.TrimRight(string(line), "\r\n") == want
}
func (c *consolePTY) run(op string) bool {
	result := terminal.Result(op)
	if result == "" {
		return false
	}
	_, err := fmt.Fprintln(c.file, op)
	return err == nil && c.expect(result)
}
func (c *consolePTY) close() bool {
	defer c.file.Close()
	fmt.Fprintln(c.file, "exit")
	select {
	case err := <-c.done:
		return err == nil
	case <-time.After(2 * time.Second):
		c.cmd.Process.Kill()
		<-c.done
		return false
	}
}
func ServeConsole(ctx context.Context, in io.Reader, out io.Writer) error {
	var req struct{ Name, Revision string }
	input := bufio.NewReaderSize(io.LimitReader(in, 8192), 256)
	line, err := input.ReadSlice('\n')
	if err != nil || json.Unmarshal(line, &req) != nil || !applications.ValidName(req.Name) {
		return denied
	}
	dir := filepath.Join(base, req.Name)
	if privateDir("/Panel", 0) != nil || privateDir("/Panel/HOME", 0) != nil || privateDir(base, os.Geteuid()) != nil || privateDir(dir, os.Geteuid()) != nil {
		return denied
	}
	r, err := load(dir)
	if err != nil || r.Revision != req.Revision || !approved(r.Draft) || status(ctx, r) != "online" {
		return denied
	}
	c, err := startPTY(ctx, r.ID)
	if err != nil {
		return err
	}
	defer c.close()
	for {
		if _, err = io.WriteString(out, "OK\n"); err != nil {
			return err
		}
		line, err = input.ReadSlice('\n')
		if err == io.EOF {
			return nil
		}
		if err != nil || ctx.Err() != nil {
			return denied
		}
		current, e := load(dir)
		if e != nil || current.ID != r.ID || current.Revision != r.Revision || !approved(current.Draft) || !c.run(string(line[:len(line)-1])) {
			return denied
		}
	}
}
