package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
)

type AgentAccess struct {
	Areas []struct {
		Key     string `json:"key"`
		Enabled bool   `json:"enabled"`
	} `json:"areas"`
}

type AgentAccessInput struct {
	Enabled bool `json:"enabled"`
}

type AgentChannelAccess struct {
	AnswersWithOwnerAccess bool `json:"answersWithOwnerAccess"`
}

type AgentComputer struct {
	ComputeChannelID string  `json:"computeChannelId"`
	ChannelID        string  `json:"channelId"`
	Name             string  `json:"name"`
	Mode             string  `json:"mode"`
	Online           bool    `json:"online"`
	LinkStatus       string  `json:"linkStatus"`
	LastSeenAt       string  `json:"lastSeenAt,omitempty"`
	About            *string `json:"about,omitempty"`
	Places           struct {
		UsedSlots      int `json:"usedSlots"`
		MaxAgents      int `json:"maxAgents"`
		AvailableSlots int `json:"availableSlots"`
	} `json:"places"`
}

type AgentComputers struct {
	Computers []AgentComputer `json:"computers"`
}

type AgentComputerInput struct {
	Acknowledge bool `json:"acknowledge"`
}

type AgentComputerMembership struct {
	ComputeChannelID string `json:"computeChannelId"`
	Joined           bool   `json:"joined"`
}

type AgentHours struct {
	InstallID    string   `json:"installId"`
	Status       string   `json:"status"`
	CalendarID   *string  `json:"calendarId"`
	CalendarName *string  `json:"calendarName"`
	Timezone     *string  `json:"timezone"`
	Summary      *string  `json:"summary"`
	DaysOff      []string `json:"daysOff"`
	OffUntil     *string  `json:"offUntil"`
	ShiftState   *string  `json:"shiftState"`
	ClosesAt     *string  `json:"closesAt"`
	NextWindowAt *string  `json:"nextWindowAt"`
	HolidayName  *string  `json:"holidayName"`
}

type AgentHoursInput struct {
	CalendarID string `json:"calendarId,omitempty"`
	Hours      *struct {
		Timezone string `json:"timezone"`
		Days     []int  `json:"days"`
		Start    string `json:"start"`
		End      string `json:"end"`
	} `json:"hours,omitempty"`
}

type AgentDaysOffInput struct {
	Add    []string `json:"add,omitempty"`
	Remove []string `json:"remove,omitempty"`
}

type AgentConnectionInput struct {
	Allowed bool `json:"allowed"`
}

type AgentConnection struct {
	ConnectionID string `json:"connectionId"`
	Allowed      bool   `json:"allowed"`
}

// Nullable routine fields use RawMessage to distinguish a PATCH clearing a
// value (null) from one leaving it unchanged (absent).
type AgentScheduleFields struct {
	TimeOfDay       json.RawMessage `json:"timeOfDay,omitempty"`
	Timezone        json.RawMessage `json:"timezone,omitempty"`
	DayOfWeek       json.RawMessage `json:"dayOfWeek,omitempty"`
	IntervalMinutes json.RawMessage `json:"intervalMinutes,omitempty"`
	RRule           json.RawMessage `json:"rrule,omitempty"`
}

