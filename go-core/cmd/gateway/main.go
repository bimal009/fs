package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/bimal009/distributed-file-system/configs"
	"github.com/bimal009/distributed-file-system/internal/api"
	"github.com/bimal009/distributed-file-system/internal/auth"
	db "github.com/bimal009/distributed-file-system/internal/database"
	"github.com/bimal009/distributed-file-system/internal/uploads"
	"github.com/bimal009/distributed-file-system/pkg/logger"
	"github.com/bimal009/distributed-file-system/responses"
	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	if err := godotenv.Load(); err != nil {
		log.Println("no .env file found, relying on environment variables")
	}

	cfg := configs.MustLoadConfig()
	slog := logger.New(cfg.App.Env)

	pool, err := db.ConnectDB(ctx, cfg.Database.URL, slog)
	if err != nil {
		slog.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	r := gin.Default()

	r.Use(cors.New(cors.Config{
		AllowOrigins:     cfg.App.AllowedOrigins,
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS", "PATCH"},
		AllowHeaders:     []string{"Content-Type", "Authorization", "X-Chunk-SHA256"},
		AllowCredentials: true,
	}))

	started := time.Now()

	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, responses.Success("ok", gin.H{
			"uptime": time.Since(started).String(),
		}))
	})

	repo := auth.NewAuthRepo(pool)
	service := auth.NewService(repo, slog)
	handler := auth.NewHandler(service, slog)

	fileRepo := uploads.NewFileRepo(pool)
	chunkRepo := uploads.NewFileChunkRepo(pool)
	fileService := uploads.NewFileService(pool, fileRepo, chunkRepo, slog)
	fileHandler := uploads.NewFileHandler(fileService)

	routes := api.NewRouterRegister(r, service, handler, fileHandler)
	routes.RegisterRoutes()

	srv := &http.Server{
		Addr:         ":" + cfg.App.Port,
		Handler:      r,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	go func() {
		slog.Info("server starting", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("failed to start server", "error", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	slog.Info("shutting down server gracefully")

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer shutdownCancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("server forced shutdown", "error", err)
	}

	slog.Info("server exited")
}
