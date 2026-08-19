package api

import (
	"github.com/bimal009/distributed-file-system/internal/auth"
	"github.com/bimal009/distributed-file-system/internal/uploads"
	"github.com/gin-gonic/gin"
)

type RouterRegister struct {
	r           *gin.Engine
	authService auth.AuthService
	authHandler *auth.Handler
	fileHandler *uploads.FileHandler
}

func NewRouterRegister(
	r *gin.Engine,
	authService auth.AuthService,
	authHandler *auth.Handler,
	fileHandler *uploads.FileHandler,
) *RouterRegister {
	return &RouterRegister{
		r:           r,
		authService: authService,
		authHandler: authHandler,
		fileHandler: fileHandler,
	}
}

func (rr *RouterRegister) RegisterRoutes() {
	api := rr.r.Group("/api")

	api.POST("/login", rr.authHandler.Login)
	api.POST("/register", rr.authHandler.Register)

	protected := api.Group("/")
	protected.Use(auth.AuthMiddleware(rr.authService))
	{
		protected.GET("/me", rr.authHandler.Me)
		protected.POST("/logout", rr.authHandler.Logout)

		files := protected.Group("/files")
		{
			files.POST("/init", rr.fileHandler.Init)
			files.GET("", rr.fileHandler.ListByUser)
			files.GET("/:id", rr.fileHandler.GetByID)
			files.GET("/:id/chunks", rr.fileHandler.ListChunks)
			files.GET("/:id/download", rr.fileHandler.Download)
			files.PUT("/:id/chunks/:index", rr.fileHandler.UploadChunk)
			files.POST("/:id/complete", rr.fileHandler.Complete)
		}
	}
}
