package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Lifecycle string

const (
	LifecycleIdle   Lifecycle = "idle"
	LifecycleOnce   Lifecycle = "once"
	LifecycleManual Lifecycle = "manual"
)

type Config struct {
	Addr       string
	HTML       []byte
	HTMLSource func() []byte

	LiveReload bool
	Reload     <-chan struct{}

	Lifecycle     Lifecycle
	IdleTimeout   time.Duration
	OnceGraceTime time.Duration
	OnReady       func(url string) error
}

func ParseLifecycle(v string) (Lifecycle, error) {
	switch Lifecycle(strings.TrimSpace(v)) {
	case LifecycleIdle:
		return LifecycleIdle, nil
	case LifecycleOnce:
		return LifecycleOnce, nil
	case LifecycleManual:
		return LifecycleManual, nil
	default:
		return "", fmt.Errorf("invalid lifecycle %q (expected idle, once, manual)", v)
	}
}

func Serve(ctx context.Context, cfg Config) error {
	if cfg.Addr == "" {
		cfg.Addr = "127.0.0.1:0"
	}
	if cfg.Lifecycle == "" {
		cfg.Lifecycle = LifecycleIdle
	}
	if cfg.IdleTimeout <= 0 {
		cfg.IdleTimeout = 2 * time.Minute
	}
	if cfg.OnceGraceTime <= 0 {
		cfg.OnceGraceTime = 3 * time.Second
	}
	if cfg.HTMLSource == nil {
		snapshot := cloneBytes(cfg.HTML)
		cfg.HTMLSource = func() []byte {
			return cloneBytes(snapshot)
		}
	}

	ln, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", cfg.Addr, err)
	}

	var lastReq atomic.Int64
	lastReq.Store(time.Now().UnixNano())

	firstReq := make(chan struct{}, 1)
	var firstReqOnce sync.Once
	markRequest := func() {
		lastReq.Store(time.Now().UnixNano())
		firstReqOnce.Do(func() { firstReq <- struct{}{} })
	}

	broker := newEventBroker()

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		markRequest()
		html := cfg.HTMLSource()
		if cfg.LiveReload {
			html = injectLiveReload(html)
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(html)
	})
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		markRequest()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/events", func(w http.ResponseWriter, r *http.Request) {
		markRequest()
		if !cfg.LiveReload {
			http.NotFound(w, r)
			return
		}
		serveSSE(r.Context(), w, &lastReq, broker)
	})

	httpServer := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 2 * time.Second,
		IdleTimeout:       30 * time.Second,
	}

	shutdownCh := make(chan struct{})
	var shutdownOnce sync.Once
	shutdown := func() {
		shutdownOnce.Do(func() {
			defer close(shutdownCh)
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = httpServer.Shutdown(shutdownCtx)
		})
	}

	if cfg.LiveReload && cfg.Reload != nil {
		go func() {
			for {
				select {
				case <-shutdownCh:
					return
				case <-ctx.Done():
					return
				case _, ok := <-cfg.Reload:
					if !ok {
						return
					}
					markRequest()
					broker.Publish()
				}
			}
		}()
	}

	serveErrCh := make(chan error, 1)
	go func() {
		err := httpServer.Serve(ln)
		if errors.Is(err, http.ErrServerClosed) {
			serveErrCh <- nil
			return
		}
		serveErrCh <- err
	}()

	go func() {
		select {
		case <-ctx.Done():
			shutdown()
		case <-shutdownCh:
		}
	}()

	switch cfg.Lifecycle {
	case LifecycleIdle:
		go func() {
			ticker := time.NewTicker(1 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ticker.C:
					last := time.Unix(0, lastReq.Load())
					if time.Since(last) >= cfg.IdleTimeout {
						shutdown()
						return
					}
				case <-shutdownCh:
					return
				case <-ctx.Done():
					return
				}
			}
		}()
	case LifecycleOnce:
		go func() {
			select {
			case <-firstReq:
			case <-shutdownCh:
				return
			case <-ctx.Done():
				return
			}
			t := time.NewTimer(cfg.OnceGraceTime)
			defer t.Stop()
			select {
			case <-t.C:
				shutdown()
			case <-shutdownCh:
			case <-ctx.Done():
			}
		}()
	case LifecycleManual:
		// No-op: lifecycle depends on Ctrl-C / signal cancellation.
	default:
		shutdown()
		return fmt.Errorf("unsupported lifecycle %q", cfg.Lifecycle)
	}

	url := listenerURL(ln.Addr())
	if cfg.OnReady != nil {
		if err := cfg.OnReady(url); err != nil {
			shutdown()
			return err
		}
	}

	if err := <-serveErrCh; err != nil {
		return fmt.Errorf("serve preview: %w", err)
	}

	return nil
}

