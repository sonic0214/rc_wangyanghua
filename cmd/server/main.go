package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"notify-service/internal/adapter"
	"notify-service/internal/api"
	"notify-service/internal/config"
	"notify-service/internal/httpclient"
	"notify-service/internal/middleware"
	"notify-service/internal/repository"
	"notify-service/internal/service"
	"notify-service/internal/worker"
)

func main() {
	cfg, err := config.Load("configs/config.yaml")
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	dsn := repository.BuildDSN(cfg.Database)
	db, err := repository.NewDB(dsn)
	if err != nil {
		log.Fatalf("failed to connect database: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		log.Fatalf("failed to get sql db: %v", err)
	}
	sqlDB.SetMaxOpenConns(cfg.Database.MaxOpenConns)
	sqlDB.SetMaxIdleConns(cfg.Database.MaxIdleConns)

	repo := repository.NewMessageRepo(db)
	registry := adapter.NewRegistry()
	rateLimiter := middleware.NewRateLimiter(cfg.RateLimit.DefaultQPS, cfg.RateLimit.Providers)
	circuitBreaker := middleware.NewCircuitBreaker(
		cfg.CircuitBreaker.FailureThreshold,
		cfg.CircuitBreaker.MinRequests,
		cfg.CircuitBreaker.OpenDuration,
	)
	httpClient := httpclient.NewHTTPClient(cfg.HTTPClient)

	notifyService := service.NewNotifyService(registry, repo, rateLimiter, circuitBreaker, httpClient, &cfg.Retry)
	handler := api.NewHandler(notifyService)

	r := gin.Default()
	r.POST("/notify", handler.SendNotify)
	r.GET("/notify/:message_id", handler.GetStatus)

	workerRunner := worker.NewRetryWorker(repo, registry, circuitBreaker, httpClient, &cfg.Retry)
	ctx, cancel := context.WithCancel(context.Background())
	go workerRunner.Run(ctx)

	srv := &http.Server{
		Addr:         fmt.Sprintf(":%d", cfg.Server.Port),
		Handler:      r,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
	}

	go func() {
		log.Printf("server starting on port %d", cfg.Server.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("shutting down...")
	cancel()

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("server shutdown error: %v", err)
	}

	if err := sqlDB.Close(); err != nil {
		log.Printf("db close error: %v", err)
	}

	log.Println("server stopped")
}
