package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/betulaydurmuss/inkwell/internal/demo"
	"github.com/betulaydurmuss/inkwell/internal/logging"
	"github.com/betulaydurmuss/inkwell/internal/server"
	"github.com/betulaydurmuss/inkwell/internal/wiki"
)

func init() {
	register(command{"serve", "read and edit a folder of pages in the browser", serveCmd})
}

func serveCmd(args []string, stdout, stderr io.Writer) error {
	fs := newFlags("serve", stderr, "[dir]")
	addr := fs.String("addr", "127.0.0.1:8751", "panel listen address")
	listenAny := fs.Bool("listen-any", false, "permit a panel address other than loopback")
	token := fs.String("token", os.Getenv("INKWELL_TOKEN"), "API token (default $INKWELL_TOKEN)")
	readOnly := fs.Bool("read-only", false, "show pages but refuse to save any")
	every := fs.Duration("watch", 2*time.Second, "how often to look for files changed outside the panel")
	demoMode := fs.Bool("demo", false, "serve a sample garden notebook from a temporary folder")
	logFormat := fs.String("log-format", "text", "log format: text or json")
	logLevel := fs.String("log-level", "info", "log level")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 1 || *demoMode && fs.NArg() > 0 {
		fs.Usage()
		return errUsage
	}
	if err := checkListen(*addr, *listenAny); err != nil {
		return err
	}
	if *listenAny && *token == "" && !*readOnly {
		return errors.New("-listen-any needs -token (or $INKWELL_TOKEN) unless -read-only: the panel writes files")
	}
	if *every < 100*time.Millisecond {
		return errors.New("-watch must be at least 100ms")
	}
	log, err := logging.New(stderr, *logFormat, *logLevel)
	if err != nil {
		return err
	}
	dir, mode := ".", "live"
	if fs.NArg() == 1 {
		dir = fs.Arg(0)
	}
	if *demoMode {
		tmp, err := os.MkdirTemp("", "inkwell-demo-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(tmp)
		if err := demo.Unpack(tmp, time.Now()); err != nil {
			return err
		}
		dir, mode = tmp, "demo"
	}
	w, err := wiki.Open(dir, log)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go w.Watch(ctx.Done(), *every)

	srv := &http.Server{
		Handler: server.New(server.Options{
			Wiki: w, Log: log, Token: *token, ReadOnly: *readOnly,
			Meta: server.Meta{Version: version, Started: time.Now().UTC(), Mode: mode, Dir: dir},
		}),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	link := panelURL(ln.Addr().String(), *token)
	log.Info("panel", "url", link, "dir", dir, "pages", len(w.Pages()), "mode", mode)
	fmt.Fprintf(stdout, "panel: %s\n", link)
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	select {
	case err = <-errc:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return srv.Shutdown(shutdown)
}

// checkListen refuses an address outside loopback unless allowed.
func checkListen(addr string, any bool) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("listen address %q: %w", addr, err)
	}
	if any || strings.EqualFold(host, "localhost") {
		return nil
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return nil
	}
	return fmt.Errorf("refusing to listen on %q: use a loopback address or pass -listen-any", addr)
}

func panelURL(addr, token string) string {
	u := url.URL{Scheme: "http", Host: addr, Path: "/"}
	if token != "" {
		u.RawQuery = url.Values{"token": {token}}.Encode()
	}
	return u.String()
}
