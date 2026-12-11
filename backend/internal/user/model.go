package user

import (
	"github.com/Chheangseng/chat-system/backend/internal/platform/model"
)

type User struct {
	model.BaseModel
	Username     string `gorm:"size:50;uniqueIndex;not null" json:"username"`
	Email        string `gorm:"size:255;uniqueIndex;not null" json:"email"`
	PasswordHash string `gorm:"not null" json:"-"`
}
