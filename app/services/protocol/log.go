package protocol

import (
	"io"

	"github.com/iceking2nd/remote-serial-port-server/global"
	"github.com/sirupsen/logrus"
)

func logEntry(function string) *logrus.Entry {
	if global.Log == nil {
		l := logrus.New()
		l.SetOutput(io.Discard)
		return l.WithField("function", function)
	}
	return global.Log.WithField("function", function)
}
