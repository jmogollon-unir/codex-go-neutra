package services

import (
	"context"
	"errors"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"ticketflow/internal/models"
	"ticketflow/internal/repositories"
)

var ErrTicketNotFound = errors.New("ticket not found")
var ErrTicketForbidden = errors.New("forbidden for this ticket")
var ErrTicketInvalid = errors.New("invalid ticket data")

type TicketService struct {
	repo     *repositories.Tickets
	reports  *repositories.Reports
	activity *Activity
	now      func() time.Time
}
type TicketList struct {
	Items      []models.Ticket `json:"items"`
	Page       int             `json:"page"`
	PerPage    int             `json:"per_page"`
	Total      int             `json:"total"`
	TotalPages int             `json:"total_pages"`
}

func NewTicketService(r *repositories.Tickets, dependencies ...any) *TicketService {
	s := &TicketService{repo: r, now: time.Now}
	for _, dependency := range dependencies {
		switch v := dependency.(type) {
		case *repositories.Reports:
			s.reports = v
		case *Activity:
			s.activity = v
		}
	}
	return s
}
func validPriority(v models.TicketPriority) bool {
	return v == models.PriorityLow || v == models.PriorityMedium || v == models.PriorityHigh || v == models.PriorityUrgent
}
func validStatus(v models.TicketStatus) bool {
	return v == models.StatusOpen || v == models.StatusInProgress || v == models.StatusWaiting || v == models.StatusResolved || v == models.StatusClosed
}
func normalizeTags(tags []string) ([]string, error) {
	seen := map[string]bool{}
	out := []string{}
	for _, tag := range tags {
		tag = strings.ToLower(strings.TrimSpace(tag))
		if tag == "" {
			continue
		}
		if len(tag) > 40 || strings.ContainsAny(tag, ",\n\r") {
			return nil, ErrTicketInvalid
		}
		if !seen[tag] {
			seen[tag] = true
			out = append(out, tag)
		}
	}
	if len(out) > 20 {
		return nil, ErrTicketInvalid
	}
	return out, nil
}
func (s *TicketService) orgScope(actor models.User, requested int64) (int64, error) {
	if actor.Role == models.RoleGlobalAdmin {
		if requested <= 0 || !s.repo.ActiveOrganization(context.Background(), requested) {
			return 0, ErrOrganization
		}
		return requested, nil
	}
	if actor.OrganizationID == nil || !actor.Active {
		return 0, ErrTicketForbidden
	}
	if requested > 0 && requested != *actor.OrganizationID {
		return 0, ErrTicketForbidden
	}
	if !s.repo.ActiveOrganization(context.Background(), *actor.OrganizationID) {
		return 0, ErrOrganization
	}
	return *actor.OrganizationID, nil
}
func (s *TicketService) authorize(actor models.User, t models.Ticket) error {
	if actor.Role == models.RoleGlobalAdmin {
		return nil
	}
	if actor.OrganizationID == nil || *actor.OrganizationID != t.OrganizationID {
		return ErrTicketNotFound
	}
	if actor.Role == models.RoleClient && actor.ID != t.CreatedBy {
		return ErrTicketNotFound
	}
	if actor.Role != models.RoleClient && actor.Role != models.RoleAgent && actor.Role != models.RoleOrgAdmin {
		return ErrTicketForbidden
	}
	return nil
}
func (s *TicketService) Create(ctx context.Context, actor models.User, requestedOrg int64, title, description string, priority models.TicketPriority, category string, tags []string) (models.Ticket, error) {
	orgID, err := s.orgScope(actor, requestedOrg)
	if err != nil {
		return models.Ticket{}, err
	}
	if actor.Role != models.RoleClient && actor.Role != models.RoleAgent && actor.Role != models.RoleOrgAdmin && actor.Role != models.RoleGlobalAdmin {
		return models.Ticket{}, ErrTicketForbidden
	}
	title = strings.TrimSpace(title)
	description = strings.TrimSpace(description)
	category = strings.TrimSpace(category)
	if title == "" || len(title) > 200 || description == "" || len(description) > 20000 || category == "" || len(category) > 100 || !validPriority(priority) {
		return models.Ticket{}, ErrTicketInvalid
	}
	normalized, err := normalizeTags(tags)
	if err != nil {
		return models.Ticket{}, err
	}
	ticket := models.Ticket{OrganizationID: orgID, Title: title, Description: description, Priority: priority, Status: models.StatusOpen, Category: category, Tags: normalized, CreatedBy: actor.ID}
	if err = s.repo.Create(ctx, &ticket, s.now()); err != nil {
		return models.Ticket{}, err
	}
	if s.activity != nil {
		if err = s.activity.RecordInOrg(ctx, actor, &orgID, "ticket.created", map[string]any{"ticket_id": ticket.ID, "title": ticket.Title, "priority": ticket.Priority, "status": ticket.Status, "category": ticket.Category, "tags": ticket.Tags}); err != nil {
			_ = s.repo.Delete(ctx, ticket.ID)
			return models.Ticket{}, err
		}
	}
	return ticket, nil
}
func (s *TicketService) Get(ctx context.Context, actor models.User, id int64) (models.Ticket, error) {
	t, err := s.repo.ByID(ctx, id)
	if errors.Is(err, repositories.ErrNotFound) {
		return t, ErrTicketNotFound
	}
	if err != nil {
		return t, err
	}
	if err = s.authorize(actor, t); err != nil {
		return models.Ticket{}, err
	}
	return t, nil
}
func (s *TicketService) List(ctx context.Context, actor models.User, values url.Values) (TicketList, error) {
	orgID, err := s.orgScope(actor, 0)
	if actor.Role == models.RoleGlobalAdmin {
		orgID = 0
		err = nil
		if raw := strings.TrimSpace(values.Get("organization_id")); raw != "" {
			orgID, err = strconv.ParseInt(raw, 10, 64)
			if err != nil || orgID <= 0 || !s.repo.ActiveOrganization(ctx, orgID) {
				return TicketList{}, ErrTicketInvalid
			}
		}
	}
	if err != nil {
		return TicketList{}, err
	}
	q := repositories.TicketQuery{OrganizationID: orgID, Sort: "created_at"}
	if actor.Role == models.RoleClient {
		q.CreatorID = actor.ID
	} else if actor.Role != models.RoleAgent && actor.Role != models.RoleOrgAdmin && actor.Role != models.RoleGlobalAdmin {
		return TicketList{}, ErrTicketForbidden
	}
	q.Search = strings.TrimSpace(values.Get("q"))
	q.Status = models.TicketStatus(values.Get("status"))
	q.Priority = models.TicketPriority(values.Get("priority"))
	q.Category = strings.TrimSpace(values.Get("category"))
	q.Tag = strings.TrimSpace(values.Get("tag"))
	if q.Status != "" && !validStatus(q.Status) {
		return TicketList{}, ErrTicketInvalid
	}
	if q.Priority != "" && !validPriority(q.Priority) {
		return TicketList{}, ErrTicketInvalid
	}
	if values.Get("agent_id") != "" {
		q.AgentID, err = strconv.ParseInt(values.Get("agent_id"), 10, 64)
		if err != nil || q.AgentID <= 0 {
			return TicketList{}, ErrTicketInvalid
		}
	}
	for key, dest := range map[string]**time.Time{"created_from": &q.CreatedFrom, "created_to": &q.CreatedTo} {
		if raw := strings.TrimSpace(values.Get(key)); raw != "" {
			parsed, e := time.Parse(time.RFC3339, raw)
			if e != nil {
				return TicketList{}, ErrTicketInvalid
			}
			*dest = &parsed
		}
	}
	if q.CreatedFrom != nil && q.CreatedTo != nil && q.CreatedFrom.After(*q.CreatedTo) {
		return TicketList{}, ErrTicketInvalid
	}
	q.Sort = values.Get("sort")
	if q.Sort == "" {
		q.Sort = "created_at"
	}
	if !map[string]bool{"id": true, "organization_id": true, "title": true, "description": true, "priority": true, "status": true, "category": true, "created_at": true, "updated_at": true, "created_by": true, "assigned_agent_id": true, "tags": true}[q.Sort] {
		return TicketList{}, ErrTicketInvalid
	}
	dir := strings.ToLower(values.Get("dir"))
	if dir != "" && dir != "asc" && dir != "desc" {
		return TicketList{}, ErrTicketInvalid
	}
	q.Descending = dir == "desc"
	page, perPage := 1, 20
	if values.Get("page") != "" {
		page, err = strconv.Atoi(values.Get("page"))
		if err != nil || page < 1 {
			return TicketList{}, ErrTicketInvalid
		}
	}
	if values.Get("per_page") != "" {
		perPage, err = strconv.Atoi(values.Get("per_page"))
		if err != nil || perPage < 1 || perPage > 100 {
			return TicketList{}, ErrTicketInvalid
		}
	}
	q.Limit = perPage
	q.Offset = (page - 1) * perPage
	items, total, err := s.repo.List(ctx, q)
	if err != nil {
		return TicketList{}, err
	}
	pages := (total + perPage - 1) / perPage
	return TicketList{Items: items, Page: page, PerPage: perPage, Total: total, TotalPages: pages}, nil
}

