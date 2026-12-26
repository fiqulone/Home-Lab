package network

import (
	"net"
	"net/netip"
	"regexp"
)

type Interface struct {
	Name      string   `json:"name"`
	Up        bool     `json:"up"`
	Addresses []string `json:"addresses"`
}

var validName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,14}$`)

func Private(raw string) bool {
	ip, err := netip.ParseAddr(raw)
	return err == nil && ip.Zone() == "" && (ip.Unmap().IsPrivate() || ip.IsLoopback())
}

func Interfaces() ([]Interface, error) {
	list, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	items := []Interface{}
	for _, dev := range list {
		if !validName.MatchString(dev.Name) || dev.Name == "auto" {
			continue
		}
		addrs, e := dev.Addrs()
		if e != nil {
			return nil, e
		}
		item := Interface{Name: dev.Name, Up: dev.Flags&net.FlagUp != 0, Addresses: []string{}}
		for _, addr := range addrs {
			if prefix, e := netip.ParsePrefix(addr.String()); e == nil && Private(prefix.Addr().String()) {
				item.Addresses = append(item.Addresses, prefix.String())
			}
		}
		items = append(items, item)
	}
	return items, nil
}

func Allowed(name string, items []Interface) bool {
	if name == "auto" {
		return true
	}
	for _, item := range items {
		if item.Name == name && validName.MatchString(name) && item.Up && len(item.Addresses) > 0 {
			return true
		}
	}
	return false
}
