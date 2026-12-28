package vnc

// The same Windows session can move between RDP and the physical console.
type DesktopSession struct {
	ID  uint32
	RDP bool
}

// Match the last active RDP session in Windows enumeration order.
func selectDesktopSession(console uint32, active []uint32, protocol func(uint32) (uint16, error)) (DesktopSession, error) {
	for i := len(active) - 1; i >= 0; i-- {
		id := active[i]
		if id == 0 || id == ^uint32(0) || id == console {
			continue
		}
		kind, err := protocol(id)
		if err != nil {
			return DesktopSession{}, err
		}
		if kind == 2 { // WTS_PROTOCOL_TYPE_RDP
			return DesktopSession{ID: id, RDP: true}, nil
		}
	}
	return DesktopSession{ID: console}, nil
}
