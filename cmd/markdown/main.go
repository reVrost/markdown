package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/revrost/markdown/internal/browser"
	"github.com/revrost/markdown/internal/daemon"
	"github.com/revrost/markdown/internal/input"
	md "github.com/revrost/markdown/internal/markdown"
	"github.com/revrost/markdown/internal/server"
	"github.com/revrost/markdown/internal/watch"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0)
		}
		fmt.Fprintf(os.Stderr, "markdown: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return runRender(nil)
	}

	switch args[0] {
	case "preview":
		return runPreview(args[1:])
	case "render":
		return runRender(args[1:])
	case "stop":
		return runStop(args[1:])
	case "help", "-h", "--help":
		printRootUsage(os.Stdout)
		return nil
	default:
		// Backward-compatible: no subcommand means render mode.
		return runRender(args)
	}
}

func runRender(args []string) error {
	fs := flag.NewFlagSet("render", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)

	unsafe := fs.Bool("unsafe", false, "allow raw HTML in markdown input")
	document := fs.Bool("document", false, "emit a full HTML document instead of an HTML fragment")
	title := fs.String("title", "Markdown", "HTML document title used with --document")
	stylesheet := fs.String("stylesheet", "", "stylesheet path or URL used with --document")

	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "Usage: markdown [flags] [file|-]\n")
		fmt.Fprintln(fs.Output(), "")
		fmt.Fprintln(fs.Output(), "Default mode renders markdown to HTML (fragment) on stdout.")
		fmt.Fprintln(fs.Output(), "")
		fs.PrintDefaults()
		fmt.Fprintln(fs.Output(), "")
		fmt.Fprintln(fs.Output(), "Examples:")
		fmt.Fprintln(fs.Output(), "  cat README.md | markdown")
		fmt.Fprintln(fs.Output(), "  markdown README.md > README.html")
		fmt.Fprintln(fs.Output(), "  markdown --document --title \"Notes\" notes.md")
	}

	if err := fs.Parse(args); err != nil {
		return err
	}

	path, err := parseOptionalInputPath(fs.Args())
	if err != nil {
		return err
	}

	src, err := input.Read(path, os.Stdin)
	if err != nil {
		return err
	}

	renderer := md.New(*unsafe)
	if *document {
		css, err := resolveStylesheet(*stylesheet)
		if err != nil {
			return err
		}
		htmlDoc, err := renderer.RenderDocument(src, md.DocumentOptions{
			Title:      *title,
			Stylesheet: css,
		})
		if err != nil {
			return err
		}
		_, err = os.Stdout.Write(htmlDoc)
		return err
	}

	fragment, err := renderer.RenderFragment(src)
	if err != nil {
		return err
	}

	_, err = os.Stdout.Write(fragment)
	return err
}

type previewConfig struct {
	open        bool
	browserName string
	newWindow   bool
	addr        string
	lifecycle   server.Lifecycle
	idleTimeout time.Duration
	onceGrace   time.Duration
	title       string
	unsafe      bool
	stylesheet  string
	inputPath   string
	watchPath   string
	daemon      bool
}

