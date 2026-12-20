package workerwake

import (
	"context"
	"math/rand"
	"time"
)

type Topic uint8

const (
	Installer Topic = iota
	PushDelivery
	EmailDelivery
	Presence
	Sessions
	PushEvents
	EmailEvents
	topicCount
)

// Names are fixed, not derived from external input. Payloads are always empty.
var topicNames = [...]string{"rd_wake_installer", "rd_wake_push_delivery", "rd_wake_email_delivery", "rd_wake_presence", "rd_wake_sessions", "rd_wake_push_events", "rd_wake_email_events"}

type ClockedListener interface {
	// Arm must register all channels before returning. The caller then
	// resynchronizes persisted state, before waiting for a new notification.
	Arm(context.Context, []string) error
	Wait(context.Context) (channel, payload string, err error)
	Close(context.Context) error
}

type Fanout struct {
	topics [topicCount]chan struct{}
}

func NewFanout() *Fanout {
	f := &Fanout{}
	for i := range f.topics {
		f.topics[i] = make(chan struct{}, 1)
	}
	return f
}

// Each signal converges a persisted work class, not one notification per row.
func (f *Fanout) Wake(t Topic) <-chan struct{} { return f.topics[t] }

func (f *Fanout) notify(topic Topic) {
	select {
	case f.topics[topic] <- struct{}{}:
	default:
	}
}

func signal(dispatch func(Topic), channel, payload string) {
	if payload != "" {
		return
	}
	for i, name := range topicNames {
		if channel == name {
			dispatch(Topic(i))
			return
		}
	}
}

func runConnection(ctx context.Context, dispatch func(Topic), l ClockedListener) (armed bool) {
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = l.Close(closeCtx)
	}()
	setupCtx, stop := context.WithTimeout(ctx, 5*time.Second)
	err := l.Arm(setupCtx, topicNames[:])
	stop()
	if err != nil {
		return false
	}
	for i := Topic(0); i < topicCount; i++ {
		dispatch(i)
	}
	for ctx.Err() == nil {
		channel, payload, err := l.Wait(ctx)
		if err != nil {
			return true
		}
		signal(dispatch, channel, payload)
	}
	return true
}

// Run owns one connection. The timer is only failure backoff, never an idle
// query. Reconnect resynchronizes every topic once to recover missed messages.
func Run(ctx context.Context, f *Fanout, connect func(context.Context) (ClockedListener, error)) {
	RunDispatch(ctx, f.notify, connect)
}

// RunDispatch wires existing bounded work channels without a second goroutine.
func RunDispatch(ctx context.Context, dispatch func(Topic), connect func(context.Context) (ClockedListener, error)) {
	delay := 200 * time.Millisecond
	for ctx.Err() == nil {
		setupCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		l, err := connect(setupCtx)
		cancel()
		if err == nil {
			start := time.Now()
			if runConnection(ctx, dispatch, l) && time.Since(start) >= 30*time.Second {
				delay = 200 * time.Millisecond
			}
		}
		if ctx.Err() != nil {
			return
		}
		timer := time.NewTimer(delay - delay/5 + time.Duration(rand.Int63n(int64(delay/5))))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		if delay < 5*time.Second {
			delay *= 2
			if delay > 5*time.Second {
				delay = 5 * time.Second
			}
		}
	}
}
