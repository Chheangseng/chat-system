package main

import (
	"log"
	"time"

	"github.com/Chheangseng/chat-system/backend/internal/config"
	"github.com/Chheangseng/chat-system/backend/internal/database"
	"github.com/Chheangseng/chat-system/backend/internal/router"
	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
)

func init() {
	time.Local = time.UTC
}

func main() {
	_ = godotenv.Load()

	cfg := config.Load()
	gin.SetMode(cfg.GinMode)

	db, err := database.Connect(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}

	r := router.New(db)

	log.Printf("server listening on :%s", cfg.Port)
	if err := r.Run(":" + cfg.Port); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}
