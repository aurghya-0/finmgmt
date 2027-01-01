// Package syncapi defines the wire contract shared by the finmgmt sync client
// and server.
package syncapi

const (
	// APIVersion is the sync protocol version.
	APIVersion = 1

	PathStatus   = "/api/v1/status"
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
	Revision   int64  `json:"revision"`
	Hash       string `json:"hash,omitempty"`
	UpdatedAt  string `json:"updated_at,omitempty"`
	Device     string `json:"device,omitempty"`
	ServerTime string `json:"server_time,omitempty"`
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
