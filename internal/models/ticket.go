package models

import "time"

type TicketPriority string

const (
	PriorityLow    TicketPriority = "baja"
	PriorityMedium TicketPriority = "media"
	PriorityHigh   TicketPriority = "alta"
	PriorityUrgent TicketPriority = "urgente"
)

type TicketStatus string

const (
	StatusOpen       TicketStatus = "abierto"
	StatusInProgress TicketStatus = "en_progreso"
	StatusWaiting    TicketStatus = "en_espera"
	StatusResolved   TicketStatus = "resuelto"
	StatusClosed     TicketStatus = "cerrado"
)

type Ticket struct {
	ID              int64          `json:"id"`
	OrganizationID  int64          `json:"organization_id"`
	Title           string         `json:"title"`
	Description     string         `json:"description"`
	Priority        TicketPriority `json:"priority"`
	Status          TicketStatus   `json:"status"`
	Category        string         `json:"category"`
	Tags            []string       `json:"tags"`
	CreatedBy       int64          `json:"created_by"`
	AssignedAgentID *int64         `json:"assigned_agent_id,omitempty"`
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
}

type MonthlyAgentReport struct {
	Month          string `json:"month"`
	OrganizationID int64  `json:"organization_id"`
	AgentID        *int64 `json:"agent_id,omitempty"`
	AgentName      string `json:"agent_name"`
	Opened         int    `json:"opened"`
	Closed         int    `json:"closed"`
}

type AuditEntry struct {
	ID             int64          `json:"id"`
	UserID         int64          `json:"user_id"`
	OrganizationID *int64         `json:"organization_id,omitempty"`
	At             time.Time      `json:"at"`
	Action         string         `json:"action"`
	Data           map[string]any `json:"data"`
}

type Notification struct {
	ID        int64      `json:"id"`
	UserID    int64      `json:"user_id"`
	Type      string     `json:"type"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	CreatedAt time.Time  `json:"created_at"`
	ReadAt    *time.Time `json:"read_at,omitempty"`
}
