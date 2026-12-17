package webapp_test

import (
	"bufio"
	"context"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/WendellAdriel/mailnook/internal/webapp"
)

func TestServeEndsOpenLiveStreamsWhenItStops(t *testing.T) {
	app, _ := newApp(t)
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	_ = listener.Close()

	ctx, stop := context.WithCancel(t.Context())
	served := make(chan error, 1)
	go func() { served <- webapp.Serve(ctx, app, addr) }()

	for deadline := time.Now().Add(2 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", addr)
		if err == nil {
			_ = conn.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatal(err)
		}
	}
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+addr+"/live", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()

	ended := make(chan struct{})
	go func() {
		scanner := bufio.NewScanner(res.Body)
		for scanner.Scan() {
		}
		close(ended)
	}()

	stop()
	select {
	case err := <-served:
		if err != nil {
			t.Errorf("Serve = %v, want nil after stopping", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Serve didn't return within 3s of stopping")
	}
	select {
	case <-ended:
	case <-time.After(time.Second):
		t.Error("the live stream stayed open after Serve stopped")
	}
}
