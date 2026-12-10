package models

import "time"

type User struct {
	ID             int64     `json:"id"`
	Email          string    `json:"email"`
	Name           string    `json:"name"`
	Role           Role      `json:"role"`
	OrganizationID *int64    `json:"organization_id,omitempty"`
	Active         bool      `json:"active"`
	CreatedAt      time.Time `json:"created_at"`
}

type Role string

const (
	RoleGlobalAdmin Role = "global_admin"
	RoleOrgAdmin    Role = "org_admin"
	RoleAgent       Role = "agent"
	RoleClient      Role = "client"
)

type Organization struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Active    bool      `json:"active"`
	CreatedAt time.Time `json:"created_at"`
}

type Session struct {
	TokenHash string
	UserID    int64
	ExpiresAt time.Time
}
