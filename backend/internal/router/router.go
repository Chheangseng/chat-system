package router

import (
	"net/http"

	"github.com/Chheangseng/chat-system/backend/internal/invite"
	"github.com/Chheangseng/chat-system/backend/internal/message"
	"github.com/Chheangseng/chat-system/backend/internal/platform/auth"
	"github.com/Chheangseng/chat-system/backend/internal/platform/httpx"
	"github.com/Chheangseng/chat-system/backend/internal/realtime"
	"github.com/Chheangseng/chat-system/backend/internal/room"
	"github.com/Chheangseng/chat-system/backend/internal/user"
	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
	"gorm.io/gorm"
)

type Dependencies struct {
	DB             *gorm.DB
	JWTManager     *auth.JWTManager
	UserHandler    *user.Handler
	RoomHandler    *room.Handler
	InviteHandler  *invite.Handler
	MessageHandler *message.Handler
	WSHandler      *realtime.Handler

	// EnableSwagger exposes Swagger UI at /swagger/index.html.
	EnableSwagger bool
}

func New(deps Dependencies) *gin.Engine {
	r := gin.New()
	r.Use(httpx.RequestIDMiddleware(), gin.Logger(), gin.Recovery(), httpx.ErrorHandlerMiddleware())

	if deps.EnableSwagger {
		r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
	}

	// Health godoc
	//
	//	@Summary	Health check
	//	@Tags		health
	//	@Produce	json
	//	@Success	200	{object}	map[string]string
	//	@Failure	503	{object}	map[string]string
	//	@Router		/health [get]
	r.GET("/health", func(c *gin.Context) {
		sqlDB, err := deps.DB.DB()
		if err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unhealthy", "error": err.Error()})
			return
		}
		if err := sqlDB.Ping(); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unhealthy", "error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	// WebSocket endpoint (authenticates via Authorization Bearer header or ?token=)
	r.GET("/ws", deps.WSHandler.ServeWS)

	v1 := r.Group("/api/v1")
	{
		// Public auth endpoints
		authGroup := v1.Group("/auth")
		{
			authGroup.POST("/register", deps.UserHandler.Register)
			authGroup.POST("/login", deps.UserHandler.Login)
		}

		// Protected endpoints
		protected := v1.Group("")
		protected.Use(httpx.AuthMiddleware(deps.JWTManager))
		{
			protected.GET("/users", deps.UserHandler.ListUsers)
			protected.GET("/users/me", deps.UserHandler.Me)
			protected.PATCH("/users/me", deps.UserHandler.UpdateMe)

			// Rooms (1-on-1 and group; joining is strictly via invite acceptance)
			rooms := protected.Group("/rooms")
			{
				rooms.POST("/direct", deps.RoomHandler.CreateDirect)
				rooms.POST("/group", deps.RoomHandler.CreateGroup)
				rooms.GET("", deps.RoomHandler.ListMyRooms)
				rooms.GET("/:roomId", deps.RoomHandler.GetRoom)
				rooms.POST("/:roomId/leave", deps.RoomHandler.LeaveRoom)
				rooms.DELETE("/:roomId/members/:userId", deps.RoomHandler.RemoveMember)

				// Room invites (owner only)
				rooms.POST("/:roomId/invites", deps.InviteHandler.SendInvite)
				rooms.GET("/:roomId/invites", deps.InviteHandler.ListRoomInvites)

				// Room messages (members only)
				rooms.GET("/:roomId/messages", deps.MessageHandler.ListMessages)
				rooms.POST("/:roomId/messages", deps.MessageHandler.SendMessage)
				rooms.PATCH("/:roomId/messages/:messageId", deps.MessageHandler.UpdateMessage)
				rooms.DELETE("/:roomId/messages/:messageId", deps.MessageHandler.DeleteMessage)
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
