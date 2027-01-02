package task

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

// Status describes the current state of a workflow task.
type Status string

const (
	Pending   Status = "pending"
	Active    Status = "active"
	Completed Status = "completed"
)

// TaskMode identifies the workflow mode of a task.
type TaskMode uint16

const (
	ModeUnspecified TaskMode = 0
	ModeDesign      TaskMode = 1
	ModeSpike       TaskMode = 2
	ModeInvestigate TaskMode = 3
	ModeGuide       TaskMode = 4
	ModeExecute     TaskMode = 5
	ModeRefine      TaskMode = 6
	ModeTest        TaskMode = 7
	ModeDebug       TaskMode = 8
	ModeReview      TaskMode = 9
)

var taskModeNames = map[TaskMode]string{
	ModeUnspecified: "UNSPECIFIED",
	ModeDesign:      "DESIGN",
	ModeSpike:       "SPIKE",
	ModeInvestigate: "INVESTIGATE",
	ModeGuide:       "GUIDE",
	ModeExecute:     "EXECUTE",
	ModeRefine:      "REFINE",
	ModeTest:        "TEST",
	ModeDebug:       "DEBUG",
	ModeReview:      "REVIEW",
}

// legacyModeAliases maps legacy tw-flow mode prefixes that have no catalog
// entry onto the native mode they stand for.
var legacyModeAliases = map[string]TaskMode{
	"PLAN": ModeDesign,
}

// LegacyModeAlias returns the native mode a legacy mode prefix stands for.
func LegacyModeAlias(value string) (TaskMode, bool) {
	mode, ok := legacyModeAliases[strings.ToUpper(strings.TrimSpace(value))]
	return mode, ok
}

// String returns the stable catalog name for a task mode.
func (mode TaskMode) String() string {
	if name, ok := taskModeNames[mode]; ok {
		return name
	}
	return "UNKNOWN"
}

// Valid reports whether mode is part of the built-in task mode catalog.
func (mode TaskMode) Valid() bool {
	_, ok := taskModeNames[mode]
	return ok
}

// TaskModes returns the specified task modes in stable code order.
func TaskModes() []TaskMode {
	modes := make([]TaskMode, 0, len(taskModeNames)-1)
	for mode := ModeUnspecified + 1; mode.Valid(); mode++ {
		modes = append(modes, mode)
	}
	return modes
}

// ParseTaskMode converts a catalog name to its stable task mode code.
func ParseTaskMode(value string) (TaskMode, error) {
	value = strings.ToUpper(strings.TrimSpace(value))
	if value == "" {
		return ModeUnspecified, nil
	}
	for mode, name := range taskModeNames {
		if name == value {
			return mode, nil
		}
	}
	return ModeUnspecified, fmt.Errorf("invalid task mode %q", value)
}

// Annotation is a structured piece of durable workflow context.
type Annotation struct {
	ID        int64  `json:"id"`
	TaskID    string `json:"task_id"`
	Kind      string `json:"kind"`
	Body      string `json:"body"`
	CreatedAt string `json:"created_at"`
}

// ContextEntry associates inherited context with its source task.
type ContextEntry struct {
	TaskID          string
	TaskDescription string
	TaskMode        TaskMode
	Annotation      Annotation
}

var annotationKinds = map[string]string{
	"research":   "RESEARCH",
	"r":          "RESEARCH",
	"decision":   "DECISION",
	"d":          "DECISION",
	"outcome":    "OUTCOME",
	"o":          "OUTCOME",
	"handoff":    "HANDOFF",
	"h":          "HANDOFF",
	"blocked":    "BLOCKED",
	"b":          "BLOCKED",
	"lesson":     "LESSON",
	"l":          "LESSON",
	"question":   "QUESTION",
	"q":          "QUESTION",
	"hypothesis": "HYPOTHESIS",
	"y":          "HYPOTHESIS",
	"ac":         "AC",
	"a":          "AC",
	"note":       "NOTE",
	"n":          "NOTE",
	"link":       "LINK",
}

// AnnotationKind is one canonical annotation kind and the note aliases that
// normalize to it.
type AnnotationKind struct {
	Kind    string
	Aliases []string
}