type AgentRoutineOptions struct {
	Trigger *struct {
		Kind      string             `json:"kind"`
		EventType json.RawMessage    `json:"eventType,omitempty"`
		Filters   *map[string]string `json:"filters,omitempty"`
		RunAt     json.RawMessage    `json:"runAt,omitempty"`
		Timezone  json.RawMessage    `json:"timezone,omitempty"`
	} `json:"trigger,omitempty"`
	Policy *struct {
		Overlap                  string          `json:"overlap,omitempty"`
		QuietHours               json.RawMessage `json:"quietHours,omitempty"`
		SpendCapPerRunMilliCents json.RawMessage `json:"spendCapPerRunMilliCents,omitempty"`
		Retry                    *struct {
			MaxAttempts    *int `json:"maxAttempts,omitempty"`
			BackoffSeconds *int `json:"backoffSeconds,omitempty"`
		} `json:"retry,omitempty"`
		NotifyOwnerOnFailure *bool           `json:"notifyOwnerOnFailure,omitempty"`
		OutsideHours         json.RawMessage `json:"outsideHours,omitempty"`
		HoursCalendarID      json.RawMessage `json:"hoursCalendarId,omitempty"`
	} `json:"policy,omitempty"`
	Delivery *struct {
		Kind      string          `json:"kind"`
		ChannelID json.RawMessage `json:"channelId,omitempty"`
	} `json:"delivery,omitempty"`
	Watch json.RawMessage `json:"watch,omitempty"`
	Work  *struct {
		List *struct {
			BoardID string `json:"boardId,omitempty"`
			TableID string `json:"tableId,omitempty"`
			ViewID  string `json:"viewId,omitempty"`
			Queue   *struct {
				Column string   `json:"column"`
				Values []string `json:"values"`
			} `json:"queue,omitempty"`
		} `json:"list,omitempty"`
		PerRun   int             `json:"perRun,omitempty"`
		PerDay   int             `json:"perDay,omitempty"`
		Outreach json.RawMessage `json:"outreach,omitempty"`
	} `json:"work,omitempty"`
	ChaseOwnerColumnIDs json.RawMessage `json:"chaseOwnerColumnIds,omitempty"`
}

type AgentRoutineCreateInput struct {
	Name         string `json:"name"`
	Goal         string `json:"goal"`
	ScheduleKind string `json:"scheduleKind"`
	AgentScheduleFields
	AgentRoutineOptions
	DeliverToChannelID json.RawMessage `json:"deliverToChannelId,omitempty"`
	RunAt              json.RawMessage `json:"runAt,omitempty"`
}

type AgentRoutineInput struct {
	Name         string `json:"name,omitempty"`
	Goal         string `json:"goal,omitempty"`
	ScheduleKind string `json:"scheduleKind,omitempty"`
	AgentScheduleFields
	AgentRoutineOptions
	DeliverToChannelID json.RawMessage `json:"deliverToChannelId,omitempty"`
	RunAt              json.RawMessage `json:"runAt,omitempty"`
	Status             string          `json:"status,omitempty"`
	ResumeAt           json.RawMessage `json:"resumeAt,omitempty"`
}

type AgentRoutine struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Goal     string `json:"goal"`
	Status   string `json:"status"`
	Schedule struct {
		Kind string `json:"kind"`
		AgentScheduleFields
	} `json:"schedule"`
	AgentRoutineOptions
	NextRunAt            *string `json:"nextRunAt"`
	ResumeAt             *string `json:"resumeAt"`
	PausedReason         *string `json:"pausedReason"`
	BrowserConsentNeeded bool    `json:"browserConsentNeeded"`
}

type AgentRoutines struct {
	Routines []AgentRoutine `json:"routines"`
}

type AgentRoutineRun struct {
	Status    string `json:"status"`
	RunID     string `json:"runId"`
	InstallID string `json:"installId"`
}

type AgentRoutineDeleted struct {
	Success bool `json:"success"`
}

func (c *Client) AgentAccess(ctx context.Context, id string) (*AgentAccess, error) {
	var out AgentAccess
	err := c.do(ctx, http.MethodGet, agentPath(id)+"/access", nil, &out)
	return &out, err
}

func (c *Client) SetAgentAccess(ctx context.Context, id, area string, input AgentAccessInput) (*AgentAccess, error) {
	var out AgentAccess
	err := c.do(ctx, http.MethodPut, agentPath(id)+"/access/"+url.PathEscape(area), input, &out)
	return &out, err
}

func (c *Client) SetAgentChannelAccess(ctx context.Context, id, channelID string, input AgentChannelAccess) (*AgentChannelAccess, error) {
	var out AgentChannelAccess
	err := c.do(ctx, http.MethodPut, agentPath(id)+"/channels/"+url.PathEscape(channelID)+"/access", input, &out)
	return &out, err
}

func (c *Client) AgentComputers(ctx context.Context, id string) (*AgentComputers, error) {
	var out AgentComputers
	err := c.do(ctx, http.MethodGet, agentPath(id)+"/computers", nil, &out)
	return &out, err
}

func (c *Client) AgentAvailableComputers(ctx context.Context, id string) (*AgentComputers, error) {
	var out AgentComputers
	err := c.do(ctx, http.MethodGet, agentPath(id)+"/computers/available", nil, &out)
	return &out, err
}

