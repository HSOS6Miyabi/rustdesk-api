package logger

import (
	"context"
	"io"
	"sync"
	"sync/atomic"
)

// diagnosticBuffer isolates diagnostic logging from slow stdout and disk. It
// is not a sink for database audit, login, or security event records.
type diagnosticBuffer struct {
	mu         sync.Mutex
	queue      chan []byte
	done       chan struct{}
	maxEntry   int
	closed     bool
	dropped    atomic.Uint64
	sinkErrors atomic.Uint64
}

func newDiagnosticBuffer(sink io.Writer, closer io.Closer, entries, maxEntry int) *diagnosticBuffer {
	b := &diagnosticBuffer{queue: make(chan []byte, entries), done: make(chan struct{}), maxEntry: maxEntry}
	go func() {
		defer close(b.done)
		for message := range b.queue {
			if n, err := sink.Write(message); err != nil || n != len(message) {
				b.sinkErrors.Add(1)
			}
		}
		if closer != nil && closer.Close() != nil {
			b.sinkErrors.Add(1)
		}
	}()
	return b
}

// Write returns the accepted source length even when diagnostics are dropped:
// returning a sink error here would make Logrus fall back to synchronous stderr.
func (b *diagnosticBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(p) == 0 {
		return 0, nil
	}
	if b.closed || len(p) > b.maxEntry || len(b.queue) == cap(b.queue) {
		b.dropped.Add(1)
		return len(p), nil
	}
	// Producers are serialized by mu. The worker only receives, so a channel
	// with space here cannot become full before this send.
	b.queue <- append([]byte(nil), p...)
	return len(p), nil
}

func (b *diagnosticBuffer) CloseContext(ctx context.Context) error {
	b.mu.Lock()
	if !b.closed {
		b.closed = true
		close(b.queue)
	}
	b.mu.Unlock()
	select {
	case <-b.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