// AnnotationKinds returns the annotation catalog sorted by kind, with each
// kind's aliases sorted from longest to shortest.
func AnnotationKinds() []AnnotationKind {
	aliases := make(map[string][]string)
	for alias, kind := range annotationKinds {
		aliases[kind] = append(aliases[kind], alias)
	}
	kinds := make([]AnnotationKind, 0, len(aliases))
	for kind, names := range aliases {
		sort.Slice(names, func(i, j int) bool {
			if len(names[i]) != len(names[j]) {
				return len(names[i]) > len(names[j])
			}
			return names[i] < names[j]
		})
		kinds = append(kinds, AnnotationKind{Kind: kind, Aliases: names})
	}
	sort.Slice(kinds, func(i, j int) bool { return kinds[i].Kind < kinds[j].Kind })
	return kinds
}

// NormalizeAnnotationKind converts a semantic note alias to its canonical kind.
func NormalizeAnnotationKind(kind string) (string, bool) {
	canonical, ok := annotationKinds[strings.ToLower(strings.TrimSpace(kind))]
	return canonical, ok
}

const (
	// TitleTargetLength is the lower end of the recommended task title length.
	// It is guidance, not a minimum: a shorter clear title is valid.
	TitleTargetLength = 50
	// TitleWarningLength is the longest title accepted without a warning.
	TitleWarningLength = 79
	// TitleMaxLength is the maximum persisted title length for native writes.
	TitleMaxLength = 120
)

// ValidateTaskTitle validates a required bounded task title.
func ValidateTaskTitle(title string) error {
	if strings.TrimSpace(title) == "" {
		return fmt.Errorf("task title is required")
	}
	length := utf8.RuneCountInString(title)
	if length <= TitleMaxLength {
		return nil
	}
	return fmt.Errorf("task title has %d characters; the maximum is %d\nACTION: Shorten it to %d to %d characters, run the command again, then record the rest with 'jacazul-flow note <task-uuid> decision \"...\"'.",
		length, TitleMaxLength, TitleTargetLength, TitleWarningLength)
}

// TaskTitleWarning returns guidance for a valid title that is longer than
// recommended, or an empty string when the title needs none.
func TaskTitleWarning(title string, shortID string) string {
	length := utf8.RuneCountInString(title)
	if length <= TitleWarningLength || length > TitleMaxLength {
		return ""
	}
	return fmt.Sprintf("WARNING: task title has %d characters; allowed up to %d, but avoid going over %d\nACTION: Aim for %d to %d characters with 'jacazul-flow amend %s description=\"...\"' and record the rest with 'jacazul-flow note %s decision \"...\"'.",
		length, TitleMaxLength, TitleWarningLength, TitleTargetLength, TitleWarningLength, shortID, shortID)
}

// ValidateInitiativeName validates a required bounded initiative name.
func ValidateInitiativeName(name string) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("initiative name is required")
	}
	length := utf8.RuneCountInString(name)
	if length <= TitleMaxLength {
		return nil
	}
	return fmt.Errorf("initiative name has %d characters; the maximum is %d\nACTION: Use a short kebab-case name and record the context with 'jacazul-flow goal <initiative> \"...\"'.",
		length, TitleMaxLength)
}

// InitiativeNameWarning returns guidance for a valid name that is longer than
// recommended, or an empty string when the name needs none.
func InitiativeNameWarning(name string) string {
	length := utf8.RuneCountInString(name)
	if length <= TitleWarningLength || length > TitleMaxLength {
		return ""
	}
	return fmt.Sprintf("WARNING: initiative name has %d characters; allowed up to %d, but avoid going over %d\nACTION: Use a short kebab-case name with 'jacazul-flow rename <old-name> <new-name>' and record the context with 'jacazul-flow goal <initiative> \"...\"'.",
		length, TitleMaxLength, TitleWarningLength)
}

// InitiativeStatus describes the lifecycle of an initiative.
type InitiativeStatus string

const (
	InitiativeActive    InitiativeStatus = "active"
	InitiativeBacklog   InitiativeStatus = "backlog"
	InitiativeCompleted InitiativeStatus = "completed"
)

// Bucket classifies a task without changing its lifecycle.
type Bucket string

const (
	BucketActive  Bucket = "active"
	BucketArchive Bucket = "archive"
	BucketTrash   Bucket = "trash"
)

// Valid reports whether the bucket is part of the native task catalog.
func (bucket Bucket) Valid() bool {
	switch bucket {
	case BucketActive, BucketArchive, BucketTrash:
		return true
	default:
		return false
	}
}

