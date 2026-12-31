package core

import (
	"fmt"
	"net/http"
	"time"
)

const ChaseAfter = 24 * time.Hour

type Error struct {
	Status  int    `json:"-"`
	Code    string `json:"error"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Message }

func errf(status int, code, format string, args ...any) *Error {
	return &Error{Status: status, Code: code, Message: fmt.Sprintf(format, args...)}
}

func NotFound(format string, args ...any) *Error {
	return errf(http.StatusNotFound, "not_found", format, args...)
}

func BadRequest(code, format string, args ...any) *Error {
	return errf(http.StatusBadRequest, code, format, args...)
}

func Forbidden(format string, args ...any) *Error {
	return errf(http.StatusForbidden, "forbidden", format, args...)
}

func Conflict(code, format string, args ...any) *Error {
	return errf(http.StatusConflict, code, format, args...)
}

func Unauthorized() *Error {
	return errf(http.StatusUnauthorized, "unauthorized", "未登录")
}

type Member struct {
	Avatar         string    `json:"avatar,omitempty"`
	ID             int64     `json:"id"`
	Kind           string    `json:"kind"`
	Name           string    `json:"name"`
	OwnerID        *int64    `json:"owner_id,omitempty"`
	Owner          string    `json:"owner,omitempty"`
	IsAdmin        bool      `json:"is_admin"`
	DingTalkUserID string    `json:"dingtalk_userid,omitempty"`
	OIDCSub        string    `json:"-"`
	OIDCBound      bool      `json:"oidc_bound,omitempty"`
	Email          string    `json:"email,omitempty"`
	Disabled       bool      `json:"disabled"`
	Deletable      bool      `json:"deletable,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
}

type Actor struct {
	Member
	Subagent string
}

type Token struct {
	ID         int64      `json:"id"`
	MemberID   int64      `json:"member_id"`
	Label      string     `json:"label"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
}

type Project struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Category  string    `json:"category"`
	OwnerID   int64     `json:"owner_id"`
	Owner     string    `json:"owner"`
	Goal      string    `json:"goal"`
	Done      int       `json:"done"`
	Total     int       `json:"total"`
	CreatedAt time.Time `json:"created_at"`
}

type Category struct {
	Name     string `json:"name"`
	Projects int    `json:"projects"`
	Done     int    `json:"done"`
	Total    int    `json:"total"`
}

type Template struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Category  string    `json:"category"`
	Stages    []string  `json:"stages"`
	CreatedAt time.Time `json:"created_at"`
}

type Stage struct {
	Idx          int        `json:"idx"`
	Name         string     `json:"name"`
	AssigneeID   int64      `json:"assignee_id"`
	Assignee     string     `json:"assignee"`
	AssigneeKind string     `json:"assignee_kind"`
	Result       string     `json:"result"`
	EnteredAt    *time.Time `json:"entered_at,omitempty"`
	SpentSeconds int64      `json:"spent_seconds"`
	SentBack     int        `json:"sent_back"`
}

type Criterion struct {
	Idx       int        `json:"idx"`
	Text      string     `json:"text"`
	Checked   bool       `json:"checked"`
	CheckedBy string     `json:"checked_by,omitempty"`
	CheckedAt *time.Time `json:"checked_at,omitempty"`
}

type TaskBrief struct {
	ID        int64  `json:"id"`
	Ref       string `json:"ref"`
	Title     string `json:"title"`
	StageName string `json:"stage_name"`
	Assignee  string `json:"assignee"`
	State     string `json:"state"`
	Returned  bool   `json:"returned,omitempty"`
	Depth     int    `json:"depth,omitempty"`
}

type TaskWait struct {
	ID         int64      `json:"id"`
	TaskID     int64      `json:"task_id,omitempty"`
	OnMemberID *int64     `json:"on_member_id,omitempty"`
	On         string     `json:"on,omitempty"`
	What       string     `json:"what"`
	Blocking   bool       `json:"blocking"`
	ChaseFrom  *time.Time `json:"-"`
	ChaseAt    *time.Time `json:"chase_at,omitempty"`
	AskedByID  int64      `json:"asked_by_id"`
	AskedBy    string     `json:"asked_by,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	ResolvedAt *time.Time `json:"resolved_at,omitempty"`
	ResolvedBy string     `json:"resolved_by,omitempty"`
	Resolution string     `json:"resolution,omitempty"`
}

