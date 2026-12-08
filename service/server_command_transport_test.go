package service

import (
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

// Loopback sockets exercise EOF and deadlines without requiring IPv6 support.
func serverCommandTestSocket(t *testing.T) (net.Conn, net.Conn) {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	client, err := net.Dial("tcp4", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	server, err := listener.Accept()
	if err != nil {
		client.Close()
		t.Fatal(err)
	}
	return client, server
}
func TestServerCommandFallsBackOnlyWhenDialFails(t *testing.T) {
	client, server := serverCommandTestSocket(t)
	defer server.Close()
	go func() {
		defer server.Close()
		buf := make([]byte, len("usage "))
		if _, err := io.ReadFull(server, buf); err == nil {
			_, _ = io.WriteString(server, string(buf))
		}
	}()
	var networks []string
	result, err := sendServerCommand(func(network, address string, timeout time.Duration) (net.Conn, error) {
		networks = append(networks, network)
		if network == "tcp6" {
			return nil, errors.New("IPv6 unavailable")
		}
		return client, nil
	}, 21117, "usage ")
	if err != nil || result != "usage " || strings.Join(networks, ",") != "tcp6,tcp4" {
		t.Fatalf("unexpected fallback: %q %v %v", result, err, networks)
	}
}

type failingServerCommandConn struct {
	net.Conn
	writeErr error
	readErr  error
	written  int
}

func (c *failingServerCommandConn) SetWriteDeadline(time.Time) error { return nil }
func (c *failingServerCommandConn) SetReadDeadline(time.Time) error  { return nil }
func (c *failingServerCommandConn) Close() error                     { return nil }
func (c *failingServerCommandConn) Write(p []byte) (int, error) {
	if c.writeErr != nil {
		return 1, c.writeErr
	}
	c.written++
	return len(p), nil
}
func (c *failingServerCommandConn) Read([]byte) (int, error) { return 0, c.readErr }

func TestServerCommandDoesNotReplayAfterConnection(t *testing.T) {
	failure := errors.New("connection interrupted")
	for _, tc := range []struct {
		name     string
		writeErr error
		readErr  error
	}{
		{"partial write", failure, nil},
		{"failed reply", nil, failure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			conn := &failingServerCommandConn{writeErr: tc.writeErr, readErr: tc.readErr}
			_, err := sendServerCommand(func(network, address string, timeout time.Duration) (net.Conn, error) {
				calls++
				return conn, nil
			}, 21117, "blacklist-add 192.0.2.1")
			if !errors.Is(err, failure) || calls != 1 {
				t.Fatalf("command replayed or error lost: calls=%d err=%v", calls, err)
			}
		})
	}
}

func TestServerCommandReplySizeLimit(t *testing.T) {
	for _, size := range []int{0, maxServerCommandReply - 1, maxServerCommandReply, maxServerCommandReply + 1} {
		client, server := serverCommandTestSocket(t)
		payload := strings.Repeat("x", size)
		go func() {
			defer server.Close()
			buf := make([]byte, 5)
			if _, err := io.ReadFull(server, buf); err == nil {
				_, _ = io.WriteString(server, payload)
			}
		}()
		result, err := exchangeServerCommand(client, "usage", time.Second, time.Second, 2*time.Second)
		client.Close()
		if size > maxServerCommandReply {
			if err == nil || result != "" {
				t.Fatal("oversized reply was returned as complete")
			}
		} else if err != nil || result != payload {
			t.Fatalf("size %d: reply length %d, error %v", size, len(result), err)
		}
	}
}

func TestServerCommandBoundsContinuousReply(t *testing.T) {
	client, server := serverCommandTestSocket(t)
	defer client.Close()
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer server.Close()
		if _, err := io.ReadFull(server, make([]byte, 5)); err != nil {
			return
		}
		for {
			if _, err := io.WriteString(server, "x"); err != nil {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
	}()
	started := time.Now()
	result, err := exchangeServerCommand(client, "usage", time.Second, time.Second, 60*time.Millisecond)
	client.Close()
	<-done
	var timeout net.Error
	if result != "" || !errors.As(err, &timeout) || !timeout.Timeout() || time.Since(started) > time.Second {
		t.Fatalf("continuous reply was not bounded: %q %v %v", result, err, time.Since(started))
	}
}

func TestServerCommandAcceptsIdleTerminatedReply(t *testing.T) {
	client, server := serverCommandTestSocket(t)
	defer client.Close()
	defer server.Close()
	go func() {
		if _, err := io.ReadFull(server, make([]byte, 5)); err == nil {
			_, _ = io.WriteString(server, "first\n")
			_, _ = io.WriteString(server, "second\n")
		}
	}()
	result, err := exchangeServerCommand(client, "usage", time.Second, 30*time.Millisecond, time.Second)
	if err != nil || result != "first\nsecond\n" {
		t.Fatalf("fragmented idle-terminated reply: %q %v", result, err)
	}
}
