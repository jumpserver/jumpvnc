package vnc

import (
	"context"
	"errors"
	"log/slog"
	"sync/atomic"
	"time"
)

var errDesktopChanged = errors.New("Windows desktop session changed")

// Keep the RFB connection on the host, but permanently revoke the original
// worker's credentials at handoff, even if Windows later reuses its session ID.
func (d Desktop) followSession(current *atomic.Uint32) Desktop {
	host := d
	host.currentSession = current
	host.lifetime = nil
	if d.Control != nil {
		host.Control = func(ctx context.Context, op ConsoleOperation, account string, password []byte) bool {
			ctx, cancel := d.Context(ctx)
			defer cancel()
			return ctx.Err() == nil && d.Control(ctx, op, account, password) && d.lifetime.Err() == nil && ctx.Err() == nil
		}
		host.ConsoleAccount = func() string {
			if d.lifetime.Err() != nil {
				return ""
			}
			return d.ConsoleAccount()
		}
	}
	return host
}

// SuperviseConsole keeps the SSH service available while Windows has no desktop
// or the old capture process is being replaced. Each dial belongs to one worker.
func SuperviseConsole(parent context.Context, start func(context.Context) (Backend, error), log *slog.Logger) Backend {
	ctx, cancel := context.WithCancel(parent)
	type worker struct {
		backend  Backend
		lifetime context.Context
	}
	ready := make(chan worker)
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		for ctx.Err() == nil {
			backend, err := start(ctx)
			if err == nil {
				life, retire := context.WithCancel(ctx)
				current := worker{backend, life}
			serve:
				for {
					select {
					case ready <- current:
					case err = <-backend.Exited:
						break serve
					case <-ctx.Done():
						break serve
					}
				}
				retire()
				backend.Stop()
			}
			if ctx.Err() != nil {
				return
			}
			if errors.Is(err, errDesktopChanged) {
				continue
			}
			if err != nil {
				log.Warn("vnc.console.retry", "error", err)
			} else {
				log.Info("vnc.console.restarting")
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
			}
		}
	}()
	return Backend{
		Stop: func() { cancel(); <-stopped },
		Dial: func(dialCtx context.Context) (Desktop, error) {
			for {
				select {
				case <-ctx.Done():
					return Desktop{}, ctx.Err()
				case <-dialCtx.Done():
					return Desktop{}, dialCtx.Err()
				case current := <-ready:
					desktop, err := current.backend.Dial(dialCtx)
					if current.lifetime.Err() != nil {
						if err == nil {
							desktop.Close()
						}
						continue
					}
					if err == errDesktopChanged {
						// A new connection may arrive before the session monitor retires this worker.
						select {
						case <-dialCtx.Done():
							return Desktop{}, dialCtx.Err()
						case <-current.lifetime.Done():
						case <-time.After(100 * time.Millisecond):
						}
						continue
					}
					if err != nil {
						return Desktop{}, err
					}
					desktop.lifetime = current.lifetime
					return desktop, nil
				}
			}
		},
	}
}
