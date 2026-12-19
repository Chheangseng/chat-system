package router

import (
	"context"
	"net/http"
	"time"

	"github.com/Chheangseng/chat-system/backend/internal/attachment"
	"github.com/Chheangseng/chat-system/backend/internal/invite"
	"github.com/Chheangseng/chat-system/backend/internal/message"
	"github.com/Chheangseng/chat-system/backend/internal/platform/auth"
	"github.com/Chheangseng/chat-system/backend/internal/platform/httpx"
	"github.com/Chheangseng/chat-system/backend/internal/platform/redisx"
	"github.com/Chheangseng/chat-system/backend/internal/realtime"
	"github.com/Chheangseng/chat-system/backend/internal/room"
	"github.com/Chheangseng/chat-system/backend/internal/user"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
	"gorm.io/gorm"
)

const maxJSONBodyBytes = 1 << 20 // 1 MB

type Dependencies struct {
	DB                *gorm.DB
	Redis             *redis.Client
	JWTManager        *auth.JWTManager
	RateLimiter       *redisx.RateLimiter
	AllowedOrigins    []string
	UserHandler       *user.Handler
	RoomHandler       *room.Handler
	InviteHandler     *invite.Handler
	MessageHandler    *message.Handler
	AttachmentHandler *attachment.Handler
	WSHandler         *realtime.Handler

	// EnableSwagger exposes Swagger UI at /swagger/index.html.
	EnableSwagger bool
}