// ExportTickets applies the exact list filters and visibility rules but removes page limits.
func (s *TicketService) ExportTickets(ctx context.Context, actor models.User, values url.Values) ([]models.Ticket, error) {
	all := url.Values{}
	for key, vals := range values {
		all[key] = append([]string(nil), vals...)
	}
	all.Del("page")
	all.Del("per_page")
	all.Set("per_page", "100")
	first, err := s.List(ctx, actor, all)
	if err != nil {
		return nil, err
	}
	tickets := append([]models.Ticket(nil), first.Items...)
	for page := 2; page <= first.TotalPages; page++ {
		all.Set("page", strconv.Itoa(page))
		next, e := s.List(ctx, actor, all)
		if e != nil {
			return nil, e
		}
		tickets = append(tickets, next.Items...)
	}
	return tickets, nil
}

func (s *TicketService) MonthlyReport(ctx context.Context, actor models.User, month string) ([]models.MonthlyAgentReport, error) {
	if s.reports == nil {
		return nil, errors.New("monthly report repository unavailable")
	}
	parsed, err := time.Parse("2006-01", month)
	if err != nil || parsed.Format("2006-01") != month {
		return nil, ErrTicketInvalid
	}
	orgID, creatorID := int64(0), int64(0)
	if actor.Role != models.RoleGlobalAdmin {
		if actor.OrganizationID == nil || !actor.Active {
			return nil, ErrTicketForbidden
		}
		orgID = *actor.OrganizationID
		if !s.repo.ActiveOrganization(ctx, orgID) {
			return nil, ErrOrganization
		}
		if actor.Role == models.RoleClient {
			creatorID = actor.ID
		} else if actor.Role != models.RoleAgent && actor.Role != models.RoleOrgAdmin {
			return nil, ErrTicketForbidden
		}
	}
	start := time.Date(parsed.Year(), parsed.Month(), 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, 0)
	return s.reports.MonthlyByAgent(ctx, orgID, creatorID, month, start, end)
}

