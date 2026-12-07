// Package model holds the tables of the application database.
package model

import "time"

// Roles.
const (
	RoleAdmin    = "admin"
	RoleOperator = "operator"
	RoleViewer   = "viewer"
)

// Run statuses.
const (
	StatusQueued      = "queued"
	StatusRunning     = "running"
	StatusDone        = "done"
	StatusFailed      = "failed"
	StatusAborted     = "aborted"
	StatusCancelled   = "cancelled"
	StatusInterrupted = "interrupted"
)

// Verdicts.
const (
	VerdictPassed       = "passed"
	VerdictFailed       = "failed"
	VerdictNotEvaluated = "not evaluated"
)

// User is a console account.
type User struct {
	ID       uint   `gorm:"primaryKey" json:"id"`
	Username string `gorm:"uniqueIndex;not null" json:"username"`
	FullName string `json:"full_name"`
	Role     string `gorm:"not null" json:"role"`
	Lang     string `json:"lang"`
	// Theme is the look the user picked for the console, as the page writes it ("navy", "navy:flat"). It is kept on
	// the account because the desktop window has no browser storage that outlives it.
	Theme        string     `json:"theme"`
	Enabled      bool       `gorm:"not null" json:"enabled"`
	PasswordHash string     `json:"-"`
	CreatedAt    time.Time  `json:"created_at"`
	LastLoginAt  *time.Time `json:"last_login_at"`
}

// Session is a signed-in browser; TokenHash is the SHA-256 of the cookie value.
type Session struct {
	TokenHash string `gorm:"primaryKey"`
	UserID    uint   `gorm:"index"`
	ExpiresAt time.Time
	CreatedAt time.Time
}

