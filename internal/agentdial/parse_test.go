package agentdial

import "testing"

func TestParseControlAddress(t *testing.T) {
	cases := []struct {
		in, base, ws string
		ok           bool
	}{
		{"edge:8091", "http://edge:8091", "ws://edge:8091/control/ws", true},
		{"edge", "http://edge:8091", "ws://edge:8091/control/ws", true},
		{"https://edge.example:9443", "https://edge.example:9443", "wss://edge.example:9443/control/ws", true},
		{"http://10.0.0.5:8091/", "http://10.0.0.5:8091", "ws://10.0.0.5:8091/control/ws", true},
		{"", "", "", false},
		{"ftp://x", "", "", false},
	}
	for _, tc := range cases {
		base, ws, err := parseControlAddress(tc.in)
		if tc.ok {
			if err != nil {
				t.Fatalf("%q: unexpected err %v", tc.in, err)
			}
			if base != tc.base || ws != tc.ws {
				t.Fatalf("%q: got base=%q ws=%q want base=%q ws=%q", tc.in, base, ws, tc.base, tc.ws)
			}
		} else if err == nil {
			t.Fatalf("%q: expected error", tc.in)
		}
	}
}
