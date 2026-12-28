package main

import (
	"context"
	"encoding/json"
	"time"
)

type ClipboardPolicy struct {
	ToRemote bool `json:"toRemote"`
	ToLocal  bool `json:"toLocal"`
}

// Unknown is deliberately distinct from a denial. Older SSH peers and direct
// VNC do not advertise policy; only the remote endpoint can authorize RFB text.
func parseClipboardPolicy(data []byte) *ClipboardPolicy {
	var policy struct {
		ToRemote *bool `json:"toRemote"`
		ToLocal  *bool `json:"toLocal"`
	}
	if len(data) > 1024 || json.Unmarshal(data, &policy) != nil || policy.ToRemote == nil || policy.ToLocal == nil {
		return nil
	}
	return &ClipboardPolicy{ToRemote: *policy.ToRemote, ToLocal: *policy.ToLocal}
}

func (s *session) lookupClipboardPolicy(ctx context.Context) *ClipboardPolicy {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	result := make(chan *ClipboardPolicy, 1)
	go func() {
		s.globalMu.Lock()
		defer s.globalMu.Unlock()
		if ctx.Err() != nil {
			return
		}
		ok, data, err := s.ssh.SendRequest("clipboard-policy@jumpvnc", true, nil)
		if !ok || err != nil {
			result <- nil
			return
		}
		result <- parseClipboardPolicy(data)
	}()
	select {
	case p := <-result:
		return p
	case <-ctx.Done():
		return nil
	}
}
