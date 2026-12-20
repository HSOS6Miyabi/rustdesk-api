package logger

import (
	"strings"
	"testing"

	"github.com/sirupsen/logrus"
)

type diagnosticStringer struct{}

func (diagnosticStringer) String() string { panic("untrusted formatting method invoked") }

func TestDiagnosticFormatBoundsFieldsWithoutCallingUnknownFormatter(t *testing.T) {
	f := boundedFormatter{delegate: &logrus.TextFormatter{DisableTimestamp: true, DisableColors: true}}
	entry := &logrus.Entry{Message: strings.Repeat("中", 3000), Data: logrus.Fields{"raw": strings.Repeat("a", 9000), "custom": diagnosticStringer{}}, Level: logrus.WarnLevel}
	line, err := f.Format(entry)
	if err != nil || len(line) > 5000 || !strings.Contains(string(line), "logger.diagnosticStringer") || !strings.Contains(string(line), "…") {
		t.Fatalf("unexpected bounded format; size=%d err=%v", len(line), err)
	}
	if len(entry.Message) != 9000 || len(entry.Data["raw"].(string)) != 9000 {
		t.Fatal("formatter mutated original record")
	}
}
