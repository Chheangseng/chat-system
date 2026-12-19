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

	_ "github.com/Chheangseng/chat-system/backend/docs"
	"github.com/Chheangseng/chat-system/backend/internal/attachment"
	"github.com/Chheangseng/chat-system/backend/internal/invite"
	"github.com/Chheangseng/chat-system/backend/internal/message"
	"github.com/Chheangseng/chat-system/backend/internal/outbox"
	"github.com/Chheangseng/chat-system/backend/internal/platform/auth"
	"github.com/Chheangseng/chat-system/backend/internal/platform/config"
	"github.com/Chheangseng/chat-system/backend/internal/platform/database"
	"github.com/Chheangseng/chat-system/backend/internal/platform/redisx"
	"github.com/Chheangseng/chat-system/backend/internal/platform/storage"
	"github.com/Chheangseng/chat-system/backend/internal/realtime"
	"github.com/Chheangseng/chat-system/backend/internal/room"
	"github.com/Chheangseng/chat-system/backend/internal/router"
	"github.com/Chheangseng/chat-system/backend/internal/user"
	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	"github.com/redis/go-redis/v9"
)

//	@title						Chat System API
//	@version					2.0
//	@description				Production-ready room-based real-time chat system API (HTTP + WebSocket).
//	@BasePath					/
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

	db, err := database.ConnectWithOptions(cfg.DatabaseURL, database.PoolOptions{
		MaxOpenConns:    cfg.DBMaxOpenConns,
		MaxIdleConns:    cfg.DBMaxIdleConns,
		ConnMaxLifetime: cfg.DBConnMaxLifetime,
		ConnMaxIdleTime: cfg.DBConnMaxIdleTime,
		LogLevel:        cfg.DBLogLevel,
	})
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
		&message.Reaction{},
		&attachment.Attachment{},
		&outbox.Event{},
		&outbox.AuditLog{},
		&outbox.RoomWebhook{},
	); err != nil {
		log.Fatalf("failed to migrate database: %v", err)
	}

	// Redis (presence, WS tickets, rate limits, pub/sub fan-out, L2 cache)
	var redisClient *redis.Client
	if cfg.RedisAddr != "" {
		rc, err := redisx.Connect(context.Background(), redisx.Options{
			Addr:     cfg.RedisAddr,
			Password: cfg.RedisPassword,
			DB:       cfg.RedisDB,
		})
		if err != nil {
			log.Fatalf("failed to connect to redis (%s): %v", cfg.RedisAddr, err)
		}
		redisClient = rc
		defer func() { _ = redisClient.Close() }()
	}

	// MinIO / S3 object store (presigned attachment uploads)
	var objectStore storage.ObjectStore
	if cfg.MinIOEndpoint != "" {
		ms, err := storage.NewMinIOStore(storage.MinIOOptions{
			Endpoint:       cfg.MinIOEndpoint,
			PublicEndpoint: cfg.MinIOPublicEndpoint,
			AccessKey:      cfg.MinIOAccessKey,
			SecretKey:      cfg.MinIOSecretKey,
			Bucket:         cfg.MinIOBucket,
			UseSSL:         cfg.MinIOUseSSL,
		})
		if err != nil {
			log.Printf("WARN: minio init failed: %v", err)
		} else {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			if err := ms.EnsureBucket(ctx); err != nil {
				log.Printf("WARN: minio bucket check failed: %v", err)
			}
			cancel()
			objectStore = ms
		}
	}

	// Platform & Realtime
	jwtManager := auth.NewJWTManagerWithRefresh(cfg.JWTSecret, cfg.JWTExpiresIn, cfg.RefreshTokenExpiresIn)
	cache := redisx.NewCache(redisClient, 5*time.Second)
	var (
		tickets     *redisx.TicketStore
		rateLimiter *redisx.RateLimiter
		presence    *redisx.PresenceStore
	)
	if redisClient != nil {
		tickets = redisx.NewTicketStore(redisClient, cfg.WSTicketTTL)
		rateLimiter = redisx.NewRateLimiter(redisClient)
		presence = redisx.NewPresenceStore(redisClient, 90*time.Second)
	}
	hub := realtime.NewHubWithRedis(redisClient, 64, 1024)

	// Repositories
	userRepo := user.NewRepository(db)
	roomRepo := room.NewRepository(db)
	inviteRepo := invite.NewRepository(db)
	messageRepo := message.NewRepository(db)
	attachmentRepo := attachment.NewRepository(db)
	outboxRepo := outbox.NewRepository(db)

	// Domain Services
	userService := user.NewService(userRepo, jwtManager).WithCache(cache).WithPresence(presence)
	roomService := room.NewService(roomRepo, userService, inviteRepo, hub).WithCache(cache)
	inviteService := invite.NewService(inviteRepo, roomRepo, userService, hub).WithCacheInvalidator(roomService)
	attachmentService := attachment.NewService(attachmentRepo, roomService, objectStore)
	messageService := message.NewService(messageRepo, roomRepo, userService, hub).
		WithRoomAccess(roomService).
		WithAttachments(attachmentService)

	// Transactional Outbox Dispatcher
	outboxCtx, outboxCancel := context.WithCancel(context.Background())
	dispatcher := outbox.NewDispatcher(outboxRepo, outbox.LogPushSink{}, outbox.DispatcherOptions{
		PollInterval: cfg.OutboxPollInterval,
		BatchSize:    cfg.OutboxBatchSize,
		MaxAttempts:  cfg.OutboxMaxAttempts,
	})
	go dispatcher.Run(outboxCtx)

	// Handlers
	r := router.New(router.Dependencies{
		DB:                db,
		Redis:             redisClient,
		JWTManager:        jwtManager,
		RateLimiter:       rateLimiter,
		AllowedOrigins:    cfg.AllowedOrigins,
		UserHandler:       user.NewHandler(userService),
		RoomHandler:       room.NewHandler(roomService),
		InviteHandler:     invite.NewHandler(inviteService),
		MessageHandler:    message.NewHandler(messageService),
		AttachmentHandler: attachment.NewHandler(attachmentService),
		WSHandler: realtime.NewHandler(hub, tickets, realtime.ClientDeps{
			Sender:      messageService,
			Rooms:       roomService,
			Receipts:    roomService,
			Sync:        messageService,
			Presence:    presence,
			RateLimiter: rateLimiter,
		}, cfg.AllowedOrigins),
		EnableSwagger: cfg.GinMode != gin.ReleaseMode,
	})

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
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

	log.Println("shutting down gracefully...")
	outboxCancel()
	hub.Close()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("server shutdown error: %v", err)
	}
}
