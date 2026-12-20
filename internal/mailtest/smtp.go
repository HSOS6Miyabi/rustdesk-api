package mailtest

import (
	"bufio"
	"net"
	"strings"
	"testing"
	"time"
)

// Listen receives one synthetic SMTP message on a fresh loopback port.
func Listen(t *testing.T) (int, <-chan string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	mail := make(chan string, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			mail <- ""
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		reader := bufio.NewReader(conn)
		writer := bufio.NewWriter(conn)
		say := func(response string) { writer.WriteString(response); writer.Flush() }
		say("220 localhost ESMTP ready\r\n")
		var message strings.Builder
		readingData := false
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				mail <- message.String()
				return
			}
			if readingData {
				if strings.TrimRight(line, "\r\n") == "." {
					readingData = false
					say("250 stored\r\n")
				} else {
					message.WriteString(line)
				}
				continue
			}
			switch {
			case strings.HasPrefix(line, "EHLO"), strings.HasPrefix(line, "HELO"):
				say("250 localhost\r\n")
			case strings.HasPrefix(line, "MAIL FROM:"), strings.HasPrefix(line, "RCPT TO:"):
				say("250 accepted\r\n")
			case strings.HasPrefix(line, "DATA"):
				readingData = true
				say("354 content follows\r\n")
			case strings.HasPrefix(line, "QUIT"):
				say("221 bye\r\n")
				mail <- message.String()
				return
			default:
				say("502 command unsupported\r\n")
			}
		}
	}()
	return listener.Addr().(*net.TCPAddr).Port, mail
}