// NormalizeBucket applies the active default and validates explicit values.
func NormalizeBucket(bucket Bucket) (Bucket, error) {
	if bucket == "" {
		return BucketActive, nil
	}
	if !bucket.Valid() {
		return "", fmt.Errorf("invalid task bucket %q", bucket)
	}
	return bucket, nil
}

// MetadataReference is a structured URI or glossary reference attached to
// an initiative or task.
type MetadataReference struct {
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Type        string `json:"type,omitempty"`
	URI         string `json:"uri,omitempty"`
	Position    int    `json:"position,omitempty"`
}

// ContractApproval records one append-only approval of an initiative contract.
type ContractApproval struct {
	Version    string `json:"version"`
	Digest     string `json:"digest"`
	ApprovedAt string `json:"approved_at,omitempty"`
	Actor      string `json:"actor,omitempty"`
}

// ExternalTicket is a structured external tracker reference.
type ExternalTicket struct {
	Provider   string `json:"provider"`
	Repository string `json:"repository,omitempty"`
	ID         string `json:"id"`
	URL        string `json:"url,omitempty"`
	Role       string `json:"role,omitempty"`
}

// InitiativeRelation links an initiative to another workflow initiative.
type InitiativeRelation struct {
	Type         string `json:"type"`
	InitiativeID string `json:"initiative_id,omitempty"`
	Reference    string `json:"reference,omitempty"`
}

// InitiativeMetadata contains durable initiative contract information.
type InitiativeMetadata struct {
	Description        string               `json:"description,omitempty"`
	Goal               string               `json:"goal,omitempty"`
	Scope              []string             `json:"scope,omitempty"`
	AcceptanceCriteria []string             `json:"acceptance_criteria,omitempty"`
	OutOfScope         []string             `json:"out_of_scope,omitempty"`
	Risks              []string             `json:"risks,omitempty"`
	ContractApprovals  []ContractApproval   `json:"contract_approvals,omitempty"`
	ExternalTickets    []ExternalTicket     `json:"external_tickets,omitempty"`
	RejectedPaths      []MetadataReference  `json:"rejected_paths,omitempty"`
	Relations          []InitiativeRelation `json:"relations,omitempty"`
	References         []MetadataReference  `json:"references,omitempty"`
	Fixmes             []string             `json:"fixmes,omitempty"`
}

// TaskMetadata contains durable task contract information separate from its
// execution lifecycle and annotations.
type TaskMetadata struct {
	Description        string              `json:"description,omitempty"`
	ExpectedResult     string              `json:"expected_result,omitempty"`
	AcceptanceCriteria []string            `json:"acceptance_criteria,omitempty"`
	References         []MetadataReference `json:"references,omitempty"`
	Fixmes             []string            `json:"fixmes,omitempty"`
}

// Initiative is a first-class workflow aggregate for a project.
type Initiative struct {
	ID             string
	ProjectID      string
	Name           string
	Status         InitiativeStatus
	ExternalTicket string
	Metadata       InitiativeMetadata `json:"metadata,omitempty"`
}

// CreateInitiativeInput contains the fields required to create or find an initiative.
type CreateInitiativeInput struct {
	ProjectID      string
	Name           string
	ExternalTicket string
	Metadata       InitiativeMetadata
}

// TagFilter selects tasks by stored tag presence.
type TagFilter struct {
	Include []string
	Exclude []string
}

// NormalizeTags returns a stable, duplicate-free tag set.
func NormalizeTags(tags []string) []string {
	seen := make(map[string]struct{}, len(tags))
	normalized := make([]string, 0, len(tags))
	for _, raw := range tags {
		tag := strings.TrimSpace(raw)
		if tag == "" {
			continue
		}
		if _, exists := seen[tag]; exists {
			continue
		}
		seen[tag] = struct{}{}
		normalized = append(normalized, tag)
	}
	sort.Strings(normalized)
	return normalized
}

// Matches reports whether a task tag set satisfies the filter.
func (filter TagFilter) Matches(tags []string) bool {
	present := make(map[string]struct{}, len(tags))
	for _, tag := range tags {
		present[tag] = struct{}{}
	}
	for _, tag := range filter.Include {
		if _, exists := present[tag]; !exists {
			return false
		}
	}
	for _, tag := range filter.Exclude {
		if _, exists := present[tag]; exists {
			return false
		}
	}
	return true
}

