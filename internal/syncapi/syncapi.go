// Package syncapi defines the wire contract shared by the finmgmt sync client
// and server.
package syncapi

import "encoding/json"

const (
	// APIVersion is the sync protocol version.
	APIVersion = 1

	PathStatus   = "/api/v1/status"
	PathChanges  = "/api/v1/changes"
	PathSync     = "/api/v1/sync"
	PathSnapshot = "/api/v1/snapshot"

	HeaderBaseRevision = "X-Finmgmt-Base-Revision"
	HeaderForce        = "X-Finmgmt-Force"
	HeaderDevice       = "X-Finmgmt-Device"
	HeaderRevision     = "X-Finmgmt-Revision"
	HeaderHash         = "X-Finmgmt-Hash"
	HeaderUpdatedAt    = "X-Finmgmt-Updated-At"
)

// Status describes the snapshot currently stored by the server.
type Status struct {
	Revision         int64  `json:"revision"`
	SnapshotRevision int64  `json:"snapshot_revision,omitempty"`
	Hash             string `json:"hash,omitempty"`
	UpdatedAt        string `json:"updated_at,omitempty"`
	Device           string `json:"device,omitempty"`
	ServerTime       string `json:"server_time,omitempty"`
}

// ConflictResponse is returned with HTTP 409 when an upload was based on an
// older server revision and force was not requested.
type ConflictResponse struct {
	Status
	Error string `json:"error"`
}

// ErrorResponse is the standard JSON error body for sync endpoints.
type ErrorResponse struct {
	Error string `json:"error"`
}

// HealthResponse is returned by /healthz.
type HealthResponse struct {
	Status  string `json:"status"`
	Version string `json:"version,omitempty"`
}

// Op is one server-side mutation (made via MCP) recorded so clients can apply
// it on top of their local database before pushing the merged snapshot back.
type Op struct {
	Revision int64           `json:"revision"`
	Kind     string          `json:"kind"`
	Payload  json.RawMessage `json:"payload"`
}

// ChangesResponse is returned by GET /api/v1/changes?since=REV. When Reset is
// true the client is behind a full snapshot replacement (or ahead of the
// server) and must resolve a conflict / pull instead of applying Ops.
type ChangesResponse struct {
	Revision         int64  `json:"revision"`
	SnapshotRevision int64  `json:"snapshot_revision"`
	Reset            bool   `json:"reset"`
	Ops              []Op   `json:"ops,omitempty"`
	Hash             string `json:"hash,omitempty"`
	UpdatedAt        string `json:"updated_at,omitempty"`
	Device           string `json:"device,omitempty"`
}

const (
	OpAddTransaction    = "add_transaction"
	OpEditTransaction   = "edit_transaction"
	OpDeleteTransaction = "delete_transaction"
	OpAddGoal           = "add_goal"
	OpContributeGoal    = "contribute_goal"
)

// AddTransactionOp creates a transaction on clients. Amount is in cents;
// Category is empty for uncategorized.
type AddTransactionOp struct {
	UUID        string   `json:"uuid"`
	Account     string   `json:"account"`
	Category    string   `json:"category,omitempty"`
	Amount      int64    `json:"amount"`
	Direction   string   `json:"direction"`
	Description string   `json:"description,omitempty"`
	Date        string   `json:"date"`
	Notes       string   `json:"notes,omitempty"`
	Tags        []string `json:"tags,omitempty"`
}

// EditTransactionOp carries only the fields changed by an MCP edit. Amount is
// in cents; an empty Category clears the category.
type EditTransactionOp struct {
	UUID        string    `json:"uuid"`
	Amount      *int64    `json:"amount,omitempty"`
	Description *string   `json:"description,omitempty"`
	Account     *string   `json:"account,omitempty"`
	Category    *string   `json:"category,omitempty"`
	Date        *string   `json:"date,omitempty"`
	Direction   *string   `json:"direction,omitempty"`
	Notes       *string   `json:"notes,omitempty"`
	Tags        *[]string `json:"tags,omitempty"`
}

// DeleteTransactionOp deletes a transaction by stable UUID.
type DeleteTransactionOp struct {
	UUID string `json:"uuid"`
}

// AddGoalOp creates a savings goal on clients. Amounts are in cents.
type AddGoalOp struct {
	UUID    string `json:"uuid"`
	Name    string `json:"name"`
	Target  int64  `json:"target"`
	Saved   int64  `json:"saved,omitempty"`
	DueDate string `json:"due_date,omitempty"`
	Notes   string `json:"notes,omitempty"`
}

// ContributeGoalOp adds (or withdraws, when negative) cents from a goal.
type ContributeGoalOp struct {
	UUID   string `json:"uuid"`
	Amount int64  `json:"amount"`
}
