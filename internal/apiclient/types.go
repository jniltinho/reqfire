package apiclient

// Mask is how a secret value is shown.
const Mask = "••••"

// Authorization types.
const (
	AuthNone    = "none"
	AuthInherit = "inherit"
	AuthBearer  = "bearer"
	AuthBasic   = "basic"
	AuthAPIKey  = "apikey"
)

// Body types.
const (
	BodyNone      = "none"
	BodyJSON      = "json"
	BodyText      = "text"
	BodyXML       = "xml"
	BodyForm      = "form"
	BodyMultipart = "multipart"
)

// KV is a row of the params, headers or form fields tables.
type KV struct {
	Name     string `json:"name"`
	Value    string `json:"value"`
	Disabled bool   `json:"disabled,omitempty"`
	// Secret marks a header whose value is kept sealed once saved and masked everywhere.
	Secret bool `json:"secret,omitempty"`
	// Stored: the value is the sealed one kept on the server (the browser only knows it exists).
	Stored bool `json:"stored,omitempty"`
	// File fields of a multipart body: the file name, its type and its content (base64, only while being sent).
	File        string `json:"file,omitempty"`
	ContentType string `json:"content_type,omitempty"`
	Data        string `json:"data,omitempty"`
}

// Auth is a request's (or a folder's, a collection's) authorization.
type Auth struct {
	Type     string `json:"type"`
	Token    string `json:"token,omitempty"`
	User     string `json:"user,omitempty"`
	Password string `json:"password,omitempty"`
	Key      string `json:"key,omitempty"` // API key name
	Value    string `json:"value,omitempty"`
	In       string `json:"in,omitempty"` // API key: header | query
	// Stored: the secret part (token, password, API key value) is the sealed one kept on the server.
	Stored bool `json:"stored,omitempty"`
}

// Body of a request.
type Body struct {
	Type   string `json:"type"`
	Raw    string `json:"raw,omitempty"`
	Fields []KV   `json:"fields,omitempty"`
}

// GraphQL is the document of a GraphQL request.
type GraphQL struct {
	Query     string `json:"query"`
	Variables string `json:"variables,omitempty"` // JSON object
	Operation string `json:"operation,omitempty"`
}

// Check is one declarative test of a response.
type Check struct {
	Kind  string `json:"kind"`  // status | header | json | time
	Path  string `json:"path"`  // header name or JSON path
	Op    string `json:"op"`    // status: equals | range; header: exists | equals; json: equals | not_equals | exists | contains; time: below
	Value string `json:"value"` // expected value (status "200" or "200-299", header value, JSON value, milliseconds)
}

// Capture copies part of a response into a variable of the active environment.
type Capture struct {
	Var       string `json:"var"`
	From      string `json:"from"` // json | header
	Path      string `json:"path"`
	NotSecret bool   `json:"not_secret,omitempty"`
}

// Draft is a request as the user typed it (a tab, a saved request, a history entry).
type Draft struct {
	Kind      string    `json:"kind"` // rest | graphql
	Method    string    `json:"method"`
	URL       string    `json:"url"`
	Params    []KV      `json:"params,omitempty"`
	Headers   []KV      `json:"headers,omitempty"`
	Body      Body      `json:"body"`
	Auth      Auth      `json:"auth"`
	GraphQL   *GraphQL  `json:"graphql,omitempty"`
	TimeoutMS int       `json:"timeout_ms,omitempty"`
	Follow    bool      `json:"follow_redirects,omitempty"`
	Checks    []Check   `json:"checks,omitempty"`
	Captures  []Capture `json:"captures,omitempty"`
}

// SecretValue is a sealed value opened for sending, with where it may go.
type SecretValue struct {
	Value string
	Hosts []string
	Label string // how a refusal names it ("variable token", "the collection's bearer token")
}

// Level is a collection or a folder a request inherits from.
type Level struct {
	Name    string
	Auth    Auth
	Headers []KV
	// Secrets are the level's sealed parts by slot ("auth.token", "auth.password", "auth.value", "header.<name>").
	Secrets map[string]SecretValue
}

// Var is an environment variable as resolution sees it.
type Var struct {
	Value  string
	Secret bool
	Hosts  []string
}

// Source is everything a request is prepared from.
type Source struct {
	Draft Draft
	// Saved holds the sealed parts of the saved request (or scenario) the draft comes from, by slot.
	Saved map[string]SecretValue
	// Chain lists the folders, nearest first, then the collection.
	Chain []Level
	// Env is the active environment, Global the global one (nil when none).
	Env, Global map[string]Var
	EnvName     string
	// KeepBuiltins leaves {{uuid}}, {{seq}}… as typed (saving as a scenario, which resolves them per request).
	KeepBuiltins bool
	// Placeholders: the secret values were replaced by placeholders (a snippet), so their host binding does not apply.
	Placeholders bool
}

// Limits of one request.
type Limits struct {
	RequestBytes  int64
	ResponseBytes int64
	MaxTimeoutMS  int
	DefaultMS     int
}

// Slots of sealed parts.
const (
	SlotToken    = "auth.token"
	SlotPassword = "auth.password"
	SlotAPIKey   = "auth.value"
)

// HeaderSlot is the slot of a secret header.
func HeaderSlot(name string) string { return "header." + lower(name) }