// APIToken is a personal bearer token; only its SHA-256 is kept.
type APIToken struct {
	ID         uint       `gorm:"primaryKey" json:"id"`
	UserID     uint       `gorm:"index" json:"user_id"`
	Username   string     `json:"username"`
	Name       string     `gorm:"not null" json:"name"`
	Hash       string     `gorm:"uniqueIndex" json:"-"`
	Prefix     string     `json:"prefix"`
	ExpiresAt  *time.Time `json:"expires_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
	Revoked    bool       `json:"revoked"`
	CreatedAt  time.Time  `json:"created_at"`
}

// Scenario is a saved request. Everything sensitive (cookies, token, secret headers and the bodies, which hold
// personal data) is sealed in Secret; the plain columns only name them.
type Scenario struct {
	ID          uint   `gorm:"primaryKey" json:"id"`
	Name        string `gorm:"uniqueIndex;not null" json:"name"`
	Type        string `gorm:"index" json:"type"`
	Description string `json:"description"`
	Method      string `gorm:"not null" json:"method"`
	URL         string `gorm:"not null" json:"url"`
	// Headers is the JSON list of non-secret headers [{"name","value"}].
	Headers string `json:"-"`
	// Meta is the JSON of the names of the sealed parts (cookie names, secret header names, variant names…).
	Meta            string    `json:"-"`
	Secret          []byte    `json:"-"`
	AuthType        string    `json:"auth_type"` // none | bearer | basic | cookie
	AuthUser        string    `json:"auth_user"`
	VariantMode     string    `json:"variant_mode"` // rotate | random
	Expect          string    `json:"expect"`       // "2xx" or "200,201"
	BodyContains    string    `json:"body_contains"`
	Assertions      string    `json:"-"` // JSON list
	Outcomes        string    `json:"-"` // JSON list of paths
	TimeoutMS       int       `json:"timeout_ms"`
	FollowRedirects bool      `json:"follow_redirects"`
	Correlate       string    `json:"correlate"`
	LogConnection   string    `json:"log_connection"`
	LogQuery        string    `json:"log_query"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// Plan is a JSON test plan.
type Plan struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Name        string    `gorm:"uniqueIndex;not null" json:"name"`
	Description string    `json:"description"`
	Version     int       `json:"version"`
	Document    string    `json:"document"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Run is one load test, whatever started it.
type Run struct {
	ID        uint   `gorm:"primaryKey" json:"id"`
	Group     string `gorm:"column:batch;index" json:"group"` // plan execution id
	PlanName  string `gorm:"index:run_last,priority:1" json:"plan_name"`
	EntryName string `gorm:"index:run_last,priority:2" json:"entry_name"`
	Label     string `json:"label"`
	Notes     string `json:"notes"`
	Origin    string `json:"origin"` // web | api | cli
	StartedBy string `json:"started_by"`
	Status    string `gorm:"index" json:"status"`
	Reason    string `json:"reason"`
	Mode      string `json:"mode"`
	// Types is a comma list of the request types the run sent (for the history filter).
	Types string `gorm:"index" json:"types"`
	// Config is the snapshot of the settings and scenarios (no secret); Secret the sealed resolved requests.
	Config          string     `json:"-"`
	Secret          []byte     `json:"-"`
	CancelRequested bool       `json:"cancel_requested"`
	Verdict         string     `json:"verdict"`
	Checks          string     `json:"-"`
	Warnings        string     `json:"-"`
	Requests        int64      `json:"requests"`
	Errors          int64      `json:"errors"`
	P95US           int64      `json:"p95_us"`
	RPS             float64    `json:"rps"`
	LogConnection   string     `json:"log_connection"`
	LogsStatus      string     `json:"logs_status"`
	CreatedAt       time.Time  `json:"created_at"`
	StartedAt       *time.Time `json:"started_at"`
	EndedAt         *time.Time `gorm:"index:run_last,priority:3" json:"ended_at"`
}

// RunLevel is the summary of one level of a run, for one scenario or (Scenario "") all of them.
type RunLevel struct {
	ID       uint   `gorm:"primaryKey" json:"-"`
	RunID    uint   `gorm:"index" json:"-"`
	Level    int    `json:"level"` // index in the run
	Agents   int    `json:"agents"`
	Scenario string `json:"scenario"`
	Type     string `json:"type"`
	// Stats is the JSON of engine.Stats.
	Stats string `json:"-"`
}

// RunSecond is one second of a run for one scenario or all of them: the live series and the charts.
type RunSecond struct {
	ID       uint    `gorm:"primaryKey" json:"-"`
	RunID    uint    `gorm:"index:run_second" json:"-"`
	Second   int     `gorm:"index:run_second" json:"s"`
	Level    int     `json:"l"`
	Agents   int     `json:"a"`
	Scenario string  `json:"sc"`
	Count    int64   `json:"n"`
	Errors   int64   `json:"e"`
	P50      int64   `json:"p50"`
	P90      int64   `json:"p90"`
	P95      int64   `json:"p95"`
	P99      int64   `json:"p99"`
	Min      int64   `json:"min"`
	Max      int64   `json:"max"`
	Mean     int64   `json:"mean"`
	Jitter   int64   `json:"j"`
	TTFB     int64   `json:"ttfb"`
	Lag      int64   `json:"lag"` // generator scheduling delay, µs
	CPU      float64 `json:"cpu"`
	Dropped  int64   `json:"dr"` // rate mode: requests not sent this second
}

// Sample is one measured request (times in µs, At in ms since the run started).
type Sample struct {
	ID       uint   `gorm:"primaryKey" json:"-"`
	RunID    uint   `gorm:"index:run_seq" json:"-"`
	Seq      int64  `gorm:"index:run_seq" json:"seq"`
	At       int64  `json:"at"`
	Level    int    `json:"level"`
	Agents   int    `json:"agents"`
	Scenario string `json:"scenario"`
	Agent    int    `json:"agent"`
	Variant  string `json:"variant"`
	Status   int    `json:"status"`
	ErrClass string `json:"err"`
	Detail   string `json:"detail"`
	DNS      int64  `json:"dns"`
	Connect  int64  `json:"connect"`
	TLS      int64  `json:"tls"`
	TTFB     int64  `json:"ttfb"`
	Total    int64  `json:"total"`
	Bytes    int64  `json:"bytes"`
	Warmup   bool   `json:"warmup"`
	Corr     string `gorm:"index" json:"corr"`
}

// LogConnection is a Kibana or OpenSearch Dashboards console.
type LogConnection struct {
	ID            uint       `gorm:"primaryKey" json:"id"`
	Name          string     `gorm:"uniqueIndex;not null" json:"name"`
	Kind          string     `json:"kind"` // opensearch | kibana
	BaseURL       string     `json:"base_url"`
	AuthType      string     `json:"auth_type"` // cookie | login | basic | bearer | apikey | none
	Username      string     `json:"username"`
	Secret        []byte     `json:"-"` // password, token, api key or cookie header
	Session       []byte     `json:"-"` // cookie obtained by a login
	SecretInfo    string     `json:"secret_info"`
	Index         string     `json:"index"`
	TimeField     string     `json:"time_field"`
	LevelField    string     `json:"level_field"`
	MessageField  string     `json:"message_field"`
	ServiceField  string     `json:"service_field"`
	DurationField string     `json:"duration_field"`
	DurationUnit  string     `json:"duration_unit"` // s | ms
	IDField       string     `json:"id_field"`
	BaseQuery     string     `json:"base_query"`
	MarginSec     int        `json:"margin_sec"`
	Enabled       bool       `json:"enabled"`
	State         string     `json:"state"` // ok | auth-expired | error | untested
	StateDetail   string     `json:"state_detail"`
	CheckedAt     *time.Time `json:"checked_at"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

// RunLogs is what the log console returned for a run's window (JSON of logs.Result).
type RunLogs struct {
	RunID      uint      `gorm:"primaryKey" json:"run_id"`
	Connection string    `json:"connection"`
	Status     string    `json:"status"`
	Detail     string    `json:"detail"`
	Data       string    `json:"-"`
	FetchedAt  time.Time `json:"fetched_at"`
}

// Target is a host the tool may send load to.
type Target struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	Host         string    `gorm:"uniqueIndex;not null" json:"host"`
	Note         string    `json:"note"`
	AuthorizedBy string    `json:"authorized_by"`
	CreatedAt    time.Time `json:"created_at"`
}

