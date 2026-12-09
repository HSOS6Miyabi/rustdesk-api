package cache

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestMemoryCacheReplacementCountsOnlyCurrentValue(t *testing.T) {
	c := NewMemoryCache(24)
	defer c.stopEviction()
	for i := 0; i < 100; i++ {
		if err := c.Set("same", strings.Repeat("x", 10), 60); err != nil {
			t.Fatal(err)
		}
	}
	if c.usedBytes != 16 {
		t.Fatalf("replacement used %d bytes, expected 16", c.usedBytes)
	}
	if err := c.Set("extra", "y", 60); err != nil {
		t.Fatal(err)
	}
	var result string
	if err := c.Get("same", &result); err != nil || result != strings.Repeat("x", 10) {
		t.Fatalf("replacement was evicted: %q %v", result, err)
	}
	if c.usedBytes > c.maxBytes {
		t.Fatalf("memory budget exceeded: %d > %d", c.usedBytes, c.maxBytes)
	}
}

func TestMemoryCacheEvictsAfterGrowingReplacement(t *testing.T) {
	c := NewMemoryCache(24)
	defer c.stopEviction()
	for _, key := range []string{"a", "b"} {
		if err := c.Set(key, "x", 60); err != nil { t.Fatal(err) }
	}
	if err := c.Set("a", strings.Repeat("z", 19), 60); err != nil { t.Fatal(err) }
	if _, found := c.data["b"]; found { t.Fatal("least recently used entry was not evicted") }
	var actual string
	if err := c.Get("a", &actual); err != nil || actual != strings.Repeat("z", 19) {
		t.Fatalf("replacement lost: %q %v", actual, err)
	}
}

func TestMemoryCacheEvictsAtNextDeadline(t *testing.T) {
	c:=NewMemoryCache(0)
	defer c.stopEviction()
	if err:=c.Set("short","value",1);err!=nil{t.Fatal(err)}
	deadline:=time.Now().Add(3*time.Second)
	for time.Now().Before(deadline) {
		c.mu.Lock()
		remaining:=len(c.data)
		c.mu.Unlock()
		if remaining==0{return}
		time.Sleep(20*time.Millisecond)
	}
	t.Fatal("expired cache item was not removed")
}

type blockingCacheValue struct {
	started chan struct{}
	release chan struct{}
}

func (v blockingCacheValue) MarshalJSON() ([]byte, error) {
	close(v.started)
	<-v.release
	return []byte(`"slow"`), nil
}

func TestMemoryCacheSerializationDoesNotBlockOtherKeys(t *testing.T) {
	cache := NewMemoryCache(0)
	defer cache.Close()
	if err := cache.Set("ready", "value", 60); err != nil {
		t.Fatal(err)
	}
	value := blockingCacheValue{started: make(chan struct{}), release: make(chan struct{})}
	written := make(chan error, 1)
	go func() { written <- cache.Set("slow", value, 60) }()
	<-value.started
	read := make(chan error, 1)
	go func() {
		var actual string
		err := cache.Get("ready", &actual)
		if err == nil && actual != "value" {
			err = fmt.Errorf("unexpected value %q", actual)
		}
		read <- err
	}()
	select {
	case err := <-read:
		close(value.release)
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		close(value.release)
		<-written
		t.Fatal("serialization blocked an unrelated cache read")
	}
	if err := <-written; err != nil {
		t.Fatal(err)
	}
}
