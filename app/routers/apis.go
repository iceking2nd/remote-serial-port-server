package routers

import (
	"github.com/gin-gonic/gin"
	"github.com/iceking2nd/remote-serial-port-server/app/controllers/PortController"
	"github.com/iceking2nd/remote-serial-port-server/app/controllers/SystemController"
	"github.com/iceking2nd/remote-serial-port-server/app/controllers/TransferController"
	"github.com/iceking2nd/remote-serial-port-server/app/middlewares"
)

func apiRoutesRegister(route *gin.RouterGroup) {
	systemRoutes := route.Group("/system")
	systemRoutes.GET("/key", SystemController.GetAPIKey)

	portRoutes := route.Group("/port")
	portRoutes.GET("/", middlewares.CheckAPIKey(), PortController.List)
	portRoutes.GET("/open", middlewares.CheckAPIKey(), PortController.Open)

	transferRoutes := route.Group("/transfer", middlewares.CheckAPIKey())
	transferRoutes.POST("/start", TransferController.Start)
	transferRoutes.GET("/status", TransferController.Status)
	transferRoutes.POST("/cancel", TransferController.Cancel)
	transferRoutes.GET("/download", TransferController.Download)
	transferRoutes.POST("/close", TransferController.Close)
}
