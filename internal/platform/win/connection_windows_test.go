//go:build windows

package win

import (
	"net"
	"os"
	"testing"
)

func TestConnectedToLoopback(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	port := uint16(l.Addr().(*net.TCPAddr).Port)
	ports := []uint16{port}
	if ConnectedToLoopback(os.Getpid(), ports) {
		t.Fatal("listener alone")
	}
	c, err := net.Dial("tcp4", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	s, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if !ConnectedToLoopback(os.Getpid(), ports) || ConnectedToLoopback(os.Getpid()+1, ports) || ConnectedToLoopback(os.Getpid(), []uint16{0}) {
		t.Fatal("expected only matching process and port")
	}
}
