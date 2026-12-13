package main

import (
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/gin-gonic/gin"
)

func main() {
	r := gin.Default()
	date := time.Now()
	today := date.Format("2006-01-02 15:04:05")

	// env port
	port := os.Getenv(("APP_PORT"))
	if port == "" {
		port = "8420"
	}

	r.GET("/auth/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":  http.StatusOK,
			"message": "[SERVICE-AUTH] Server Berhasil Berjalan",
			"date":    today,
		})
	})
	fmt.Println("Server running on port: ", port)
	r.Run(":" + port)
}