func (s *TicketService) Update(ctx context.Context, actor models.User, id int64, title, description string, priority models.TicketPriority, category string, tags []string) error {
	t, err := s.Get(ctx, actor, id)
	if err != nil {
		return err
	}
	if actor.Role == models.RoleClient && t.CreatedBy != actor.ID {
		return ErrTicketNotFound
	}
	title = strings.TrimSpace(title)
	description = strings.TrimSpace(description)
	category = strings.TrimSpace(category)
	if title == "" || len(title) > 200 || description == "" || len(description) > 20000 || category == "" || len(category) > 100 || !validPriority(priority) {
		return ErrTicketInvalid
	}
	before := map[string]any{"title": t.Title, "description": t.Description, "priority": t.Priority, "category": t.Category, "tags": t.Tags}
	t.Title, t.Description, t.Priority, t.Category = title, description, priority, category
	t.Tags, err = normalizeTags(tags)
	if err != nil {
		return err
	}
	if err = s.repo.Update(ctx, t, s.now()); errors.Is(err, repositories.ErrNotFound) {
		return ErrTicketNotFound
	}
	if err == nil && s.activity != nil {
		err = s.activity.RecordInOrg(ctx, actor, &t.OrganizationID, "ticket.updated", map[string]any{"ticket_id": t.ID, "before": before, "after": map[string]any{"title": t.Title, "description": t.Description, "priority": t.Priority, "category": t.Category, "tags": t.Tags}})
	}
	return err
}
func (s *TicketService) ChangeStatus(ctx context.Context, actor models.User, id int64, status models.TicketStatus) error {
	t, err := s.Get(ctx, actor, id)
	if err != nil {
		return err
	}
	if actor.Role == models.RoleClient {
		return ErrTicketForbidden
	}
	if !validStatus(status) {
		return ErrTicketInvalid
	}
	if t.Status == status {
		return nil
	}
	if err = s.repo.SetStatus(ctx, t.ID, status, s.now()); errors.Is(err, repositories.ErrNotFound) {
		return ErrTicketNotFound
	}
	if err == nil && s.activity != nil {
		err = s.activity.RecordInOrg(ctx, actor, &t.OrganizationID, "ticket.status_changed", map[string]any{"ticket_id": t.ID, "from": t.Status, "to": status})
		if err == nil {
			s.activity.NotifyUser(ctx, t.CreatedBy, "ticket_status", "Estado del ticket actualizado", "El estado del ticket «"+t.Title+"» cambió de "+string(t.Status)+" a "+string(status)+".")
		}
	}
	return err
}
func (s *TicketService) Assign(ctx context.Context, actor models.User, id int64, agentID *int64) error {
	t, err := s.Get(ctx, actor, id)
	if err != nil {
		return err
	}
	if actor.Role == models.RoleClient {
		return ErrTicketForbidden
	}
	if agentID != nil && !s.repo.IsActiveAgent(ctx, *agentID, t.OrganizationID) {
		return ErrTicketInvalid
	}
	if sameID(t.AssignedAgentID, agentID) {
		return nil
	}
	if err = s.repo.Assign(ctx, t.ID, agentID, s.now()); errors.Is(err, repositories.ErrNotFound) {
		return ErrTicketNotFound
	}
	if err == nil && s.activity != nil {
		err = s.activity.RecordInOrg(ctx, actor, &t.OrganizationID, "ticket.assigned", map[string]any{"ticket_id": t.ID, "from_agent_id": t.AssignedAgentID, "to_agent_id": agentID})
		if err == nil && agentID != nil {
			s.activity.NotifyUser(ctx, *agentID, "ticket_assigned", "Ticket asignado", "Se te asignó el ticket «"+t.Title+"».")
		}
	}
	return err
}
func (s *TicketService) Delete(ctx context.Context, actor models.User, id int64) error {
	t, err := s.Get(ctx, actor, id)
	if err != nil {
		return err
	}
	if actor.Role != models.RoleGlobalAdmin && actor.Role != models.RoleOrgAdmin && !(actor.Role == models.RoleClient && actor.ID == t.CreatedBy) {
		return ErrTicketForbidden
	}
	if s.activity != nil {
		if err = s.activity.RecordInOrg(ctx, actor, &t.OrganizationID, "ticket.deleted", map[string]any{"ticket_id": t.ID, "title": t.Title, "status": t.Status}); err != nil {
			return err
		}
	}
	if err = s.repo.Delete(ctx, t.ID); errors.Is(err, repositories.ErrNotFound) {
		return ErrTicketNotFound
	}
	return err
}

