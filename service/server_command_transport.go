package service

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"time"
)

const maxServerCommandReply = 65536

type serverCommandDialer func(network, address string, timeout time.Duration) (net.Conn, error)

// Only fall back to IPv4 when no IPv6 connection was established. Once a
// connection is open, the command may have been executed even if reading fails.
func sendServerCommand(dial serverCommandDialer, port int, command string) (string, error) {
	conn, err := dial("tcp6", net.JoinHostPort("::1", fmt.Sprint(port)), 3*time.Second)
	if err != nil {
		var fallbackErr error
		conn, fallbackErr = dial("tcp4", net.JoinHostPort("127.0.0.1", fmt.Sprint(port)), 3*time.Second)
		if fallbackErr != nil {
			return "", errors.Join(err, fallbackErr)
		}
	}
	defer conn.Close()
	return exchangeServerCommand(conn, command, 2*time.Second, 200*time.Millisecond, 5*time.Second)
}

func exchangeServerCommand(conn net.Conn, command string, initialTimeout, idleTimeout, totalTimeout time.Duration) (string, error) {
	if err := conn.SetWriteDeadline(time.Now().Add(3 * time.Second)); err != nil {
		return "", err
	}
	n, err := io.WriteString(conn, command)
	if err != nil {
		return "", err
	}
	if n != len(command) {
		return "", io.ErrShortWrite
	}
	var response bytes.Buffer
	var buffer [4096]byte
	hardDeadline := time.Now().Add(totalTimeout)
	readDeadline := time.Now().Add(initialTimeout)
	for {
		if !time.Now().Before(hardDeadline) {
			return "", os.ErrDeadlineExceeded
		}
		if hardDeadline.Before(readDeadline) {
			readDeadline = hardDeadline
		}
		if err := conn.SetReadDeadline(readDeadline); err != nil {
			return "", err
		}
		// Read one extra byte to distinguish an exact-size reply from truncation.
		remaining := maxServerCommandReply + 1 - response.Len()
		n, readErr := conn.Read(buffer[:min(len(buffer), remaining)])
		if n > 0 {
			response.Write(buffer[:n])
			if response.Len() > maxServerCommandReply {
				return "", errors.New("server command reply exceeds size limit")
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				return response.String(), nil
			}
			var timeout net.Error
			if errors.As(readErr, &timeout) && timeout.Timeout() && response.Len() > 0 && readDeadline.Before(hardDeadline) {
				return response.String(), nil
			}
			return "", readErr
		}
		if n > 0 {
			readDeadline = time.Now().Add(idleTimeout)
		}
	}
}
