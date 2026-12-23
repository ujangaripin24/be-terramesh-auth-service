package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"be-terramesh-auth-service/internal/config"
	"be-terramesh-auth-service/internal/database"
	"be-terramesh-auth-service/internal/domain/delivery"
	"be-terramesh-auth-service/internal/domain/repository"
	"be-terramesh-auth-service/internal/domain/usecase"
	"be-terramesh-auth-service/internal/shared"
	interceptor "be-terramesh-auth-service/internal/shared/interceptor"
	messagebroker "be-terramesh-auth-service/internal/shared/message-broker"

	"github.com/gin-gonic/gin"
)

func main() {
	appCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// database
	cfg, err := config.LoadDatabaseConfig()
	if err != nil {
		log.Fatalf("[SERVICE-AUTH] Gagal memuat konfigurasi: %v", err)
	}

	db, err := database.ConnectPostgreSQL(cfg.DBDsn)
	if err != nil {
		log.Printf("[SERVICE-AUTH] Gagal terhubung ke database PostgreSQL: %v", err)
	} else {
		defer db.Close()
	}

	// redis
	redisCfg, err := config.LoadRedisConfig()
	if err != nil {
		log.Fatalf("[CONFIG] Gagal memuat konfigurasi Redis: %v", err)
	}

	rdb, err := database.ConnectRedis(redisCfg)
	if err != nil {
		log.Fatalf("[REDIS] Status: GAGAL -> %v", err)
	} else {
		defer rdb.Close()
	}

	// mailer
	mailerCfg, err := config.LoadMailerConfig()
	if err != nil {
		log.Fatalf("[CONFIG] Gagal memuat konfigurasi Mailer: %v", err)
	}

	// jwt token config
	tokenCfg, err := config.LoadTokenConfig()
	if err != nil {
		log.Fatalf("[CONFIG] Gagal memuat konfigurasi Token JWT: %v", err)
	}

	// kafka message broker (terisolasi di internal/shared/message-broker)
	kafkaCfg, err := config.LoadKafkaConfig()
	if err != nil {
		log.Fatalf("[CONFIG] Gagal memuat konfigurasi Kafka: %v", err)
	}

	kafkaClient, err := database.ConnectKafka(kafkaCfg)
	if err != nil {
		log.Printf("[SERVICE-AUTH] Gagal terhubung ke Kafka: %v", err)
	} else {
		defer kafkaClient.Close()
	}

	broker := messagebroker.NewBroker(db, kafkaClient, kafkaCfg.ClientID)

	// dependency injection (clean architecture)
	authRepo := repository.NewPostgresAuthRepository(db)
	activationRepo := repository.NewRedisActivationRepository(rdb)
	sessionRepo := repository.NewRedisSessionRepository(rdb)
	mailer := shared.NewGomailMailer(mailerCfg)

	authMiddleware := interceptor.VerifyTokenMiddleware(tokenCfg.AccessSecret, sessionRepo)
	authUsecase := usecase.NewAuthUsecase(
		authRepo,
		activationRepo,
		sessionRepo,
		mailer,
		mailerCfg,
		tokenCfg,
		kafkaCfg,
		broker,
	)
	authHandler := delivery.NewAuthHandler(authUsecase, authMiddleware, tokenCfg)

	// jalankan worker message-broker secara asynchronous di background
	var workerWG sync.WaitGroup
	workerWG.Add(1)
	go func() {
		defer workerWG.Done()
		broker.StartOutboxWorker(appCtx)
	}()

	userEventsConsumer := broker.NewConsumer(kafkaCfg.UserEventsTopic, kafkaCfg.ConsumerGroup)
	authUsecase.RegisterEventHandlers(userEventsConsumer)
	workerWG.Add(1)
	go func() {
		defer workerWG.Done()
		userEventsConsumer.Start(appCtx)
	}()

	r := gin.Default()

	r.GET("/auth/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":  http.StatusOK,
			"message": "[SERVICE-AUTH] Server Berhasil Berjalan",
			"date":    time.Now().Format("2006-01-02 15:04:05"),
		})
	})

	authHandler.RegisterRoutes(r)

	srv := &http.Server{
		Addr:    ":" + cfg.AppPort,
		Handler: r,
	}

	serverErr := make(chan error, 1)
	go func() {
		fmt.Println("[SERVICE-AUTH] Server running on port:", cfg.AppPort)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	select {
	case err := <-serverErr:
		log.Fatalf("[SERVICE-AUTH] Gagal menjalankan server: %v", err)
	case <-appCtx.Done():
		stop()
		log.Println("[SERVICE-AUTH] Menerima sinyal berhenti, mematikan server dengan bersih...")

		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if err := srv.Shutdown(shutdownCtx); err != nil {
			log.Printf("[SERVICE-AUTH] Paksa menutup server HTTP: %v", err)
		}

		workerDone := make(chan struct{})
		go func() {
			workerWG.Wait()
			close(workerDone)
		}()

		select {
		case <-workerDone:
		case <-shutdownCtx.Done():
		}

		log.Println("[SERVICE-AUTH] Server berhasil dimatikan")
	}
}