type Task struct {
	ID               int64       `json:"id"`
	Ref              string      `json:"ref"`
	ProjectID        int64       `json:"project_id"`
	Project          string      `json:"project"`
	Title            string      `json:"title"`
	Description      string      `json:"description"`
	Template         string      `json:"template,omitempty"`
	RequesterID      int64       `json:"requester_id"`
	Requester        string      `json:"requester"`
	Stage            int         `json:"stage"`
	StageName        string      `json:"stage_name"`
	Stages           []Stage     `json:"stages"`
	AssigneeID       int64       `json:"assignee_id"`
	Assignee         string      `json:"assignee"`
	State            string      `json:"state"`
	WaitingOnID      *int64      `json:"waiting_on_id,omitempty"`
	WaitingOn        string      `json:"waiting_on,omitempty"`
	WaitingFor       string      `json:"waiting_for,omitempty"`
	Waits            []TaskWait  `json:"waits,omitempty"`
	Warnings         []string    `json:"warnings,omitempty"`
	ChaseFrom        *time.Time  `json:"-"`
	ChaseAt          *time.Time  `json:"chase_at,omitempty"`
	NextCheckAt      *time.Time  `json:"next_check_at,omitempty"`
	ClaimedAs        string      `json:"claimed_as,omitempty"`
	DueAt            *time.Time  `json:"due_at,omitempty"`
	Result           string      `json:"result"`
	Criteria         []Criterion `json:"criteria"`
	ParentID         *int64      `json:"parent_id,omitempty"`
	ParentRef        string      `json:"parent,omitempty"`
	FromID           *int64      `json:"from_id,omitempty"`
	FromRef          string      `json:"from,omitempty"`
	ChildrenDone     int         `json:"children_done"`
	ChildrenReturned int         `json:"children_returned"`
	ChildrenOpen     int         `json:"-"`
	ChildrenTotal    int         `json:"children_total"`
	DependsOn        []string    `json:"depends_on"`
	Blocked          bool        `json:"blocked"`
	Confidential     bool        `json:"confidential"`
	Progress         *int        `json:"progress,omitempty"`
	LastRecord       *LastRecord `json:"last_record,omitempty"`
	CreatedAt        time.Time   `json:"created_at"`
	UpdatedAt        time.Time   `json:"updated_at"`
	DoneAt           *time.Time  `json:"done_at,omitempty"`
	ReturnedAt       *time.Time  `json:"returned_at,omitempty"`
	CancelledAt      *time.Time  `json:"cancelled_at,omitempty"`
}

type Record struct {
	ID        int64     `json:"id"`
	Subject   string    `json:"subject"`
	SubjectID int64     `json:"subject_id"`
	ActorID   int64     `json:"actor_id"`
	Actor     string    `json:"actor"`
	Subagent  string    `json:"subagent,omitempty"`
	Kind      string    `json:"kind"`
	FromStage *int      `json:"from_stage,omitempty"`
	ToStage   *int      `json:"to_stage,omitempty"`
	Content   string    `json:"content"`
	At        time.Time `json:"at"`
}

type LastRecord struct {
	From string    `json:"from"`
	At   time.Time `json:"at"`
	Body string    `json:"body"`
}

type TaskDetail struct {
	RecordCount int     `json:"record_count,omitempty"`
	ReturnNote  *Record `json:"return_note,omitempty"`
	Task
	Dependents []TaskBrief `json:"dependents"`
	Ancestors  []TaskBrief `json:"ancestors"`
	Children   []TaskBrief `json:"children"`
	From       *TaskBrief  `json:"from_task,omitempty"`
	Discovered []TaskBrief `json:"discovered"`
	Records    []Record    `json:"records"`
}

type ReadyItem struct {
	Task
	Reason string `json:"reason"`
	Action string `json:"action"`
	WaitID *int64 `json:"wait_id,omitempty"`
}

type Notice struct {
	ID           int64     `json:"id"`
	To           Member    `json:"-"`
	Kind         string    `json:"kind"`
	TaskID       int64     `json:"task_id"`
	Ref          string    `json:"ref"`
	Title        string    `json:"title"`
	From         string    `json:"from"`
	Body         string    `json:"body"`
	At           time.Time  `json:"at"`
	ReadAt       *time.Time `json:"read_at,omitempty"`
	Confidential bool       `json:"-"`
}

func (t *Task) Brief() TaskBrief {
	return TaskBrief{ID: t.ID, Ref: t.Ref, Title: t.Title, StageName: t.StageName, Assignee: t.Assignee, State: t.State, Returned: t.ReturnedAt != nil}
}

func (t *Task) Label() string {
	if t.StageName == "" {
		return t.Title
	}
	return t.Title + " · " + t.StageName
}
