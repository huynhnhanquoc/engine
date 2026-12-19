package application

import (
	"net"

	"github.com/huynhnhanquoc/engine/host"
)

func (a *Application) Run(h *host.Host) error {
	listeners, err := a.Listeners()
	if err != nil {
		return err
	}
	defer func() {
		for _, ln := range listeners {
			_ = ln.Close()
		}
	}()

	errs := make(chan error, 3)
	running := 0

	if w := a.Config.Website; w != nil {
		webListeners := pickListeners(listeners, w.Config.Listen)
		running++
		go func() {
			errs <- w.Run(webListeners, h, a.Config.Memory)
		}()
	}

	if running == 0 {
		return nil
	}
	return <-errs
}

func pickListeners(all []net.Listener, wanted []string) []net.Listener {
	ports := make(map[string]bool, len(wanted))
	for _, addr := range wanted {
		_, port, _ := net.SplitHostPort(addr)
		ports[port] = true
	}
	var out []net.Listener
	for _, ln := range all {
		_, port, _ := net.SplitHostPort(ln.Addr().String())
		if ports[port] {
			out = append(out, ln)
		}
	}
	return out
}
