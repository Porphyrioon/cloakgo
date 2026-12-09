// Package relay makes sure this VM's local egress CONNECT relay is up.
//
// The VM's egress proxy refuses Chromium's own CONNECT requests and its
// Basic-auth token rotates per session, so browsers here go through a
// no-auth relay on 127.0.0.1:18081 that injects the auth upstream
// (~/workspace/tools/scrapling/egress_relay.py, shared with Scrapling and
// the Python cfetch.py). cloakgo only starts it when the configured
// proxy points at a local port that is not yet listening; the relay
// process reads https_proxy from the environment it inherits from us,
// so it must be spawned from a session whose token is fresh.
package relay

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"syscall"
	"time"
)

// Ensure brings the relay up if proxyURL is a loopback URL whose port is
// not listening yet. Any other proxy (or none) is left alone.
func Ensure(proxyURL, scriptPath string) error {
	if proxyURL == "" || scriptPath == "" {
		return nil
	}
	u, err := url.Parse(proxyURL)
	if err != nil {
		return fmt.Errorf("parse proxy url: %w", err)
	}
	host := u.Hostname()
	if host != "127.0.0.1" && host != "localhost" {
		return nil
	}
	addr := u.Host
	if listening(addr, 500*time.Millisecond) {
		return nil
	}
	if _, err := os.Stat(scriptPath); err != nil {
		return fmt.Errorf("relay script missing: %w", err)
	}
	cmd := exec.Command("python3", scriptPath, u.Port())
	cmd.Stdout = nil
	cmd.Stderr = nil
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start relay: %w", err)
	}
	_ = cmd.Process.Release()
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		if listening(addr, 300*time.Millisecond) {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return fmt.Errorf("relay did not come up on %s", addr)
}

func listening(addr string, timeout time.Duration) bool {
	conn, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}
