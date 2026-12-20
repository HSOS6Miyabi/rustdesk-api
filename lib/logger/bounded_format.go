package logger

import (
	"errors"
	"fmt"
	"reflect"
	"time"
	"unicode/utf8"

	"github.com/sirupsen/logrus"
)

// Keep the existing formatter's appearance, while bounding the work before
// the async sink accepts a diagnostic. This does not encode durable audit data.
type boundedFormatter struct{ delegate logrus.Formatter }

var plainErrorType = reflect.TypeOf(errors.New(""))
var wrappedErrorType = reflect.TypeOf(fmt.Errorf("%w", errors.New("")))
var multiWrappedErrorType = reflect.TypeOf(fmt.Errorf("%w %w", errors.New(""), errors.New("")))

func logTextPrefix(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}

func (f boundedFormatter) Format(entry *logrus.Entry) ([]byte, error) {
	x := *entry
	x.Message = logTextPrefix(x.Message, 4096)
	if len(entry.Data) == 0 {
		return f.delegate.Format(&x)
	}
	x.Data = make(logrus.Fields)
	if len(entry.Data) > 16 {
		x.Data["diagnostic_fields_omitted"] = true
		return f.delegate.Format(&x)
	}
	for key, value := range entry.Data {
		var bounded any
		switch v := value.(type) {
		case string:
			bounded = logTextPrefix(v, 512)
		case bool, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64, nil, time.Duration, time.Time:
			bounded = v
		case error:
			t := reflect.TypeOf(v)
			// These standard error records expose a prebuilt immutable message,
			// without calling a custom callback or traversing a wrapper chain.
			if t == plainErrorType || t == wrappedErrorType || t == multiWrappedErrorType {
				rv := reflect.ValueOf(v)
				if rv.IsNil() {
					bounded = t.String()
				} else {
					bounded = logTextPrefix(v.Error(), 512)
				}
			} else {
				bounded = t.String()
			}
		default:
			// Don't call arbitrary fmt.Stringer/GoStringer methods on the
			// request goroutine. Type labels are enough for opaque diagnostics.
			bounded = fmt.Sprintf("%T", value)
		}
		x.Data[logTextPrefix(key, 64)] = bounded
	}
	return f.delegate.Format(&x)
}
