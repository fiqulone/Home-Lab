package docker

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"strconv"
	"strings"
)

type bindings map[string][]struct{ HostPort string }

func published(raw []byte, count int) ([]int, error) {
	ports := []int{}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != count {
		return nil, errors.New("incomplete inventory")
	}
	for _, line := range lines {
		var item struct{ Configured, Active bindings }
		if !json.Valid([]byte(line)) || !strings.HasPrefix(line, "{") {
			return nil, errors.New("invalid inventory")
		}
		if err := json.Unmarshal([]byte(line), &item); err != nil {
			return nil, err
		}
		for _, group := range []bindings{item.Configured, item.Active} {
			for key, list := range group {
				if !strings.HasSuffix(key, "/tcp") {
					continue
				}
				for _, binding := range list {
					if binding.HostPort == "" || binding.HostPort == "0" {
						continue
					}
					n, err := strconv.Atoi(binding.HostPort)
					if err != nil || n < 1 || n > 65535 {
						return nil, errors.New("unknown port")
					}
					ports = append(ports, n)
				}
			}
		}
	}
	return ports, nil
}

var regexpID = regexp.MustCompile(`^[a-f0-9]{64}$`)

func Ports(ctx context.Context, out io.Writer) error {
	return inspectPorts(ctx, out, "", "")
}

func inspectPorts(ctx context.Context, out io.Writer, old, next string) error {
	raw, err := command(ctx, "ps", "-aq", "--no-trunc")
	if err != nil {
		return err
	}
	ids := strings.Fields(string(raw))
	if len(ids) > 512 {
		return errors.New("inventory limit")
	}
	others := ids[:0]
	for _, id := range ids {
		if !regexpID.MatchString(id) {
			return errors.New("invalid id")
		}
		if id != old && id != next {
			others = append(others, id)
		}
	}
	ids = others
	ports := []int{}
	if len(ids) > 0 {
		args := []string{"inspect", "--type=container", "--format", `{"Configured":{{json .HostConfig.PortBindings}},"Active":{{json .NetworkSettings.Ports}}}`}
		raw, err = command(ctx, append(args, ids...)...)
		if err != nil {
			return err
		}
		ports, err = published(raw, len(ids))
		if err != nil {
			return err
		}
	}
	return json.NewEncoder(out).Encode(ports)
}