func listenerURL(addr net.Addr) string {
	host, port, err := net.SplitHostPort(addr.String())
	if err != nil {
		return "http://" + addr.String()
	}

	trimmed := strings.Trim(host, "[]")
	if ip, parseErr := netip.ParseAddr(trimmed); parseErr == nil {
		if ip.IsUnspecified() {
			host = "127.0.0.1"
		}
	}
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		host = "[" + host + "]"
	}
	return "http://" + host + ":" + port
}

func injectLiveReload(doc []byte) []byte {
	if len(doc) == 0 {
		return []byte(liveReloadScript)
	}
	if bytes.Contains(doc, []byte(liveReloadMarker)) {
		return cloneBytes(doc)
	}

	lower := strings.ToLower(string(doc))
	idx := strings.LastIndex(lower, "</body>")
	if idx == -1 {
		out := cloneBytes(doc)
		out = append(out, []byte(liveReloadScript)...)
		return out
	}

	out := make([]byte, 0, len(doc)+len(liveReloadScript))
	out = append(out, doc[:idx]...)
	out = append(out, []byte(liveReloadScript)...)
	out = append(out, doc[idx:]...)
	return out
}

func cloneBytes(src []byte) []byte {
	if len(src) == 0 {
		return nil
	}
	out := make([]byte, len(src))
	copy(out, src)
	return out
}

func serveSSE(ctx context.Context, w http.ResponseWriter, lastReq *atomic.Int64, broker *eventBroker) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("Connection", "keep-alive")

	sub := broker.Subscribe()
	defer broker.Unsubscribe(sub)

	_, _ = w.Write([]byte(": connected\n\n"))
	flusher.Flush()

	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-sub:
			lastReq.Store(time.Now().UnixNano())
			_, _ = w.Write([]byte("event: reload\ndata: 1\n\n"))
			flusher.Flush()
		case <-heartbeat.C:
			lastReq.Store(time.Now().UnixNano())
			_, _ = w.Write([]byte(": ping\n\n"))
			flusher.Flush()
		}
	}
}

type eventBroker struct {
	mu   sync.Mutex
	subs map[chan struct{}]struct{}
}

func newEventBroker() *eventBroker {
	return &eventBroker{subs: make(map[chan struct{}]struct{})}
}

func (b *eventBroker) Subscribe() chan struct{} {
	b.mu.Lock()
	defer b.mu.Unlock()
	ch := make(chan struct{}, 1)
	b.subs[ch] = struct{}{}
	return ch
}

func (b *eventBroker) Unsubscribe(ch chan struct{}) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, ok := b.subs[ch]; !ok {
		return
	}
	delete(b.subs, ch)
	close(ch)
}

func (b *eventBroker) Publish() {
	b.mu.Lock()
	defer b.mu.Unlock()
	for ch := range b.subs {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

const liveReloadMarker = "data-markdown-live-reload"
const liveReloadScript = `<script data-markdown-live-reload>(function(){
  if (!window.EventSource) return;
  var source = new EventSource('/events');
  source.addEventListener('reload', function(){ window.location.reload(); });
})();</script>`
