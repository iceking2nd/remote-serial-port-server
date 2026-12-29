package PortController

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/iceking2nd/remote-serial-port-server/app/models"
	"github.com/iceking2nd/remote-serial-port-server/app/services"
	"github.com/iceking2nd/remote-serial-port-server/global"
	"github.com/sirupsen/logrus"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

func Open(c *gin.Context) {
	log := global.Log.WithField("function", "app.controllers.PortController.Open")

	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		log.Println("Failed to upgrade WebSocket:", err)
		return
	}
	defer conn.Close()

	port := c.DefaultQuery("port", "")
	mode, err := services.ParseSerialMode(c.Request.URL.Query())
	if err != nil {
		code := models.RESPONSE_BAD_BUADRATE
		if errors.Is(err, services.ErrBadDataBits) {
			code = models.RESPONSE_BAD_DATABITS
		}
		models.NewResponse(code, err.Error(), nil).ResponseJson(http.StatusOK, c)
		return
	}

	log.WithFields(logrus.Fields{
		"port":     port,
		"baudrate": mode.BaudRate,
		"databits": mode.DataBits,
		"parity":   mode.Parity,
		"stopbits": mode.StopBits,
		"rts":      mode.InitialStatusBits.RTS,
		"dtr":      mode.InitialStatusBits.DTR,
	}).Debug("open port with parameters")

	subscriberID := uuid.New().String()
	subscriber := &services.Subscriber{
		ID:   subscriberID,
		Send: make(chan []byte, 64),
	}

	session, err := services.GetPortManager().OpenPort(port, mode, subscriber)
	if err != nil {
		models.NewResponse(models.RESPONSE_OPEN_SERIAL_PORT_ERROR, err.Error(), nil).ResponseJson(http.StatusOK, c)
		return
	}
	defer services.GetPortManager().RemoveSubscriber(port, subscriberID)

	// goroutine: forward serial port data from subscriber channel to WebSocket
	go func() {
		for data := range subscriber.Send {
			if err := conn.WriteMessage(websocket.TextMessage, data); err != nil {
				log.WithError(err).Debug("failed to write to WebSocket")
				return
			}
		}
	}()

	// main loop: read from WebSocket and write to serial port
	for {
		_, msg, err := conn.ReadMessage()
		if err != nil {
			log.WithError(err).Debugln("WebSocket read error")
			break
		}
		_, err = session.WriteTerminal(msg)
		if err != nil {
			if errors.Is(err, services.ErrTransferActive) {
				log.Debug("serial port is busy with a file transfer, ignoring terminal input")
				continue
			}
			log.WithError(err).Errorln("error writing to serial port")
			break
		}
	}
}
