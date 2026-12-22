// Local servers started by background commands: when the command names a
// local port, the panel's web tab opens the page once the server answers.
package app

import (
	"context"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"yy/internal/applog"
)

const (
	// localServiceWait is how long a background command gets to start its
	// local server before yy stops watching for it.
	localServiceWait = 60 * time.Second
	// localServicePoll is how often the server is probed while waiting.
	localServicePoll = 300 * time.Millisecond
	// localServiceDial is the connect timeout of one probe.
	localServiceDial = 250 * time.Millisecond
)

var (
	// localURLRe finds an http(s) URL on the local machine.
	localURLRe = regexp.MustCompile(`(?i)https?://(?:localhost|127\.0\.0\.1|\[::1\]):\d{2,5}(?:/[^\s"'` + "`" + `]*)?`)
	// localHostRe finds a bare localhost:port or 127.0.0.1:port.
	localHostRe = regexp.MustCompile(`(?i)\b(?:localhost|127\.0\.0\.1|\[::1\]):(\d{2,5})\b`)
	// localPortRe finds a port flag: --port 5173, --port=5173, -p 5173.
	localPortRe = regexp.MustCompile(`(?i)(?:--port|--listen-port|-p)(?:=|\s+)(\d{2,5})\b`)
	// localEnvRe finds a PORT=5173 in front of a command.
	localEnvRe = regexp.MustCompile(`(?i)\bPORT=(\d{2,5})\b`)
)

// localService is a local server a background command starts: the port it
// listens on and the page named in the command, when one was.
type localService struct {
	port string
	url  string
}

// localServiceOf reads the local address a command starts a server on: an
// http(s) URL on localhost or 127.0.0.1, a bare localhost:port, a port flag
// (--port 5173, --port=5173, -p 5173) or PORT=5173. It returns nil when the
// command names no local port.
func localServiceOf(command string) *localService {
	if raw := localURLRe.FindString(command); raw != "" {
		if svc := serviceFromURL(strings.TrimRight(raw, `"'`+"`")); svc != nil {
			return svc
		}
	}
	if raw := localHostRe.FindStringSubmatch(command); raw != nil {
		if validPort(raw[1]) {
			host := strings.ToLower(raw[0][:strings.LastIndex(raw[0], ":")])
			return &localService{port: raw[1], url: "http://" + host + ":" + raw[1] + "/"}
		}
	}
	for _, re := range []*regexp.Regexp{localPortRe, localEnvRe} {
		if m := re.FindStringSubmatch(command); m != nil && validPort(m[1]) {
			return &localService{port: m[1]}
		}
	}
	return nil
}

// serviceFromURL reads an explicit http(s) URL on the local machine.
func serviceFromURL(raw string) *localService {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return nil
	}
	host := strings.ToLower(u.Hostname())
	if host != "localhost" && host != "127.0.0.1" && host != "::1" {
		return nil
	}
	port := u.Port()
	if !validPort(port) {
		return nil
	}
	if u.Path == "" {
		u.Path = "/"
	}
	return &localService{port: port, url: u.String()}
}

// validPort reports whether s names a port a server may listen on.
func validPort(s string) bool {
	n, err := strconv.Atoi(s)
	return err == nil && n > 0 && n <= 65535
}

// watchLocalService waits until the local server the command names answers,
// then opens its page in the panel's web tab. It stops when the task ends or
// is stopped, and opens nothing then.
func (a *app) watchLocalService(taskCtx context.Context, id int, command string) {
	svc := localServiceOf(command)
	if svc == nil {
		return
	}
	applog.Printf("background task %d: waiting for a local server on port %s", id, svc.port)
	deadline := time.Now().Add(localServiceWait)
	for {
		if taskCtx.Err() != nil {
			return
		}
		if page := probeLocalService(svc); page != "" {
			a.post(func() {
				if taskCtx.Err() != nil {
					return
				}
				applog.Printf("background task %d: local server answered, opening %s", id, page)
				a.openLocalService(page)
			})
			return
		}
		if time.Now().After(deadline) {
			return
		}
		select {
		case <-taskCtx.Done():
			return
		case <-time.After(localServicePoll):
		}
	}
}

// probeLocalService connects to the service's port: 127.0.0.1 first, then
// the IPv6 loopback. It returns the page to open once the server answers,
// or "" while it does not.
func probeLocalService(svc *localService) string {
	if conn, err := net.DialTimeout("tcp", "127.0.0.1:"+svc.port, localServiceDial); err == nil {
		_ = conn.Close()
		if svc.url != "" {
			return svc.url
		}
		return "http://127.0.0.1:" + svc.port + "/"
	}
	if conn, err := net.DialTimeout("tcp", "[::1]:"+svc.port, localServiceDial); err == nil {
		_ = conn.Close()
		if svc.url != "" {
			return svc.url
		}
		return "http://localhost:" + svc.port + "/"
	}
	return ""
}

// openLocalService brings the panel up on its web tab and loads the local
// server's page there. Main thread.
func (a *app) openLocalService(page string) {
	if a.panel != nil {
		a.panel.Set(true)
	}
	if a.panelTab != nil {
		a.panelTab.Set(tabWeb)
	}
	a.openPage(page)
}
