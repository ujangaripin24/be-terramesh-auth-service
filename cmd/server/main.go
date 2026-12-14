package main

import (
	"fmt"
	"log"
	"net/http"
	"time"

	"be-terramesh-auth-service/internal/config"
	"be-terramesh-auth-service/internal/database"
	"be-terramesh-auth-service/internal/domain/delivery"
	"be-terramesh-auth-service/internal/domain/repository"
	"be-terramesh-auth-service/internal/domain/usecase"

	"github.com/gin-gonic/gin"
)

func main() {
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

	authRepo := repository.NewPostgresAuthRepository(db)
	authUsecase := usecase.NewAuthUsecase(authRepo)
	authHandler := delivery.NewAuthHandler(authUsecase)

	r := gin.Default()

	r.GET("/auth/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":  http.StatusOK,
			"message": "[SERVICE-AUTH] Server Berhasil Berjalan",
			"date":    time.Now().Format("2006-01-02 15:04:05"),
		})
	})

	authHandler.RegisterRoutes(r)

	fmt.Println("[SERVICE-AUTH] Server running on port:", cfg.AppPort)
	if err := r.Run(":" + cfg.AppPort); err != nil {
		log.Fatalf("[SERVICE-AUTH] Gagal menjalankan server: %v", err)
	}
}
