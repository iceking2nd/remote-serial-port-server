package TransferController

import (
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/iceking2nd/remote-serial-port-server/app/models"
	"github.com/iceking2nd/remote-serial-port-server/app/services"
	"github.com/iceking2nd/remote-serial-port-server/global"
	"github.com/sirupsen/logrus"
)

func Start(c *gin.Context) {
	log := global.Log.WithField("function", "app.controllers.TransferController.Start")

	query := c.Request.URL.Query()
	protocol := services.TransferProtocol(c.DefaultQuery("protocol", ""))
	direction := services.TransferDirection(c.DefaultQuery("direction", ""))
	portName := c.DefaultQuery("port", "")

	mode, err := services.ParseSerialMode(query)
	if err != nil {
		models.NewResponse(models.RESPONSE_BAD_TRANSFER_PARAMS, err.Error(), nil).ResponseJson(http.StatusOK, c)
		return
	}

	req := services.TransferRequest{
		PortName:  portName,
		Mode:      mode,
		Protocol:  protocol,
		Direction: direction,
	}
	if v := c.Query("xmodem_blocksize"); v != "" {
		bs, err := strconv.Atoi(v)
		if err != nil {
			models.NewResponse(models.RESPONSE_BAD_TRANSFER_PARAMS, "invalid xmodem_blocksize: "+err.Error(), nil).ResponseJson(http.StatusOK, c)
			return
		}
		req.XModemBlockSize = bs
	}
	if v := c.Query("xmodem_checksum"); v != "" {
		req.XModemChecksum = v == "1" || v == "true"
	}

	cleanup := false

	if direction == services.TransferDirectionSend {
		if err := c.Request.ParseMultipartForm(32 << 20); err != nil {
			models.NewResponse(models.RESPONSE_BAD_TRANSFER_PARAMS, "parse multipart form: "+err.Error(), nil).ResponseJson(http.StatusOK, c)
			return
		}
		headers := c.Request.MultipartForm.File["files"]
		if len(headers) == 0 {
			headers = c.Request.MultipartForm.File["file"]
		}
		if len(headers) == 0 {
			models.NewResponse(models.RESPONSE_BAD_TRANSFER_PARAMS, "no files uploaded", nil).ResponseJson(http.StatusOK, c)
			return
		}

		workDir, err := os.MkdirTemp("", "rsps-transfer-upload-")
		if err != nil {
			log.WithError(err).Error("failed to create upload workdir")
			models.NewResponse(models.RESPONSE_START_TRANSFER_ERROR, err.Error(), nil).ResponseJson(http.StatusOK, c)
			return
		}
		cleanup = true
		defer func() {
			if cleanup {
				_ = os.RemoveAll(workDir)
			}
		}()

		used := make(map[string]bool, len(headers))
		uploads := make([]services.TransferUploadFile, 0, len(headers))
		for _, fh := range headers {
			name := uniqueFileName(fh.Filename, used)
			dst := filepath.Join(workDir, name)
			size, err := saveUploadedFile(fh, dst)
			if err != nil {
				log.WithError(err).WithField("file", fh.Filename).Error("failed to save uploaded file")
				models.NewResponse(models.RESPONSE_START_TRANSFER_ERROR, err.Error(), nil).ResponseJson(http.StatusOK, c)
				return
			}
			uploads = append(uploads, services.TransferUploadFile{
				Path: dst,
				Name: name,
				Size: size,
			})
		}
		req.Files = uploads
		req.WorkDir = workDir
	}

	status, err := services.GetTransferManager().StartTransfer(req)
	if err != nil {
		code := models.RESPONSE_START_TRANSFER_ERROR
		switch {
		case errors.Is(err, services.ErrInvalidTransfer):
			code = models.RESPONSE_BAD_TRANSFER_PARAMS
		case errors.Is(err, services.ErrTransferActive):
			code = models.RESPONSE_TRANSFER_BUSY
		}
		log.WithError(err).WithFields(logrus.Fields{
			"port":      portName,
			"protocol":  protocol,
			"direction": direction,
		}).Warn("failed to start transfer")
		models.NewResponse(code, err.Error(), nil).ResponseJson(http.StatusOK, c)
		return
	}
	cleanup = false

	log.WithFields(logrus.Fields{
		"id":        status.ID,
		"port":      portName,
		"protocol":  protocol,
		"direction": direction,
	}).Info("transfer started")
	models.NewResponse(models.RESPONSE_OK, "ok", status).ResponseJson(http.StatusOK, c)
}

func uniqueFileName(original string, used map[string]bool) string {
	base := services.SanitizeFileName(original)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	name := base
	for i := 1; used[name]; i++ {
		name = fmt.Sprintf("%s(%d)%s", stem, i, ext)
	}
	used[name] = true
	return name
}

func saveUploadedFile(fh *multipart.FileHeader, dst string) (int64, error) {
	src, err := fh.Open()
	if err != nil {
		return 0, fmt.Errorf("open uploaded file %s: %w", fh.Filename, err)
	}
	defer src.Close()

	out, err := os.Create(dst)
	if err != nil {
		return 0, fmt.Errorf("create upload file: %w", err)
	}
	n, copyErr := io.Copy(out, src)
	closeErr := out.Close()
	if copyErr != nil {
		return 0, fmt.Errorf("save uploaded file %s: %w", fh.Filename, copyErr)
	}
	if closeErr != nil {
		return 0, closeErr
	}
	return n, nil
}
