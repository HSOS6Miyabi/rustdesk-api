package cache

import (
    "encoding/json"
    "errors"
    "reflect"
)

type Handler interface {
	Get(key string, value interface{}) error
	Set(key string, value interface{}, exp int) error
	Delete(key string) error
	Gc() error
}

// MaxTimeOut 最大超时时间

const (
	TypeMem    = "memory"
	TypeRedis  = "redis"
	TypeFile   = "file"
	MaxTimeOut = 365 * 24 * 3600
)

func New(typ string) Handler {
	var cache Handler
	switch typ {
	case TypeFile:
		cache = NewFileCache()
	case TypeRedis:
		// This constructor has no connection options; use an in-memory cache.
		// A configured Redis cache is created with NewRedis or WrapRedis.
		cache = NewMemoryCache(0)
	case TypeMem: // memory
		cache = NewMemoryCache(0)
	default:
		cache = NewMemoryCache(0)
	}
	return cache
}

func zeroCacheValue(value interface{}) error {
    target := reflect.ValueOf(value)
    if target.Kind() != reflect.Ptr || target.IsNil() {
        return errors.New("cache result must be a non-nil pointer")
    }
    target.Elem().Set(reflect.Zero(target.Elem().Type()))
    return nil
}

func EncodeValue(value interface{}) (string, error) {
	b, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// DecodeValue replaces the previous result only after the entire cached
// value has been decoded successfully.
func DecodeValue(value string, result interface{}) error {
	target := reflect.ValueOf(result)
	if target.Kind() != reflect.Ptr || target.IsNil() {
		return errors.New("cache result must be a non-nil pointer")
	}
	decoded := reflect.New(target.Elem().Type())
	if err := json.Unmarshal([]byte(value), decoded.Interface()); err != nil {
		return err
	}
	target.Elem().Set(decoded.Elem())
	return nil
}