func sameID(a, b *int64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func (s *TicketService) RecordExport(ctx context.Context, actor models.User, format string, filters url.Values, count int) error {
	if s.activity == nil {
		return nil
	}
	orgID := actor.OrganizationID
	if raw := filters.Get("organization_id"); raw != "" && actor.Role == models.RoleGlobalAdmin {
		if id, err := strconv.ParseInt(raw, 10, 64); err == nil {
			orgID = &id
		}
	}
	keys := make([]string, 0, len(filters))
	for key := range filters {
		if key != "filename" && key != "format" && key != "page" && key != "per_page" {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	return s.activity.RecordInOrg(ctx, actor, orgID, "ticket.exported", map[string]any{"format": format, "ticket_count": count, "filter_fields": keys})
}
func (s *TicketService) RecordMonthlyExport(ctx context.Context, actor models.User, month string, count int) error {
	if s.activity == nil {
		return nil
	}
	return s.activity.Record(ctx, actor, "report.monthly_exported", map[string]any{"month": month, "row_count": count, "format": "csv"})
}
func (s *TicketService) Counts(ctx context.Context, actor models.User) (map[models.TicketStatus]int, error) {
	if actor.Role == models.RoleGlobalAdmin {
		return s.repo.CountByStatus(ctx, 0, 0)
	}
	if actor.OrganizationID == nil {
		return nil, ErrTicketForbidden
	}
	orgID := *actor.OrganizationID
	creatorID := int64(0)
	if actor.Role == models.RoleClient {
		creatorID = actor.ID
	} else if actor.Role != models.RoleAgent && actor.Role != models.RoleOrgAdmin {
		return nil, ErrTicketForbidden
	}
	return s.repo.CountByStatus(ctx, orgID, creatorID)
}