func (c *Client) AddAgentComputer(ctx context.Context, id, computerID string, input AgentComputerInput) (*AgentComputerMembership, error) {
	var out AgentComputerMembership
	err := c.do(ctx, http.MethodPut, agentPath(id)+"/computers/"+url.PathEscape(computerID), input, &out)
	return &out, err
}

func (c *Client) RemoveAgentComputer(ctx context.Context, id, computerID string) (*AgentComputerMembership, error) {
	var out AgentComputerMembership
	err := c.do(ctx, http.MethodDelete, agentPath(id)+"/computers/"+url.PathEscape(computerID), nil, &out)
	return &out, err
}

func (c *Client) AgentHours(ctx context.Context, id string) (*AgentHours, error) {
	var out AgentHours
	err := c.do(ctx, http.MethodGet, agentPath(id)+"/working-hours", nil, &out)
	return &out, err
}

func (c *Client) SetAgentHours(ctx context.Context, id string, input AgentHoursInput) (*AgentHours, error) {
	var out AgentHours
	err := c.do(ctx, http.MethodPut, agentPath(id)+"/working-hours", input, &out)
	return &out, err
}

func (c *Client) ClearAgentHours(ctx context.Context, id string) (*AgentHours, error) {
	var out AgentHours
	err := c.do(ctx, http.MethodDelete, agentPath(id)+"/working-hours", nil, &out)
	return &out, err
}

func (c *Client) SetAgentDaysOff(ctx context.Context, id string, input AgentDaysOffInput) (*AgentHours, error) {
	var out AgentHours
	err := c.do(ctx, http.MethodPut, agentPath(id)+"/working-hours/days-off", input, &out)
	return &out, err
}

func (c *Client) SetAgentConnection(ctx context.Context, id, connectionID string, input AgentConnectionInput) (*AgentConnection, error) {
	var out AgentConnection
	err := c.do(ctx, http.MethodPut, agentPath(id)+"/apps/workspace-connections/"+url.PathEscape(connectionID), input, &out)
	return &out, err
}

func (c *Client) AgentRoutines(ctx context.Context, id string) (*AgentRoutines, error) {
	var out AgentRoutines
	err := c.do(ctx, http.MethodGet, agentPath(id)+"/routines", nil, &out)
	return &out, err
}

func (c *Client) CreateAgentRoutine(ctx context.Context, id string, input AgentRoutineCreateInput) (*AgentRoutine, error) {
	var out AgentRoutine
	err := c.do(ctx, http.MethodPost, agentPath(id)+"/routines", input, &out)
	return &out, err
}

func (c *Client) UpdateAgentRoutine(ctx context.Context, id, routineID string, input AgentRoutineInput) (*AgentRoutine, error) {
	var out AgentRoutine
	err := c.do(ctx, http.MethodPatch, agentPath(id)+"/routines/"+url.PathEscape(routineID), input, &out)
	return &out, err
}

func (c *Client) RunAgentRoutine(ctx context.Context, id, routineID string) (*AgentRoutineRun, error) {
	var out AgentRoutineRun
	err := c.do(ctx, http.MethodPost, agentPath(id)+"/routines/"+url.PathEscape(routineID)+"/run", nil, &out)
	return &out, err
}

func (c *Client) PauseAgentRoutine(ctx context.Context, id, routineID string) (*AgentRoutine, error) {
	var out AgentRoutine
	err := c.do(ctx, http.MethodPost, agentPath(id)+"/routines/"+url.PathEscape(routineID)+"/pause", nil, &out)
	return &out, err
}

func (c *Client) ResumeAgentRoutine(ctx context.Context, id, routineID string) (*AgentRoutine, error) {
	var out AgentRoutine
	err := c.do(ctx, http.MethodPost, agentPath(id)+"/routines/"+url.PathEscape(routineID)+"/resume", nil, &out)
	return &out, err
}

func (c *Client) DeleteAgentRoutine(ctx context.Context, id, routineID string) (*AgentRoutineDeleted, error) {
	var out AgentRoutineDeleted
	err := c.do(ctx, http.MethodDelete, agentPath(id)+"/routines/"+url.PathEscape(routineID), nil, &out)
	return &out, err
}
