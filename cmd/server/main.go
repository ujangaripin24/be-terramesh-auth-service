package main

import (
	"fmt"
	"log"
	"net/http"
	"time"

	"be-terramesh-auth-service/internal/config"
	"be-terramesh-auth-service/internal/database"

	"github.com/gin-gonic/gin"
)

func main() {
	cfg, err := config.LoadConfig()
	if err != nil {
		log.Fatalf("[SERVICE-AUTH] Gagal memuat konfigurasi: %v", err)
	}

	db, err := database.Connect(cfg.DBDsn)
	if err != nil {
		log.Printf("[SERVICE-AUTH] Gagal terhubung ke database PostgreSQL: %v", err)
	} else {
		defer db.Close()
	}

	r := gin.Default()

	r.GET("/auth/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":  http.StatusOK,
			"message": "[SERVICE-AUTH] Server Berhasil Berjalan",
			"date":    time.Now().Format("2006-01-02 15:04:05"),
		})
	})

	fmt.Println("[SERVICE-AUTH] Server running on port:", cfg.AppPort)
	if err := r.Run(":" + cfg.AppPort); err != nil {
		log.Fatalf("[SERVICE-AUTH] Gagal menjalankan server: %v", err)
	}
}