func runPreview(args []string) error {
	fs := flag.NewFlagSet("preview", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)

	open := fs.Bool("open", false, "open preview URL in browser")
	browserName := fs.String("browser", "chrome", "browser to launch (chrome|default)")
	newWindow := fs.Bool("new-window", true, "open in a new browser window when supported")
	addr := fs.String("addr", "127.0.0.1:0", "listen address")
	lifecycleValue := fs.String("lifecycle", "idle", "server lifecycle (idle|once|manual)")
	idleTimeout := fs.Duration("idle-timeout", 2*time.Minute, "auto-shutdown idle timeout for --lifecycle idle")
	onceGrace := fs.Duration("once-grace", 3*time.Second, "shutdown delay after first request for --lifecycle once")
	title := fs.String("title", "Markdown Preview", "HTML document title")
	unsafe := fs.Bool("unsafe", false, "allow raw HTML in markdown input")
	stylesheet := fs.String("stylesheet", "", "stylesheet path or URL")
	watchPath := fs.String("watch", "", "watch a markdown file and live-reload browser")
	daemonMode := fs.Bool("daemon", false, "run preview server in background")

	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "Usage: markdown preview [flags] [file|-]\n")
		fmt.Fprintln(fs.Output(), "")
		fmt.Fprintln(fs.Output(), "Preview mode serves rendered markdown over a local HTTP server.")
		fmt.Fprintln(fs.Output(), "")
		fs.PrintDefaults()
		fmt.Fprintln(fs.Output(), "")
		fmt.Fprintln(fs.Output(), "Examples:")
		fmt.Fprintln(fs.Output(), "  cat README.md | markdown preview --open")
		fmt.Fprintln(fs.Output(), "  markdown preview --open README.md")
		fmt.Fprintln(fs.Output(), "  markdown preview --open --watch README.md")
		fmt.Fprintln(fs.Output(), "  markdown preview --open --daemon --watch README.md")
	}

	if err := fs.Parse(args); err != nil {
		return err
	}

	pathArg, err := parseOptionalInputPath(fs.Args())
	if err != nil {
		return err
	}

	watchFile := strings.TrimSpace(*watchPath)
	if watchFile == "-" {
		return fmt.Errorf("--watch requires a file path")
	}
	if watchFile != "" && pathArg != "" && pathArg != "-" {
		same, err := samePath(pathArg, watchFile)
		if err != nil {
			return err
		}
		if !same {
			return fmt.Errorf("positional input %q conflicts with --watch %q", pathArg, watchFile)
		}
	}

	if *daemonMode && *lifecycleValue == "idle" {
		// Daemons are usually expected to persist unless explicitly stopped.
		*lifecycleValue = "manual"
	}

	lifecycle, err := server.ParseLifecycle(*lifecycleValue)
	if err != nil {
		return err
	}

	cfg := previewConfig{
		open:        *open,
		browserName: *browserName,
		newWindow:   *newWindow,
		addr:        *addr,
		lifecycle:   lifecycle,
		idleTimeout: *idleTimeout,
		onceGrace:   *onceGrace,
		title:       *title,
		unsafe:      *unsafe,
		stylesheet:  *stylesheet,
		inputPath:   pathArg,
		watchPath:   watchFile,
		daemon:      *daemonMode,
	}

	if cfg.daemon {
		return runPreviewDaemon(cfg)
	}

	sigCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if cfg.watchPath != "" {
		return runWatchedPreview(sigCtx, cfg)
	}
	return runStaticPreview(sigCtx, cfg)
}

func runStaticPreview(ctx context.Context, cfg previewConfig) error {
	src, err := input.Read(cfg.inputPath, os.Stdin)
	if err != nil {
		return err
	}

	htmlDoc, err := renderDocument(src, cfg)
	if err != nil {
		return err
	}

	return server.Serve(ctx, server.Config{
		Addr:          cfg.addr,
		HTML:          htmlDoc,
		Lifecycle:     cfg.lifecycle,
		IdleTimeout:   cfg.idleTimeout,
		OnceGraceTime: cfg.onceGrace,
		OnReady:       previewOnReady(cfg),
	})
}

func runWatchedPreview(ctx context.Context, cfg previewConfig) error {
	watchFile, err := filepath.Abs(cfg.watchPath)
	if err != nil {
		return fmt.Errorf("resolve watch path %s: %w", cfg.watchPath, err)
	}

	src, err := os.ReadFile(watchFile)
	if err != nil {
		return fmt.Errorf("read watch file %s: %w", watchFile, err)
	}

	htmlDoc, err := renderDocument(src, cfg)
	if err != nil {
		return err
	}

	var current atomic.Value
	current.Store(cloneBytes(htmlDoc))
	reloadCh := make(chan struct{}, 1)

	fw, err := watch.StartFileWatcher(ctx, watchFile)
	if err != nil {
		return err
	}
	defer fw.Close()

	go func() {
		for range fw.Changes {
			nextSrc, err := os.ReadFile(watchFile)
			if err != nil {
				fmt.Fprintf(os.Stderr, "preview watch: read %s: %v\n", watchFile, err)
				continue
			}
			nextHTML, err := renderDocument(nextSrc, cfg)
			if err != nil {
				fmt.Fprintf(os.Stderr, "preview watch: render %s: %v\n", watchFile, err)
				continue
			}
			current.Store(cloneBytes(nextHTML))
			select {
			case reloadCh <- struct{}{}:
			default:
			}
		}
	}()

	go func() {
		for err := range fw.Errors {
			fmt.Fprintf(os.Stderr, "preview watch: %v\n", err)
		}
	}()

	return server.Serve(ctx, server.Config{
		Addr: cfg.addr,
		HTMLSource: func() []byte {
			v := current.Load()
			if v == nil {
				return nil
			}
			b, ok := v.([]byte)
			if !ok {
				return nil
			}
			return cloneBytes(b)
		},
		LiveReload:    true,
		Reload:        reloadCh,
		Lifecycle:     cfg.lifecycle,
		IdleTimeout:   cfg.idleTimeout,
		OnceGraceTime: cfg.onceGrace,
		OnReady:       previewOnReady(cfg),
	})
}

