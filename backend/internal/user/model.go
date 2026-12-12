package user

import (
	"github.com/Chheangseng/chat-system/backend/internal/platform/model"
)

type User struct {
	model.BaseModel
	model.SoftDelete
	Username     string  `gorm:"size:50;not null" json:"username"`
	Name         *string `gorm:"size:100" json:"name,omitempty"`
	Email        string  `gorm:"size:255;not null" json:"email"`
	PasswordHash string  `gorm:"not null" json:"-"`
}
