package logger

import (
	"context"
	nested "github.com/antonfisher/nested-logrus-formatter"
	log "github.com/sirupsen/logrus"
	"io"
	"os"
	"sync/atomic"
	"time"
)

const (
	DebugMode       = "debug"
	ReleaseMode     = "release"
	ShutdownTimeout = 2 * time.Second
)

type Config struct {
	Path         string
	Level        string
	ReportCaller bool
}

var activeDiagnostics atomic.Pointer[diagnosticBuffer]

// DiagnosticStatus is a process-local snapshot of non-audit diagnostics only.
// Counts are decimal JSON strings to preserve exact values in browser clients.
// No sink, database, or queue drain is consulted when reading this snapshot.
type DiagnosticStatus struct {
	Available  bool   `json:"available"`
	Dropped    uint64 `json:"dropped_entries,string"`
	SinkErrors uint64 `json:"sink_errors,string"`
}

func DiagnosticSnapshot() DiagnosticStatus {
	b := activeDiagnostics.Load()
	if b == nil {
		return DiagnosticStatus{}
	}
	return DiagnosticStatus{Available: true, Dropped: b.dropped.Load(), SinkErrors: b.sinkErrors.Load()}
}

func Shutdown(ctx context.Context) error {
	b := activeDiagnostics.Load()
	if b == nil {
		return nil
	}
	return b.CloseContext(ctx)
}

func New(c *Config) *log.Logger {
	log.SetFormatter(boundedFormatter{delegate: &nested.Formatter{
		// HideKeys:        true,
		TimestampFormat: "[2006-01-02 15:04:05]",
		NoColors:        true,
		NoFieldsColors:  true,
		//FieldsOrder:     []string{"name", "age"},
	}})

	// 日志文件
	f := c.Path
	var write io.Writer
	var closer io.Closer
	if f != "" {
		fwriter, err := newRotatingFileWriter(f, time.Now)
		if err != nil {
			panic("open log file fail!")
		}
		closer = fwriter
		write = io.MultiWriter(fwriter, os.Stdout)
	} else {
		write = os.Stdout
	}

	buffer := newDiagnosticBuffer(write, closer, 256, 16<<10)
	activeDiagnostics.Store(buffer)
	log.SetOutput(buffer)

	log.SetReportCaller(c.ReportCaller)

	level, err2 := log.ParseLevel(c.Level)
	if err2 != nil {
		level = log.DebugLevel
	}
	log.SetLevel(level)

	return log.StandardLogger()
}
