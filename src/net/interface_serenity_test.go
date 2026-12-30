// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package net

import (
	"slices"
	"testing"
)

func TestParseAdapters(t *testing.T) {
	const loop = `{"name":"loop","class_name":"LoopbackAdapter","mac_address":"00:00:00:00:00:00","ipv4_address":"127.0.0.1","ipv4_netmask":"255.0.0.0","packets_in":3,"link_up":true,"link_speed":-1,"mtu":65522}`
	want := adapter{Name: "loop", Class: "LoopbackAdapter", MTU: 65522, MAC: "00:00:00:00:00:00", LinkUp: true, Address: "127.0.0.1", Netmask: "255.0.0.0"}
	for _, tt := range []struct {
		in   string
		want []adapter
	}{
		{"[]", nil},
		{" [ { } ]\n", []adapter{{}}},
		{"[" + loop + "]", []adapter{want}},
		{"[" + loop + `, {"name" : "a\"\\b", "link_up": false, "new": null}]`, []adapter{want, {Name: `a"\b`}}},
	} {
		got, err := parseAdapters(tt.in)
		if err != nil || !slices.Equal(got, tt.want) {
			t.Errorf("parseAdapters(%q) = %+v, %v; want %+v", tt.in, got, err, tt.want)
		}
	}
	for _, in := range []string{"", "[", "{}", "[{]", "[{}", "[{}{}]", "[,{}]", "[] x", `[{"name"}]`, `[{"name":}]`, `[{"name":"a]`, `[{"name":"\`, `[{"name":"\n"}]`, `[{"mtu":"x"}]`, `[{"mtu":1 "name":"a"}]`} {
		if got, err := parseAdapters(in); err == nil {
			t.Errorf("parseAdapters(%q) = %+v, want an error", in, got)
		}
	}
}
