package services

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"

	"go.bug.st/serial"
)

var (
	// ErrBadBaudRate indicates an invalid baudrate parameter.
	ErrBadBaudRate = errors.New("bad baudrate")
	// ErrBadDataBits indicates an invalid databits parameter.
	ErrBadDataBits = errors.New("bad databits")
)

// ParseSerialMode parses serial port parameters from URL/form values using the
// same defaults as the WebSocket terminal endpoint.
func ParseSerialMode(values url.Values) (*serial.Mode, error) {
	get := func(key, def string) string {
		if values.Has(key) {
			return values.Get(key)
		}
		return def
	}

	baudrate, err := strconv.Atoi(get("baudrate", "9600"))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrBadBaudRate, err)
	}
	databits, err := strconv.Atoi(get("databits", "8"))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrBadDataBits, err)
	}

	var parity serial.Parity
	switch get("parity", "none") {
	case "odd":
		parity = serial.OddParity
	case "even":
		parity = serial.EvenParity
	case "mark":
		parity = serial.MarkParity
	case "space":
		parity = serial.SpaceParity
	default:
		parity = serial.NoParity
	}

	var stopbits serial.StopBits
	switch get("stopbits", "1") {
	case "1.5":
		stopbits = serial.OnePointFiveStopBits
	case "2":
		stopbits = serial.TwoStopBits
	default:
		stopbits = serial.OneStopBit
	}

	rts := get("rts", "0") == "0"
	dtr := get("dtr", "0") == "0"

	return &serial.Mode{
		BaudRate:          baudrate,
		DataBits:          databits,
		Parity:            parity,
		StopBits:          stopbits,
		InitialStatusBits: &serial.ModemOutputBits{RTS: rts, DTR: dtr},
	}, nil
}
