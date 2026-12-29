package services

import (
	"errors"
	"net/url"
	"testing"

	"go.bug.st/serial"
)

func TestParseSerialMode(t *testing.T) {
	mode, err := ParseSerialMode(url.Values{})
	if err != nil {
		t.Fatalf("default parse failed: %v", err)
	}
	if mode.BaudRate != 9600 || mode.DataBits != 8 || mode.Parity != serial.NoParity || mode.StopBits != serial.OneStopBit {
		t.Fatalf("unexpected defaults: %+v", mode)
	}
	if !mode.InitialStatusBits.RTS || !mode.InitialStatusBits.DTR {
		t.Fatalf("unexpected default modem bits: %+v", mode.InitialStatusBits)
	}

	values := url.Values{
		"baudrate": {"115200"},
		"databits": {"7"},
		"parity":   {"even"},
		"stopbits": {"2"},
		"rts":      {"1"},
		"dtr":      {"1"},
	}
	mode, err = ParseSerialMode(values)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if mode.BaudRate != 115200 || mode.DataBits != 7 || mode.Parity != serial.EvenParity || mode.StopBits != serial.TwoStopBits {
		t.Fatalf("unexpected mode: %+v", mode)
	}
	if mode.InitialStatusBits.RTS || mode.InitialStatusBits.DTR {
		t.Fatalf("unexpected modem bits: %+v", mode.InitialStatusBits)
	}

	if _, err := ParseSerialMode(url.Values{"baudrate": {"abc"}}); !errors.Is(err, ErrBadBaudRate) {
		t.Fatalf("bad baudrate error = %v", err)
	}
	if _, err := ParseSerialMode(url.Values{"databits": {"x"}}); !errors.Is(err, ErrBadDataBits) {
		t.Fatalf("bad databits error = %v", err)
	}
}

func TestSanitizeFileName(t *testing.T) {
	cases := map[string]string{
		"../evil.bin":       "evil.bin",
		`..\evil.bin`:       "evil.bin",
		"dir/sub/file.txt":  "file.txt",
		"a\x00b\nc.txt":     "abc.txt",
		`bad<name>:"?*.bin`: "bad_name_____.bin",
		"":                  "received.bin",
		"..":                "received.bin",
		"  trim  .txt  ":    "trim  .txt",
	}
	for input, want := range cases {
		if got := SanitizeFileName(input); got != want {
			t.Errorf("SanitizeFileName(%q) = %q, want %q", input, got, want)
		}
	}
}