// Task is the local workflow representation shared by task backends.
type Task struct {
	ID              string       `json:"id"`
	Position        int64        `json:"position"`
	InitiativeID    string       `json:"initiative_id"`
	Bucket          Bucket       `json:"bucket"`
	InitiativeName  string       `json:"initiative_name"`
	Description     string       `json:"description"`
	Mode            TaskMode     `json:"mode,omitempty"`
	Status          Status       `json:"status"`
	Outcome         string       `json:"outcome,omitempty"`
	ExternalTicket  string       `json:"external_ticket,omitempty"`
	StartedAt       string       `json:"started_at,omitempty"`
	CompletedAt     string       `json:"completed_at,omitempty"`
	Disposition     string       `json:"disposition,omitempty"`
	Tags            []string     `json:"tags,omitempty"`
	CreatedAt       string       `json:"created_at,omitempty"`
	DueAt           string       `json:"due_at,omitempty"`
	Priority        string       `json:"priority,omitempty"`
	Urgency         float64      `json:"urgency,omitempty"`
	UrgencyScore    float64      `json:"urgency_score,omitempty"`
	WaitUntil       string       `json:"wait_until,omitempty"`
	Dependencies    []string     `json:"dependencies,omitempty"`
	AnnotationCount int          `json:"annotation_count,omitempty"`
	Annotations     []Annotation `json:"annotations,omitempty"`
	Metadata        TaskMetadata `json:"metadata,omitempty"`

	// ProjectID and Plan are compatibility fields for the legacy adapter.
	ProjectID string `json:"project_id,omitempty"`
	Plan      string `json:"plan,omitempty"`
}

// FocusState stores the current navigation anchor for one project session.
type FocusState struct {
	ProjectID       string
	SessionID       string
	InitiativeID    string
	FocusedTaskID   string
	TaskStack       []FocusEntry
	PlansOfInterest []string
}

// RoadmapEntry is one strategic ledger phase for a project initiative.
type RoadmapEntry struct {
	ID           string
	ProjectID    string
	InitiativeID string
	Phase        string
	Description  string
	Status       Status
}

// InitiativeSummary contains dashboard counts for one initiative.
type InitiativeSummary struct {
	Initiative Initiative
	Pending    int
	Active     int
	Completed  int
	Blocked    int
}

// SessionInfo describes one persisted project session.
type SessionInfo struct {
	ProjectID      string
	SessionID      string
	Scope          string
	InitiativeID   string
	InitiativeName string
	FocusedTaskID  string
	UpdatedAt      string
	State          string
	PurgedAt       string
	Handoff        string
}

// Session scopes: a session reads either the project's shared global focus
// or its own independent focus, and keeps one handoff per scope.
const (
	ScopeGlobal      = "global"
	ScopeIndependent = "ind"
)

// SessionDumpStatus describes one native session dump lifecycle state.
type SessionDumpStatus string

const (
	SessionDumpDraft   SessionDumpStatus = "draft"
	SessionDumpPending SessionDumpStatus = "pending"
	SessionDumpRead    SessionDumpStatus = "read"
)

// SessionDump stores dump metadata and its compressed native payload.
type SessionDump struct {
	ID              string
	ProjectID       string
	SessionID       string
	Scope           string
	Sequence        int64
	Status          SessionDumpStatus
	CreatedAt       string
	DeliveredAt     string
	AcknowledgedAt  string
	FocusSummary    string
	ContentEncoding string
	Content         []byte
	ContentSize     int64
	ContentSHA256   string
	UpdatedAt       string
}

// FocusEntry records one task in the focus stack.
type FocusEntry struct {
	TaskID       string `json:"task_id"`
	InitiativeID string `json:"initiative_id"`
}

// CreateTaskInput contains the fields required to create a workflow task.
type CreateTaskInput struct {
	InitiativeID string
	Bucket       Bucket
	Description  string
	Mode         TaskMode
	DueAt        string
	Priority     string
	Urgency      float64
	WaitUntil    string
	Dependencies []string
	Tags         []string
	Metadata     TaskMetadata

	// ProjectID and Plan are compatibility fields for the legacy adapter.
	ProjectID string
	Plan      string
}

// TaskMetadataUpdate contains optional task fields and tag changes that may be
// amended together.
type TaskMetadataUpdate struct {
	Description    *string
	ExternalTicket *string
	AddTags        []string
	RemoveTags     []string
}
