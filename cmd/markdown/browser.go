package main

import (
	"fmt"
	"os/exec"
	"runtime"
)

func openBrowser(url string, name string, newWindow bool) error {
	switch name {
	case "", "default":
		return runBrowserCommand(openDefaultBrowserCommand(url))
	case "chrome":
		return runBrowserCommand(openChromeBrowserCommand(url, newWindow))
	default:
		return fmt.Errorf("unsupported browser %q (valid: default, chrome)", name)
	}
}

func runBrowserCommand(cmd *exec.Cmd, err error) error {
	if err != nil {
		return err
	}
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("launch browser: %w", err)
	}
	return nil
}

func openDefaultBrowserCommand(url string) (*exec.Cmd, error) {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", url), nil
	case "linux":
		return exec.Command("xdg-open", url), nil
	case "windows":
		return exec.Command("cmd", "/c", "start", "", url), nil
	default:
		return nil, fmt.Errorf("unsupported platform %q", runtime.GOOS)
	}
}

func openChromeBrowserCommand(url string, newWindow bool) (*exec.Cmd, error) {
	switch runtime.GOOS {
	case "darwin":
		args := []string{"-na", "Google Chrome", "--args"}
		if newWindow {
			args = append(args, "--new-window")
		}
		args = append(args, url)
		return exec.Command("open", args...), nil
	case "linux":
		chromeBins := []string{"google-chrome", "chromium", "chromium-browser"}
		for _, bin := range chromeBins {
			path, err := exec.LookPath(bin)
			if err != nil {
				continue
			}
			args := []string{}
			if newWindow {
				args = append(args, "--new-window")
			}
			args = append(args, url)
			return exec.Command(path, args...), nil
		}
		return nil, fmt.Errorf("chrome not found in PATH (tried google-chrome/chromium/chromium-browser)")
	case "windows":
		args := []string{"/c", "start", "", "chrome"}
		if newWindow {
			args = append(args, "--new-window")
		}
		args = append(args, url)
		return exec.Command("cmd", args...), nil
	default:
		return nil, fmt.Errorf("unsupported platform %q", runtime.GOOS)
	}
}
