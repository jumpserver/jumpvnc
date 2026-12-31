package main

// SSH and password are standalone pages, outside the folding list.
func (p *managementWindow) detailControl(c panelControl, width uintptr) panelControl {
	width = min(width, 840)
	c.x -= min(c.x, 268)
	c.y -= min(c.y, 78)
	// Bound the account and password fields even on a multi-monitor desktop.
	extra := min(width, 804) - 452
	switch c.handle {
	case p.sshListenInput:
		c.w += extra / 2
	case p.layout.sshUserLabel, p.sshUserInput:
		c.x += extra / 2
		c.w += extra - extra/2
	case p.sshSave, p.passwordSave:
		c.x = 0
	case p.connectionCopy:
		c.x = 128
	case p.passwordShow:
		c.x += extra
	case p.fingerprint, p.sshHint, p.sshNotice, p.passwordCurrent, p.passwordInput, p.passwordHint:
		c.w += extra
	}
	c.w = min(c.w, width-c.x)
	return c
}
