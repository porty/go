// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package net

import (
	"errors"
	"os"
	"syscall"
)

type adapter struct {
	Name    string
	Class   string
	MTU     int
	MAC     string
	LinkUp  bool
	Address string
	Netmask string
}

// SysFS and SIOCGIFINDEX both enumerate NetworkingManagement in order.
// Indices start at one, including the loopback adapter.
func adapters() ([]adapter, error) {
	b, err := os.ReadFile("/sys/kernel/net/adapters")
	if err != nil {
		return nil, err
	}
	return parseAdapters(string(b))
}

var errAdapters = errors.New("invalid data in /sys/kernel/net/adapters")

// parseAdapters parses the JSON array of flat objects that the kernel generates.
// Package encoding/json isn't available here, because its tests import net.
func parseAdapters(s string) ([]adapter, error) {
	p := adapterParser{s: s}
	var list []adapter
	if !p.accept('[') {
		return nil, errAdapters
	}
	for !p.accept(']') {
		if len(list) > 0 && !p.accept(',') || !p.accept('{') {
			return nil, errAdapters
		}
		var a adapter
		for first := true; !p.accept('}'); first = false {
			if !first && !p.accept(',') {
				return nil, errAdapters
			}
			key, ok := p.str()
			if !ok || !p.accept(':') {
				return nil, errAdapters
			}
			value, ok := p.value()
			if !ok {
				return nil, errAdapters
			}
			switch key {
			case "name":
				a.Name = value
			case "class_name":
				a.Class = value
			case "mtu":
				n, i, ok := dtoi(value)
				if !ok || i != len(value) {
					return nil, errAdapters
				}
				a.MTU = n
			case "mac_address":
				a.MAC = value
			case "link_up":
				a.LinkUp = value == "true"
			case "ipv4_address":
				a.Address = value
			case "ipv4_netmask":
				a.Netmask = value
			}
		}
		list = append(list, a)
	}
	if p.skipSpace(); p.s != "" {
		return nil, errAdapters
	}
	return list, nil
}

type adapterParser struct{ s string }

func (p *adapterParser) skipSpace() {
	for p.s != "" && (p.s[0] == ' ' || p.s[0] == '\t' || p.s[0] == '\r' || p.s[0] == '\n') {
		p.s = p.s[1:]
	}
}

func (p *adapterParser) accept(c byte) bool {
	p.skipSpace()
	if p.s == "" || p.s[0] != c {
		return false
	}
	p.s = p.s[1:]
	return true
}

// str parses a string. The kernel only has to escape quotes and backslashes in the strings it uses.
func (p *adapterParser) str() (string, bool) {
	if !p.accept('"') {
		return "", false
	}
	var b []byte
	for i := 0; i < len(p.s); i++ {
		switch c := p.s[i]; c {
		case '"':
			p.s = p.s[i+1:]
			return string(b), true
		case '\\':
			i++
			if i == len(p.s) || p.s[i] != '"' && p.s[i] != '\\' && p.s[i] != '/' {
				return "", false
			}
			b = append(b, p.s[i])
		default:
			b = append(b, c)
		}
	}
	return "", false
}

// value parses a string, number, boolean or null.
func (p *adapterParser) value() (string, bool) {
	p.skipSpace()
	if p.s != "" && p.s[0] == '"' {
		return p.str()
	}
	i := 0
	for i < len(p.s) && (p.s[i] == '-' || p.s[i] == '.' || '0' <= p.s[i] && p.s[i] <= '9' || 'a' <= p.s[i] && p.s[i] <= 'z') {
		i++
	}
	v := p.s[:i]
	p.s = p.s[i:]
	return v, i > 0
}

func interfaceTable(index int) ([]Interface, error) {
	list, err := adapters()
	if err != nil {
		return nil, err
	}
	var out []Interface
	for i, a := range list {
		if index != 0 && i+1 != index {
			continue
		}
		it := Interface{Index: i + 1, Name: a.Name, MTU: a.MTU}
		if a.Class == "LoopbackAdapter" {
			it.Flags = FlagLoopback | FlagUp | FlagRunning
		} else {
			it.HardwareAddr, err = ParseMAC(a.MAC)
			if err != nil {
				return nil, err
			}
			it.Flags = FlagBroadcast | FlagMulticast
			if a.LinkUp {
				it.Flags |= FlagUp | FlagRunning
			}
		}
		out = append(out, it)
	}
	return out, nil
}

func interfaceAddrTable(ifi *Interface) ([]Addr, error) {
	list, err := adapters()
	if err != nil {
		return nil, err
	}
	var out []Addr
	for i, a := range list {
		if ifi != nil && ifi.Index != i+1 {
			continue
		}
		if ip, mask := ParseIP(a.Address), ParseIP(a.Netmask).To4(); ip != nil && mask != nil {
			out = append(out, &IPNet{IP: ip, Mask: IPMask(mask)})
		}
	}
	return out, nil
}

func interfaceMulticastAddrTable(*Interface) ([]Addr, error) { return nil, syscall.ENOTSUP }
