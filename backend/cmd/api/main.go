package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Chheangseng/chat-system/backend/internal/invite"
	"github.com/Chheangseng/chat-system/backend/internal/message"
	"github.com/Chheangseng/chat-system/backend/internal/platform/auth"
	"github.com/Chheangseng/chat-system/backend/internal/platform/config"
	"github.com/Chheangseng/chat-system/backend/internal/platform/database"
	"github.com/Chheangseng/chat-system/backend/internal/realtime"
	"github.com/Chheangseng/chat-system/backend/internal/room"
	"github.com/Chheangseng/chat-system/backend/internal/router"
	"github.com/Chheangseng/chat-system/backend/internal/user"
	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"

	_ "github.com/Chheangseng/chat-system/backend/docs"
)

func init() {
	time.Local = time.UTC
}

//	@title						Chat System API
//	@version					1.0
//	@description				REST API for the chat system. Real-time events are delivered over WebSocket at `GET /ws` (auth via `Authorization: Bearer` header or `?token=`); it is not described in this spec.
//	@host						localhost:8080
//	@schemes					http https
//	@securityDefinitions.apikey	BearerAuth
//	@in							header
//	@name						Authorization
//	@description				Type "Bearer" followed by a space and the JWT access token.

func main() {
	_ = godotenv.Load()

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}
	gin.SetMode(cfg.GinMode)

	db, err := database.Connect(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}

	if err := database.Migrate(
		db,
		&user.User{},
		&room.Room{},
		&room.RoomMember{},
		&invite.RoomInvite{},
		&message.Message{},
	); err != nil {
		log.Fatalf("failed to migrate database: %v", err)
	}

	// Platform & Realtime
	jwtManager := auth.NewJWTManager(cfg.JWTSecret, cfg.JWTExpiresIn)
	hub := realtime.NewHub()

	// Repositories
	userRepo := user.NewRepository(db)
	roomRepo := room.NewRepository(db)
	inviteRepo := invite.NewRepository(db)
	messageRepo := message.NewRepository(db)

	// Domain Services
	userService := user.NewService(userRepo, jwtManager)
	roomService := room.NewService(roomRepo, userService, inviteRepo, hub)
	inviteService := invite.NewService(inviteRepo, roomRepo, userService, hub)
	messageService := message.NewService(messageRepo, roomRepo, userService, hub)

	// Handlers
	r := router.New(router.Dependencies{
		DB:             db,
		JWTManager:     jwtManager,
		UserHandler:    user.NewHandler(userService),
		RoomHandler:    room.NewHandler(roomService),
		InviteHandler:  invite.NewHandler(inviteService),
		MessageHandler: message.NewHandler(messageService),
		WSHandler:      realtime.NewHandler(hub, jwtManager, messageService),
		EnableSwagger:  cfg.GinMode != gin.ReleaseMode,
	})

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("server listening on :%s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server failed: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("shutting down server...")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("server forced to shutdown: %v", err)
	}
	log.Println("server exited cleanly")
}
