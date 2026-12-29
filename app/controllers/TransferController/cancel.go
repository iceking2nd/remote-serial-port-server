package TransferController

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/iceking2nd/remote-serial-port-server/app/models"
	"github.com/iceking2nd/remote-serial-port-server/app/services"
	"github.com/iceking2nd/remote-serial-port-server/global"
)

func Cancel(c *gin.Context) {
	log := global.Log.WithField("function", "app.controllers.TransferController.Cancel")

	id := c.DefaultQuery("id", "")
	if id == "" {
		models.NewResponse(models.RESPONSE_BAD_TRANSFER_PARAMS, "id is required", nil).ResponseJson(http.StatusOK, c)
		return
	}
	if err := services.GetTransferManager().CancelTransfer(id); err != nil {
		if errors.Is(err, services.ErrTransferNotFound) {
			models.NewResponse(models.RESPONSE_TRANSFER_NOT_FOUND, err.Error(), nil).ResponseJson(http.StatusOK, c)
			return
		}
		log.WithError(err).WithField("id", id).Warn("failed to cancel transfer")
		models.NewResponse(models.RESPONSE_START_TRANSFER_ERROR, err.Error(), nil).ResponseJson(http.StatusOK, c)
		return
	}
	log.WithField("id", id).Info("transfer cancel requested")
	models.NewResponse(models.RESPONSE_OK, "ok", gin.H{"id": id}).ResponseJson(http.StatusOK, c)
}
