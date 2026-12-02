//go:build windows

package patchproxy

import (
	"fmt"
	"io"
	"net"
	"testing"
	"time"
)

func TestTunnelReportsBothDirectionsAndPreservesHalfClose(t *testing.T) {
	upstream, err := net.ListenTCP("tcp", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer upstream.Close()
	deadline := time.Now().Add(5 * time.Second)
	_ = upstream.SetDeadline(deadline)
	upstreamDone := make(chan error, 1)
	go func() {
		conn, err := upstream.AcceptTCP()
		if err != nil {
			upstreamDone <- err
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(deadline)
		body, err := io.ReadAll(conn)
		if err != nil || string(body) != "ping" {
			upstreamDone <- fmt.Errorf("upstream read %q: %v", body, err)
			return
		}
		_, err = io.WriteString(conn, "pong!")
		upstreamDone <- err
	}()

	events := make(chan Event, 1)
	SetObserver(func(e Event) { events <- e })
	defer SetObserver(nil)
	p := mustProxy(t, "http://127.0.0.1:21000")
	port, err := p.Start(0)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Stop()
	client, err := net.DialTCP("tcp", nil, &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	_ = client.SetDeadline(deadline)

	authority := upstream.Addr().String()
	// Send the payload with CONNECT to cover bytes buffered by the request parser.
	if _, err := fmt.Fprintf(client, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\nping", authority, authority); err != nil {
		t.Fatal(err)
	}
	if err := client.CloseWrite(); err != nil {
		t.Fatal(err)
	}
	response, err := io.ReadAll(client)
	if err != nil || string(response) != "HTTP/1.1 200 Connection Established\r\n\r\npong!" {
		t.Fatalf("client read %q: %v", response, err)
	}
	if err := <-upstreamDone; err != nil {
		t.Fatal(err)
	}
	select {
	case event := <-events:
		details := event.Tunnel
		if event.Route != RouteTunnel || event.TLS != TLSOpaque || event.Bytes != 9 ||
			details == nil || details.ClientAddr != client.LocalAddr().String() ||
			details.UpstreamAddr != authority || details.ClientToUpstream != 4 ||
			details.UpstreamToClient != 5 || details.FirstCopyEnd != "client_to_upstream" ||
			details.ClientCopyError != "" || details.UpstreamCopyError != "" {
			t.Fatalf("unexpected tunnel event: %+v, details: %+v", event, details)
		}
	case <-time.After(time.Until(deadline)):
		t.Fatal("missing tunnel event")
	}
}
