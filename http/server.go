package http

import (
	"context"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/http/controller/api"
)

func newAPIServer(handler http.Handler) *http.Server {
	stopping := make(chan struct{})
	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		BaseContext: func(net.Listener) context.Context {
			return api.WithEventStreamShutdown(context.Background(), stopping)
		},
	}
	// Signal only long-lived streams. Finite requests retain their original
	// contexts and can finish normally during the HTTP grace period.
	server.RegisterOnShutdown(sync.OnceFunc(func() { close(stopping) }))
	return server
}
