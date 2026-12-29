package TransferController

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/iceking2nd/remote-serial-port-server/app/models"
	"github.com/iceking2nd/remote-serial-port-server/app/services"
	"github.com/iceking2nd/remote-serial-port-server/global"
)

func Status(c *gin.Context) {
	log := global.Log.WithField("function", "app.controllers.TransferController.Status")

	id := c.DefaultQuery("id", "")
	if id == "" {
		models.NewResponse(models.RESPONSE_BAD_TRANSFER_PARAMS, "id is required", nil).ResponseJson(http.StatusOK, c)
		return
	}
	st, ok := services.GetTransferManager().GetTransferStatus(id)
	if !ok {
		log.WithField("id", id).Debug("transfer not found")
		models.NewResponse(models.RESPONSE_TRANSFER_NOT_FOUND, "transfer not found", nil).ResponseJson(http.StatusOK, c)
		return
	}
	models.NewResponse(models.RESPONSE_OK, "ok", st).ResponseJson(http.StatusOK, c)
}
