package workerwake

import (
	"context"
	"errors"
	"testing"
	"time"
)

type message struct {
	channel, payload string
	lost             bool
}
type fakeListener struct {
	armed, closed chan struct{}
	stream        chan message
}

func newFake() *fakeListener {
	return &fakeListener{make(chan struct{}), make(chan struct{}), make(chan message, 8)}
}
func (f *fakeListener) Arm(context.Context, []string) error { close(f.armed); return nil }
func (f *fakeListener) Wait(ctx context.Context) (string, string, error) {
	select {
	case <-ctx.Done():
		return "", "", ctx.Err()
	case x := <-f.stream:
		if x.lost {
			return "", "", errors.New("connection lost")
		}
		return x.channel, x.payload, nil
	}
}
func (f *fakeListener) Close(context.Context) error { close(f.closed); return nil }

func event(t *testing.T, ch <-chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(2 * time.Second):
		t.Fatal("expected wake")
	}
}

func TestListenerArmsBeforeRefreshAndRecoversAllTopics(t *testing.T) {
	f := NewFanout()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	first, second := newFake(), newFake()
	connect := make(chan ClockedListener, 2)
	connect <- first
	connect <- second
	done := make(chan struct{})
	go func() {
		defer close(done)
		Run(ctx, f, func(ctx context.Context) (ClockedListener, error) {
			select {
			case l := <-connect:
				return l, nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		})
	}()
	event(t, first.armed)
	for i := range f.topics {
		event(t, f.Wake(Topic(i)))
	}
	first.stream <- message{channel: topicNames[Installer], payload: "ignored"}
	first.stream <- message{channel: "unknown"}
	first.stream <- message{channel: topicNames[EmailDelivery]}
	event(t, f.Wake(EmailDelivery))
	select {
	case <-f.Wake(Installer):
		t.Fatal("unknown/payload notification accepted")
	default:
	}
	first.stream <- message{lost: true}
	event(t, first.closed)
	event(t, second.armed)
	for i := range f.topics {
		event(t, f.Wake(Topic(i)))
	}
	cancel()
	event(t, second.closed)
	event(t, done)
}
