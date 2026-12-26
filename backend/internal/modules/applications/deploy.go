package applications

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"time"
)

type Operation struct {
	Confirm  string `json:"confirm,omitempty"`
	Action   string `json:"action"`
	Revision string `json:"revision"`
	Draft    Draft  `json:"draft"`
}

type Installed struct {
	Runtime  *Runtime `json:"runtime,omitempty"`
	Logs     []string `json:"logs,omitempty"`
	URL      string   `json:"url,omitempty"`
	Draft    Draft    `json:"draft"`
	Previous *Draft   `json:"previous,omitempty"`
	Revision string   `json:"revision"`
	Status   string   `json:"status"`
}

type Runtime struct {
	State    string `json:"state"`
	Started  string `json:"started"`
	Restarts int    `json:"restarts"`
	CPU      string `json:"cpu"`
	Memory   string `json:"memory"`
	Network  string `json:"network"`
	PIDs     string `json:"pids"`
}

type Report struct {
	Progress int         `json:"progress"`
	Items    []Installed `json:"items,omitempty"`
}

func ValidName(name string) bool { return appName.MatchString(name) }

func (op Operation) Valid() bool {
	if op.Action == "purge" && op.Confirm != op.Draft.Name || op.Action != "purge" && op.Confirm != "" {
		return false
	}
	switch op.Action {
	case "install":
		if op.Revision != "" {
			return false
		}
	case "redeploy", "rollback", "start", "stop", "restart", "remove", "purge":
		if len(op.Revision) != 26 {
			return false
		}
	default:
		return false
	}
	d := op.Draft
	return d.Image == "docker.io/library/adminer" && len(d.Ports) == 1 && d.Ports[0].Container == 8080 && len(d.Secrets) == 0 && len(d.Mounts) == 0 && d.Validate(nil).Valid
}

func Exchange(ctx context.Context, op Operation, step func(int) error) ([]Installed, error) {
	dial := net.Dialer{Timeout: 2 * time.Second}
	c, err := dial.DialContext(ctx, "unix", "/run/homelabs-deploy.sock")
	if err != nil {
		return nil, err
	}
	defer c.Close()
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	timeout := 5 * time.Minute
	if step == nil {
		timeout = 8 * time.Second
	}
	if err = c.SetDeadline(time.Now().Add(timeout)); err != nil {
		return nil, err
	}
	if err = json.NewEncoder(c).Encode(op); err != nil {
		return nil, err
	}
	dec := json.NewDecoder(c)
	last := 0
	for {
		var r Report
		if err = dec.Decode(&r); err != nil {
			return nil, err
		}
		if r.Progress == 100 {
			return r.Items, nil
		}
		if r.Progress <= last || r.Progress > 99 || step == nil {
			return nil, errors.New("invalid worker response")
		}
		last = r.Progress
		if err = step(last); err != nil {
			return nil, err
		}
	}
}
