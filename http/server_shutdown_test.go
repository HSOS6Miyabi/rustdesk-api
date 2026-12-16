package http

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/http/controller/api"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestShutdownDrainsEventStreamWithoutCancelingRegularRequests(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetMaxOpenConns(1)
	if err := db.AutoMigrate(&model.User{}, &model.APIToken{}); err != nil {
		t.Fatal(err)
	}
	before := service.DB
	service.DB = db
	defer func() { service.DB = before }()
	user := &model.User{Username: "stream-shutdown", Status: model.COMMON_STATUS_ENABLE}
	if err := db.Create(user).Error; err != nil {
		t.Fatal(err)
	}
	_, key, err := service.IssueAPIToken(user.Id, "Stream reader", []string{"events.read"}, 0)
	if err != nil {
		t.Fatal(err)
	}

	started := make(chan struct{})
	release := make(chan struct{})
	finish := sync.OnceFunc(func() { close(release) })
	engine := gin.New()
	engine.GET("/api/events/v1/stream", (&api.EventStream{}).Stream)
	engine.GET("/ordinary", func(c *gin.Context) {
		close(started)
		<-release
		if c.Request.Context().Err() != nil {
			c.Status(http.StatusServiceUnavailable)
			return
		}
		c.Status(http.StatusNoContent)
	})
	server := httptest.NewUnstartedServer(engine)
	server.Config = newAPIServer(engine)
	server.Start()
	defer server.Close()
	defer finish()
	client := server.Client()
	client.Timeout = 5 * time.Second
	req, err := http.NewRequest(http.MethodGet, server.URL+"/api/events/v1/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+key)
	stream, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Body.Close()
	if stream.StatusCode != http.StatusOK || !service.HasLivePushSubscribers("device.online") {
		t.Fatalf("stream not connected: %d", stream.StatusCode)
	}

	ordinary := make(chan error, 1)
	go func() {
		res, err := client.Get(server.URL + "/ordinary")
		if err == nil {
			res.Body.Close()
			if res.StatusCode != http.StatusNoContent {
				err = fmt.Errorf("ordinary status: %d", res.StatusCode)
			}
		}
		ordinary <- err
	}()
	select {
	case <-started:
	case err := <-ordinary:
		t.Fatalf("ordinary request failed to start: %v", err)
	case <-time.After(3 * time.Second):
		t.Fatal("ordinary request did not start")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	shutdown := make(chan error, 1)
	go func() { shutdown <- server.Config.Shutdown(ctx) }()
	eof := make(chan error, 1)
	go func() { _, err := io.Copy(io.Discard, stream.Body); eof <- err }()
	select {
	case err := <-eof:
		if err != nil {
			t.Fatalf("stream did not end cleanly: %v", err)
		}
	case <-ctx.Done():
		t.Fatal("event stream blocked graceful shutdown")
	}
	if service.HasLivePushSubscribers("device.online") {
		t.Fatal("subscription leaked")
	}
	finish()
	if err := <-ordinary; err != nil {
		t.Fatal(err)
	}
	if err := <-shutdown; err != nil {
		t.Fatal(err)
	}
}
