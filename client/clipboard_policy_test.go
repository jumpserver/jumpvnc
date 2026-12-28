package main

import "testing"

func TestParseClipboardPolicy(t *testing.T) {
	for _, data := range []string{``, `{}`, `{"toRemote":false}`, `{"toRemote":true,"toLocal":null}`, `{"toRemote":"true","toLocal":true}`} {
		if parseClipboardPolicy([]byte(data)) != nil {
			t.Fatalf("accepted malformed policy %q", data)
		}
	}
	for _, tc := range []struct {
		wire              string
		toRemote, toLocal bool
	}{
		{`{"toRemote":true,"toLocal":false}`, true, false},
		{`{"toRemote":false,"toLocal":true}`, false, true},
		{`{"toRemote":false,"toLocal":false}`, false, false},
		{`{"toRemote":true,"toLocal":true}`, true, true},
	} {
		p := parseClipboardPolicy([]byte(tc.wire))
		if p == nil || p.ToRemote != tc.toRemote || p.ToLocal != tc.toLocal {
			t.Fatalf("unexpected policy: %+v", p)
		}
	}
}