// Setting is one key of the Settings page; Secret is sealed.
type Setting struct {
	Key    string `gorm:"primaryKey"`
	Value  string
	Secret []byte
}

// Event is an audit entry (kind "audit") or something the system did (kind "system").
type Event struct {
	ID       uint      `gorm:"primaryKey" json:"id"`
	At       time.Time `gorm:"index" json:"at"`
	Kind     string    `gorm:"index" json:"kind"`
	Level    string    `json:"level"`
	Username string    `json:"username"`
	Role     string    `json:"role"`
	IP       string    `json:"ip"`
	Action   string    `json:"action"`
	Target   string    `json:"target"`
	Result   string    `json:"result"`
	Detail   string    `json:"detail"`
}

// All lists the tables for migration.
func All() []any {
	return []any{&User{}, &Session{}, &APIToken{}, &Scenario{}, &Plan{}, &Run{}, &RunLevel{}, &RunSecond{}, &Sample{},
		&LogConnection{}, &RunLogs{}, &Target{}, &Setting{}, &Event{},
		&ClientItem{}, &ClientEnvironment{}, &ClientVariable{}, &ClientHistory{}, &ClientCookieSession{}}
}

// Sealed lists the tables that keep values sealed with the secret key in a "secret" column: the key may only be
// created while none of them holds one.
func Sealed() []any {
	return []any{&Scenario{}, &LogConnection{}, &Run{}, &ClientItem{}, &ClientVariable{}, &ClientCookieSession{}}
}

// API client item kinds.
const (
	ItemCollection = "collection"
	ItemFolder     = "folder"
	ItemREST       = "rest"
	ItemGraphQL    = "graphql"
)

// ClientItem is a node of the API client's shared collections: a collection (no parent), a folder or a saved
// request. Data is the JSON of its non-secret parts; the sealed parts (tokens, passwords, secret headers) are in
// Secret and Meta names them with the hosts each may be sent to.
type ClientItem struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	CollectionID uint      `gorm:"index" json:"collection_id"`
	ParentID     *uint     `gorm:"index" json:"parent_id"`
	Kind         string    `gorm:"not null" json:"kind"`
	Name         string    `gorm:"not null" json:"name"`
	Description  string    `json:"description"`
	Position     int       `json:"position"`
	Data         string    `json:"-"`
	Meta         string    `json:"-"`
	Secret       []byte    `json:"-"`
	UpdatedBy    string    `json:"updated_by"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// ClientEnvironment is a named set of API client variables; exactly one is Global.
type ClientEnvironment struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Name      string    `gorm:"uniqueIndex;not null" json:"name"`
	Global    bool      `json:"global"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ClientVariable is one variable of an environment. A secret one keeps its value only in Secret; Hosts is the JSON
// list of the hosts it may be sent to.
type ClientVariable struct {
	ID            uint      `gorm:"primaryKey" json:"id"`
	EnvironmentID uint      `gorm:"uniqueIndex:idx_env_var;not null" json:"environment_id"`
	Name          string    `gorm:"uniqueIndex:idx_env_var;not null" json:"name"`
	Value         string    `json:"-"`
	IsSecret      bool      `json:"secret"`
	Secret        []byte    `json:"-"`
	Hosts         string    `json:"-"`
	Description   string    `json:"description"`
	Position      int       `json:"position"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// ClientHistory is one request (or realtime session) a user sent from the API client: the request as typed with
// sensitive values masked, and what came back without the body.
type ClientHistory struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	Owner      string    `gorm:"index:idx_hist_owner;not null" json:"-"`
	Kind       string    `json:"kind"` // rest | graphql | websocket | sse
	Method     string    `json:"method"`
	URL        string    `json:"url"`
	Data       string    `json:"-"` // JSON of the masked request
	Status     int       `json:"status"`
	Bytes      int64     `json:"bytes"`
	DurationMS float64   `json:"duration_ms"`
	Error      string    `json:"error"`
	Sent       int       `json:"sent"`
	Received   int       `json:"received"`
	Ended      string    `json:"ended"`
	CreatedAt  time.Time `gorm:"index:idx_hist_owner" json:"created_at"`
}

// ClientCookieSession is the sealed cookie jar of one API client tab (or a CLI --session).
type ClientCookieSession struct {
	ID       string    `gorm:"primaryKey"`
	Owner    string    `gorm:"index;not null"`
	Secret   []byte    `json:"-"`
	LastUsed time.Time `gorm:"index"`
}