func New(deps Dependencies) *gin.Engine {
	r := gin.New()
	r.Use(
		httpx.RequestIDMiddleware(),
		httpx.CORSMiddleware(deps.AllowedOrigins),
		httpx.MaxBodySizeMiddleware(maxJSONBodyBytes),
		gin.Logger(),
		gin.Recovery(),
		httpx.ErrorHandlerMiddleware(),
	)

	if deps.EnableSwagger {
		r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
	}

	r.GET("/health", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()

		status := gin.H{"status": "ok"}
		sqlDB, err := deps.DB.DB()
		if err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unhealthy", "error": err.Error()})
			return
		}
		if err := sqlDB.PingContext(ctx); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unhealthy", "error": err.Error()})
			return
		}
		status["postgres"] = "ok"

		if deps.Redis != nil {
			if err := deps.Redis.Ping(ctx).Err(); err != nil {
				c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unhealthy", "postgres": "ok", "redis": err.Error()})
				return
			}
			status["redis"] = "ok"
		}
		c.JSON(http.StatusOK, status)
	})

	// WebSocket endpoint (authenticates via single-use ?ticket= issued by POST /api/v1/auth/ws-ticket)
	r.GET("/ws", deps.WSHandler.ServeWS)

	ipKey := func(c *gin.Context) string { return c.ClientIP() }
	userKey := func(c *gin.Context) string {
		if uid, ok := httpx.CurrentUserID(c); ok {
			return uid.String()
		}
		return c.ClientIP()
	}

	v1 := r.Group("/api/v1")
	{
		// Public auth endpoints (IP rate-limited)
		authGroup := v1.Group("/auth")
		authGroup.Use(httpx.RateLimitMiddleware(deps.RateLimiter, "auth", 30, time.Minute, ipKey))
		{
			authGroup.POST("/register", deps.UserHandler.Register)
			authGroup.POST("/login", deps.UserHandler.Login)
			authGroup.POST("/refresh", deps.UserHandler.Refresh)
		}

		// Protected endpoints
		protected := v1.Group("")
		protected.Use(httpx.AuthMiddleware(deps.JWTManager))
		{
			// Single-use WebSocket ticket issuance
			protected.POST("/auth/ws-ticket", deps.WSHandler.IssueTicket)

			// Users & presence
			protected.GET("/users", deps.UserHandler.ListUsers)
			protected.GET("/users/me", deps.UserHandler.Me)
			protected.PATCH("/users/me", deps.UserHandler.UpdateMe)
			protected.GET("/users/presence", deps.UserHandler.GetPresence)

			// Rooms
			rooms := protected.Group("/rooms")
			{
				rooms.POST("/direct", deps.RoomHandler.CreateDirect)
				rooms.POST("/group", deps.RoomHandler.CreateGroup)
				rooms.GET("", deps.RoomHandler.ListMyRooms)
				rooms.GET("/discover", deps.RoomHandler.DiscoverPublic)
				rooms.GET("/:roomId", deps.RoomHandler.GetRoom)
				rooms.PATCH("/:roomId", deps.RoomHandler.UpdateRoom)
				rooms.PATCH("/:roomId/status", deps.RoomHandler.UpdateRoomStatus)
				rooms.POST("/:roomId/join", deps.RoomHandler.JoinRoom)
				rooms.POST("/:roomId/leave", deps.RoomHandler.LeaveRoom)

				// Roles & moderation
				rooms.PATCH("/:roomId/members/:userId/role", deps.RoomHandler.UpdateMemberRole)
				rooms.POST("/:roomId/members/:userId/mute", deps.RoomHandler.MuteMember)
				rooms.POST("/:roomId/members/:userId/ban", deps.RoomHandler.BanMember)
				rooms.POST("/:roomId/members/:userId/unban", deps.RoomHandler.UnbanMember)
				rooms.DELETE("/:roomId/members/:userId", deps.RoomHandler.RemoveMember)

				// Delivery & read receipts
				rooms.POST("/:roomId/receipts/delivered", deps.RoomHandler.MarkDelivered)
				rooms.POST("/:roomId/receipts/read", deps.RoomHandler.MarkRead)

				// Room invites (owner/admin)
				rooms.POST("/:roomId/invites", deps.InviteHandler.SendInvite)
				rooms.GET("/:roomId/invites", deps.InviteHandler.ListRoomInvites)

				// Room messages (members only, rate-limited writes)
				rooms.GET("/:roomId/messages", deps.MessageHandler.ListMessages)
				rooms.GET("/:roomId/messages/sync", deps.MessageHandler.SyncMessages)
				rooms.POST(
					"/:roomId/messages",
					httpx.RateLimitMiddleware(deps.RateLimiter, "msg", 60, 10*time.Second, userKey),
					deps.MessageHandler.SendMessage,
				)
				rooms.PATCH("/:roomId/messages/:messageId", deps.MessageHandler.UpdateMessage)
				rooms.DELETE("/:roomId/messages/:messageId", deps.MessageHandler.DeleteMessage)

				// Reactions (idempotent)
				rooms.PUT("/:roomId/messages/:messageId/reactions", deps.MessageHandler.AddReaction)
				rooms.DELETE("/:roomId/messages/:messageId/reactions/:emoji", deps.MessageHandler.RemoveReaction)

				// Attachments (two-step presigned MinIO upload)
				if deps.AttachmentHandler != nil {
					rooms.POST(
						"/:roomId/attachments/presign",
						httpx.RateLimitMiddleware(deps.RateLimiter, "presign", 20, time.Minute, userKey),
						deps.AttachmentHandler.Presign,
					)
				}
			}

			// Attachment completion & download URL issuance
			if deps.AttachmentHandler != nil {
				attachments := protected.Group("/attachments")
				{
					attachments.POST("/:attachmentId/complete", deps.AttachmentHandler.Complete)
					attachments.GET("/:attachmentId", deps.AttachmentHandler.Get)
				}
			}

			// User invites
			invites := protected.Group("/invites")
			{
				invites.GET("/pending", deps.InviteHandler.ListMyPendingInvites)
				invites.POST("/:inviteId/accept", deps.InviteHandler.AcceptInvite)
				invites.POST("/:inviteId/decline", deps.InviteHandler.DeclineInvite)
				invites.POST("/:inviteId/revoke", deps.InviteHandler.RevokeInvite)
			}
		}
	}

	return r
}
