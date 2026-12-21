package logger

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"
)

type stalledDiagnosticSink struct {
	inside, resume chan struct{}
	once           sync.Once
	got            []string
}

func (w *stalledDiagnosticSink) Write(p []byte) (int, error) {
	w.once.Do(func() { close(w.inside); <-w.resume })
	w.got = append(w.got, string(p))
	return len(p), nil
}

func TestDiagnosticBufferSlowSinkDropsWithoutBlockingAndFlushes(t *testing.T) {
	w := &stalledDiagnosticSink{inside: make(chan struct{}), resume: make(chan struct{})}
	b := newDiagnosticBuffer(w, nil, 1, 8)
	drained := false
	defer func() {
		if !drained {
			close(w.resume)
		}
	}()
	_, _ = b.Write([]byte("first"))
	select {
	case <-w.inside:
	case <-time.After(time.Second):
		t.Fatal("sink did not receive first record")
	}
	sent := make(chan struct{})
	go func() {
		data := []byte("second")
		_, _ = b.Write(data)
		data[0] = 'X'
		_, _ = b.Write([]byte("dropped"))
		_, _ = b.Write([]byte("oversize entry"))
		close(sent)
	}()
	select {
	case <-sent:
	case <-time.After(time.Second):
		t.Fatal("diagnostic producer blocked on sink")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer cancel()
	if err := b.CloseContext(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("stalled sink should time out, got %v", err)
	}
	close(w.resume)
	drained = true
	ctx2, cancel2 := context.WithTimeout(context.Background(), time.Second)
	defer cancel2()
	if err := b.CloseContext(ctx2); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(w.got, []string{"first", "second"}) || b.dropped.Load() != 2 {
		t.Fatalf("queue ordering/ownership/allocation policy violated: %v, %d", w.got, b.dropped.Load())
	}
}

type failingDiagnosticSink struct{}

func (failingDiagnosticSink) Write(p []byte) (int, error) {
	return 0, errors.New("ordinary synthetic sink failure")
}

func TestDiagnosticSnapshotCountsSlowAndFailedOutput(t *testing.T) {
	previous := activeDiagnostics.Load()
	defer activeDiagnostics.Store(previous)
	activeDiagnostics.Store(nil)
	if got := DiagnosticSnapshot(); got.Available || got.Dropped != 0 || got.SinkErrors != 0 {
		t.Fatal("uninitialized diagnostic sink must be unavailable")
	}
	slow := &stalledDiagnosticSink{inside: make(chan struct{}), resume: make(chan struct{})}
	b := newDiagnosticBuffer(slow, nil, 1, 8)
	activeDiagnostics.Store(b)
	var released bool
	defer func() {
		if !released {
			close(slow.resume)
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = b.CloseContext(ctx)
	}()
	_, _ = b.Write([]byte("first"))
	select {
	case <-slow.inside:
	case <-time.After(time.Second):
		t.Fatal("synthetic sink did not start")
	}
	_, _ = b.Write([]byte("second"))
	_, _ = b.Write([]byte("third"))
	_, _ = b.Write([]byte("oversized"))
	result := make(chan DiagnosticStatus, 1)
	go func() { result <- DiagnosticSnapshot() }()
	select {
	case got := <-result:
		if !got.Available || got.Dropped != 2 || got.SinkErrors != 0 {
			t.Fatalf("slow count mismatch: %+v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("snapshot waited on slow diagnostic output")
	}
	close(slow.resume)
	released = true
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := b.CloseContext(ctx); err != nil {
		t.Fatal(err)
	}
	failed := newDiagnosticBuffer(failingDiagnosticSink{}, nil, 4, 16)
	activeDiagnostics.Store(failed)
	_, _ = failed.Write([]byte("ordinary"))
	ctx2, cancel2 := context.WithTimeout(context.Background(), time.Second)
	defer cancel2()
	if err := failed.CloseContext(ctx2); err != nil {
		t.Fatal(err)
	}
	if got := DiagnosticSnapshot(); !got.Available || got.Dropped != 0 || got.SinkErrors != 1 {
		t.Fatalf("sink error must be distinct from dropped entries: %+v", got)
	}
}