func renderDocument(src []byte, cfg previewConfig) ([]byte, error) {
	css, err := resolveStylesheet(cfg.stylesheet)
	if err != nil {
		return nil, err
	}
	renderer := md.New(cfg.unsafe)
	htmlDoc, err := renderer.RenderDocument(src, md.DocumentOptions{
		Title:      cfg.title,
		Stylesheet: css,
	})
	if err != nil {
		return nil, err
	}
	return htmlDoc, nil
}

func previewOnReady(cfg previewConfig) func(url string) error {
	return func(url string) error {
		fmt.Fprintf(os.Stderr, "preview: %s\n", url)
		if !cfg.open {
			return nil
		}
		if err := browser.Open(url, cfg.browserName, cfg.newWindow); err != nil {
			return fmt.Errorf("open browser: %w", err)
		}
		return nil
	}
}

func runPreviewDaemon(cfg previewConfig) error {
	sourcePath := cfg.inputPath
	if cfg.watchPath != "" {
		sourcePath = cfg.watchPath
	}
	if sourcePath == "" || sourcePath == "-" {
		return fmt.Errorf("--daemon requires a file input (use a positional file or --watch <file>)")
	}

	sourceAbs, err := filepath.Abs(sourcePath)
	if err != nil {
		return fmt.Errorf("resolve source path %s: %w", sourcePath, err)
	}
	cfg.inputPath = sourceAbs
	if cfg.watchPath != "" {
		cfg.watchPath = sourceAbs
	}

	if err := ensureNoRunningDaemon(); err != nil {
		return err
	}

	addr, err := resolveDaemonAddr(cfg.addr)
	if err != nil {
		return err
	}
	cfg.addr = addr

	logFile, logPath, err := openDaemonLogFile()
	if err != nil {
		return err
	}
	defer logFile.Close()

	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("resolve executable path: %w", err)
	}

	args := buildPreviewArgs(cfg)
	cmd := exec.Command(exe, args...)
	cmd.Stdin = nil
	cmd.Stdout = logFile
	cmd.Stderr = logFile

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start preview daemon: %w", err)
	}
	pid := cmd.Process.Pid
	_ = cmd.Process.Release()

	state := daemon.State{
		PID:       pid,
		Addr:      cfg.addr,
		URL:       addrToURL(cfg.addr),
		LogFile:   logPath,
		Source:    cfg.inputPath,
		WatchFile: cfg.watchPath,
		StartedAt: time.Now(),
	}
	if err := daemon.Save(state); err != nil {
		_ = cmd.Process.Kill()
		return err
	}

	time.Sleep(250 * time.Millisecond)
	if !daemon.IsRunning(pid) {
		_ = daemon.Remove()
		return fmt.Errorf("preview daemon exited early, check log: %s", logPath)
	}

	fmt.Fprintf(os.Stderr, "preview daemon started: pid=%d url=%s\n", pid, state.URL)
	if state.LogFile != "" {
		fmt.Fprintf(os.Stderr, "preview daemon log: %s\n", state.LogFile)
	}
	return nil
}

func runStop(args []string) error {
	fs := flag.NewFlagSet("stop", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)

	timeout := fs.Duration("timeout", 4*time.Second, "graceful shutdown timeout")
	force := fs.Bool("force", true, "force kill if graceful shutdown times out")

	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "Usage: markdown stop [flags]\n")
		fmt.Fprintln(fs.Output(), "")
		fmt.Fprintln(fs.Output(), "Stop markdown preview daemon started with 'markdown preview --daemon'.")
		fmt.Fprintln(fs.Output(), "")
		fs.PrintDefaults()
	}

	if err := fs.Parse(args); err != nil {
		return err
	}
	if len(fs.Args()) > 0 {
		return fmt.Errorf("stop does not accept positional arguments")
	}

	state, err := daemon.Load()
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			fmt.Fprintln(os.Stderr, "preview daemon is not running")
			return nil
		}
		return err
	}

	if !daemon.IsRunning(state.PID) {
		_ = daemon.Remove()
		fmt.Fprintf(os.Stderr, "preview daemon state was stale (pid=%d); cleaned up\n", state.PID)
		return nil
	}

	if err := daemon.Stop(state.PID, *timeout, *force); err != nil {
		return err
	}
	if err := daemon.Remove(); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "preview daemon stopped: pid=%d\n", state.PID)
	return nil
}

