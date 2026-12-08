package cache

import (
	"os"
	"strings"
	"sync"
	"testing"
)

func TestCacheReplacesDecodedFieldsAndRejectsNilTargets(t *testing.T) {
	file := NewFileCache()
	file.SetDir(t.TempDir())
	memory := NewMemoryCache(0)
	defer memory.Close()
	stores := map[string]Handler{"file":file,"memory":memory}
	if os.Getenv("REDIS_TEST_ADDR")!="" {
		redis := NewRedis(redisIntegrationOptions(t))
		defer redis.Close()
		stores["redis"]=redis
	}
	for name,store:=range stores {
		t.Run(name,func(t *testing.T){
			const key="test:cache:replacement"
			defer store.Delete(key)
			if err:=store.Set(key,map[string]string{"current":"new"},60);err!=nil{t.Fatal(err)}
			result:=map[string]string{"stale":"previous"}
			if err:=store.Get(key,&result);err!=nil||len(result)!=1||result["current"]!="new"{
				t.Fatalf("cache retained earlier fields: %v (%v)",result,err)
			}
			var nilTarget *map[string]string
			if err:=store.Get(key,nilTarget);err==nil{t.Fatal("nil pointer accepted")}
			if err:=store.Delete(key);err!=nil{t.Fatal(err)}
			if err:=store.Get(key,nilTarget);err==nil{t.Fatal("nil pointer accepted on cache miss")}
		})
	}
	simple:=NewSimpleCache()
	var nilValue *int
	if err:=simple.Set("nil",nilValue,0);err!=nil{t.Fatal(err)}
	result:=42
	if err:=simple.Get("nil",&result);err!=nil||result!=0{t.Fatalf("nil cache value: %d %v",result,err)}
	if err:=simple.Get("nil",nilValue);err==nil{t.Fatal("nil pointer accepted")}
}

func TestFileCachePublishesCompleteEntries(t *testing.T) {
	writer,reader:=NewFileCache(),NewFileCache()
	dir:=t.TempDir()
	writer.SetDir(dir)
	reader.SetDir(dir)
	first,second:=strings.Repeat("a",65536),strings.Repeat("b",65536)
	if err:=writer.Set("shared",first,60);err!=nil{t.Fatal(err)}
	var wg sync.WaitGroup
	wg.Add(1)
	go func(){
		defer wg.Done()
		for i:=0;i<150;i++{
			value:=first
			if i%2==1{value=second}
			if err:=writer.Set("shared",value,60);err!=nil{t.Error(err);return}
		}
	}()
	defer wg.Wait()
	for i:=0;i<300;i++{
		var result string
		if err:=reader.Get("shared",&result);err!=nil||(result!=first&&result!=second){
			t.Errorf("read incomplete cached entry: %d bytes (%v)",len(result),err)
			break
		}
	}
}
