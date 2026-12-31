package main

import (
	"context"
	"errors"

	"github.com/egoist/mygo"
)

// A child gets only its selected pixels. It has no Viewer session, credentials,
// network connection, or authority to use the owner's other desktop APIs.
type monitorWindow struct {
	owner      *mygo.Page
	connection *session
	screen     uint32
	label      string
}

func (m *monitorWindow) title(name string) string {
	return name + " · " + m.label + " — JumpVNC"
}

type monitorEvent struct {
	Session string `json:"session"`
	Screen  uint32 `json:"screen"`
	Data    string `json:"data"`
}

var monitorInput = mygo.NewEvent[monitorEvent]("monitor-input")
var monitorFrame = mygo.NewEvent[string]("monitor-frame")

func (m *monitorWindow) input(data string) {
	if m.connection.ctx.Err() == nil {
		monitorInput.EmitPage(m.owner, monitorEvent{m.connection.id, m.screen, data})
	}
}

func (v *Viewer) monitorPage(owner *mygo.Page, s *session, screen uint32) *mygo.Page {
	for page, m := range v.monitors {
		if m.owner == owner && m.connection == s && m.screen == screen {
			return page
		}
	}
	return nil
}

func (v *Viewer) OpenMonitor(ctx context.Context, id string, screen uint32, label string) error {
	state, err := v.caller(ctx)
	if err != nil {
		return err
	}
	s, err := state.desktop.sessionByID(id)
	if err != nil {
		return err
	}
	owner := mygo.CallerPage(ctx)
	mygo.RunOnMain(func() {
		if _, err = v.caller(ctx); err != nil || s.ctx.Err() != nil {
			return
		}
		if page := v.monitorPage(owner, s, screen); page != nil {
			if page.Window().IsMinimized() {
				page.Window().Restore()
			}
			page.Window().Focus()
			return
		}
		if v.monitors == nil {
			v.monitors = make(map[*mygo.Page]*monitorWindow)
		}
		m := &monitorWindow{owner, s, screen, label}
		win := mygo.NewWindow(mygo.WindowOptions{
			Title: m.title(state.tab.title),
			Width: 960, Height: 620, MinWidth: 320, MinHeight: 200,
			BackgroundColor: "#101217",
		})
		page := win.Page()
		v.monitors[page] = m
		page.OnContextMenu(filterViewerContextMenu)
		page.OnPageTitleUpdated(func(e *mygo.TitleEvent) { e.PreventDefault() })
		stop := context.AfterFunc(s.ctx, func() {
			mygo.RunOnMain(func() {
				if v.monitors[page] == m {
					win.Destroy()
				}
			})
		})
		win.OnClosed(func() {
			stop()
			delete(v.monitors, page)
			m.input("closed")
		})
		if err = page.LoadURL("/monitor.html"); err != nil {
			win.Destroy()
		}
	})
	return err
}

func (v *Viewer) MonitorInput(ctx context.Context, data string) {
	if len(data) > 1024 {
		return
	}
	page := mygo.CallerPage(ctx)
	mygo.RunOnMain(func() {
		if m := v.monitors[page]; m != nil {
			m.input(data)
		}
	})
}

func (v *Viewer) MonitorFrame(ctx context.Context, id string, screen uint32, data string) error {
	s, err := v.callerSession(ctx, id)
	if err != nil {
		return err
	}
	owner := mygo.CallerPage(ctx)
	mygo.RunOnMain(func() {
		page := v.monitorPage(owner, s, screen)
		if page == nil || s.ctx.Err() != nil {
			err = errors.New("显示器窗口已关闭")
			return
		}
		err = monitorFrame.EmitPage(page, data)
	})
	return err
}
