package TransferController

import (
	"net/http"
	"os"

	"github.com/gin-gonic/gin"
	"github.com/iceking2nd/remote-serial-port-server/app/models"
	"github.com/iceking2nd/remote-serial-port-server/app/services"
	"github.com/iceking2nd/remote-serial-port-server/global"
)

func Download(c *gin.Context) {
	log := global.Log.WithField("function", "app.controllers.TransferController.Download")

	id := c.DefaultQuery("id", "")
	name := c.DefaultQuery("name", "")
	if id == "" || name == "" {
		models.NewResponse(models.RESPONSE_BAD_TRANSFER_PARAMS, "id and name are required", nil).ResponseJson(http.StatusOK, c)
		return
	}
	path, ok := services.GetTransferManager().TransferDownload(id, name)
	if !ok {
		log.WithFields(map[string]interface{}{"id": id, "name": name}).Debug("transfer file not found")
		models.NewResponse(models.RESPONSE_TRANSFER_NOT_FOUND, "transfer file not found", nil).ResponseJson(http.StatusOK, c)
		return
	}
	if _, err := os.Stat(path); err != nil {
		log.WithError(err).WithField("id", id).Warn("transfer file missing on disk")
		models.NewResponse(models.RESPONSE_TRANSFER_FILE_ERROR, err.Error(), nil).ResponseJson(http.StatusOK, c)
		return
	}
	log.WithFields(map[string]interface{}{"id": id, "name": name}).Info("downloading transfer file")
	c.FileAttachment(path, name)
}
