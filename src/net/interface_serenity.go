// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package net

import (
	"encoding/json"
	"os"
	"syscall"
)

type adapter struct {
	Name    string
	Class   string `json:"class_name"`
	MTU     int
	MAC     string `json:"mac_address"`
	LinkUp  bool   `json:"link_up"`
	Address string `json:"ipv4_address"`
	Netmask string `json:"ipv4_netmask"`
}

// SysFS and SIOCGIFINDEX both enumerate NetworkingManagement in order.
// Indices start at one, including the loopback adapter.
func adapters() ([]adapter, error) {
	b, err := os.ReadFile("/sys/kernel/net/adapters")
	if err != nil {
		return nil, err
	}
	var a []adapter
	err = json.Unmarshal(b, &a)
	return a, err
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
		if ip, mask := ParseIP(a.Address).To4(), ParseIP(a.Netmask).To4(); ip != nil && mask != nil {
			out = append(out, &IPNet{IP: ip, Mask: IPMask(mask)})
		}
	}
	return out, nil
}

func interfaceMulticastAddrTable(*Interface) ([]Addr, error) { return nil, syscall.ENOTSUP }