func ensureNoRunningDaemon() error {
	state, err := daemon.Load()
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if daemon.IsRunning(state.PID) {
		return fmt.Errorf("preview daemon already running (pid=%d, %s). run 'markdown stop' first", state.PID, state.URL)
	}
	return daemon.Remove()
}

func buildPreviewArgs(cfg previewConfig) []string {
	args := []string{
		"preview",
		"--addr", cfg.addr,
		"--lifecycle", string(cfg.lifecycle),
		"--idle-timeout", cfg.idleTimeout.String(),
		"--once-grace", cfg.onceGrace.String(),
		"--title", cfg.title,
		"--browser", cfg.browserName,
		fmt.Sprintf("--new-window=%t", cfg.newWindow),
	}
	if cfg.open {
		args = append(args, "--open")
	}
	if cfg.unsafe {
		args = append(args, "--unsafe")
	}
	if strings.TrimSpace(cfg.stylesheet) != "" {
		args = append(args, "--stylesheet", cfg.stylesheet)
	}
	if cfg.watchPath != "" {
		args = append(args, "--watch", cfg.watchPath)
	}
	if cfg.inputPath != "" && (cfg.watchPath == "" || cfg.inputPath != cfg.watchPath) {
		args = append(args, cfg.inputPath)
	}
	return args
}

func resolveDaemonAddr(addr string) (string, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return addr, nil
	}
	if port != "0" {
		return addr, nil
	}

	ln, err := net.Listen("tcp", net.JoinHostPort(host, "0"))
	if err != nil {
		return "", fmt.Errorf("allocate preview port: %w", err)
	}
	defer ln.Close()
	return ln.Addr().String(), nil
}

func openDaemonLogFile() (*os.File, string, error) {
	logPath, err := daemon.LogFilePath()
	if err != nil {
		return nil, "", err
	}
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		return nil, "", fmt.Errorf("create daemon log directory: %w", err)
	}
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, "", fmt.Errorf("open daemon log %s: %w", logPath, err)
	}
	return f, logPath, nil
}

func addrToURL(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "http://" + addr
	}

	trimmed := strings.Trim(host, "[]")
	if ip, parseErr := netip.ParseAddr(trimmed); parseErr == nil && ip.IsUnspecified() {
		host = "127.0.0.1"
	}
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		host = "[" + host + "]"
	}
	return "http://" + host + ":" + port
}

func cloneBytes(src []byte) []byte {
	if len(src) == 0 {
		return nil
	}
	out := make([]byte, len(src))
	copy(out, src)
	return out
}

func samePath(a string, b string) (bool, error) {
	aAbs, err := filepath.Abs(a)
	if err != nil {
		return false, fmt.Errorf("resolve path %s: %w", a, err)
	}
	bAbs, err := filepath.Abs(b)
	if err != nil {
		return false, fmt.Errorf("resolve path %s: %w", b, err)
	}
	return filepath.Clean(aAbs) == filepath.Clean(bAbs), nil
}

func parseOptionalInputPath(args []string) (string, error) {
	switch len(args) {
	case 0:
		return "", nil
	case 1:
		return args[0], nil
	default:
		return "", fmt.Errorf("expected at most one input path, got %d", len(args))
	}
}

func resolveStylesheet(v string) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "", nil
	}
	if strings.HasPrefix(v, "http://") || strings.HasPrefix(v, "https://") {
		return v, nil
	}

	b, err := os.ReadFile(v)
	if err != nil {
		return "", fmt.Errorf("read stylesheet %s: %w", v, err)
	}
	return string(b), nil
}

func printRootUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  markdown [flags] [file|-]")
	fmt.Fprintln(w, "  markdown render [flags] [file|-]")
	fmt.Fprintln(w, "  markdown preview [flags] [file|-]")
	fmt.Fprintln(w, "  markdown stop [flags]")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Commands:")
	fmt.Fprintln(w, "  render   Convert markdown to HTML (stdout)")
	fmt.Fprintln(w, "  preview  Run local preview web server")
	fmt.Fprintln(w, "  stop     Stop background preview daemon")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Use 'markdown <command> --help' for command-specific flags.")
}
