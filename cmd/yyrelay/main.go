// Command yyrelay runs yy's blind relay ("yy-relay/1"): a small server that
// lets a phone on another network reach a desktop at home. The desktop
// registers under the hash of its Ed25519 public key; the phone dials that
// key hash; the relay hands out a one-time ticket, the desktop attaches and
// the relay forwards binary frames verbatim. It never sees plaintext: yy's
// TLS session, certificate pinning and device tokens run end to end inside
// the tunnel, and the relay keeps no database.
//
// Listen on loopback behind a TLS reverse proxy (Caddy, nginx), or pass
// -tls-cert and -tls-key so the relay itself serves HTTPS/WSS. Set
// RELAY_TOKEN (or -token) to require a shared secret from every host and
// phone.
package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"yy/internal/relay"
	"yy/internal/relayproto"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	fs := flag.NewFlagSet("yyrelay", flag.ContinueOnError)
	listen := fs.String("listen", "127.0.0.1:8787", "listen address (host:port)")
	token := fs.String("token", os.Getenv("RELAY_TOKEN"), "shared token every host and phone must send (default $RELAY_TOKEN)")
	tlsCert := fs.String("tls-cert", "", "PEM certificate file; empty serves plain HTTP (put it behind a TLS proxy)")
	tlsKey := fs.String("tls-key", "", "PEM private key file that matches -tls-cert")
	heartbeat := fs.Duration("heartbeat", 25*time.Second, "how often a host control connection is pinged")
	ticketTTL := fs.Duration("ticket-ttl", 20*time.Second, "how long a phone waits for its desktop to attach")
	perHost := fs.Int("max-streams-per-host", 64, "most pending plus active streams one desktop may have")
	maxStreams := fs.Int("max-streams", 1024, "most pending plus active streams the relay may have")
	quiet := fs.Bool("quiet", false, "do not log relay events")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(os.Stderr, "yyrelay: unexpected argument:", fs.Arg(0))
		return 2
	}
	if (*tlsCert == "") != (*tlsKey == "") {
		fmt.Fprintln(os.Stderr, "yyrelay: -tls-cert and -tls-key must be given together")
		return 2
	}
	if *heartbeat <= 0 || *ticketTTL <= 0 || *perHost <= 0 || *maxStreams <= 0 {
		fmt.Fprintln(os.Stderr, "yyrelay: -heartbeat, -ticket-ttl and stream limits must be positive")
		return 2
	}
	ln, err := net.Listen("tcp", *listen)
	if err != nil {
		fmt.Fprintln(os.Stderr, "yyrelay:", err)
		return 1
	}
	audit := func(kind, detail string) {
		if !*quiet {
			log.Printf("%s %s", kind, detail)
		}
	}
	srv := relay.New(relay.Options{
		Token:             *token,
		Heartbeat:         *heartbeat,
		TicketTTL:         *ticketTTL,
		MaxStreamsPerHost: *perHost,
		MaxStreams:        *maxStreams,
		Audit:             audit,
	})
	httpSrv := &http.Server{
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	if *tlsCert != "" {
		cert, err := tls.LoadX509KeyPair(*tlsCert, *tlsKey)
		if err != nil {
			_ = ln.Close()
			fmt.Fprintln(os.Stderr, "yyrelay:", err)
			return 1
		}
		httpSrv.TLSConfig = &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
		ln = tls.NewListener(ln, httpSrv.TLSConfig)
	}
	scheme := "http"
	if *tlsCert != "" {
		scheme = "https"
	}
	authNote := "no token (open relay)"
	if *token != "" {
		authNote = "token required"
	}
	log.Printf("yyrelay (%s) listening on %s://%s · %s · heartbeat %s · ticket ttl %s",
		relayproto.Protocol, scheme, ln.Addr(), authNote, *heartbeat, *ticketTTL)
	if *tlsCert == "" && !isLoopback(*listen) {
		log.Printf("warning: %s is not loopback and TLS is off; put a TLS proxy in front of yyrelay or pass -tls-cert/-tls-key", *listen)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errCh := make(chan error, 1)
	go func() { errCh <- httpSrv.Serve(ln) }()
	select {
	case <-ctx.Done():
		shutCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutCtx)
		return 0
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			fmt.Fprintln(os.Stderr, "yyrelay:", err)
			return 1
		}
		return 0
	}
}

// isLoopback reports whether listen (host:port) names a loopback address.
func isLoopback(listen string) bool {
	host, _, err := net.SplitHostPort(listen)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
