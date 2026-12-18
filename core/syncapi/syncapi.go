// Package syncapi defines the wire format of the /api/v1 sync protocol
// (section 8). The server (server/api) and the client engine (core/sync)
// both use these types, so the two sides cannot drift apart.
package syncapi

import (
	"encoding/json"
	"time"

	"life/core/model"
)

// Protocol versioning: every request carries ProtocolHeader; the server
// answers 426 Upgrade Required to a version outside [MinProtocol, Protocol].
const (
	ProtocolHeader = "Life-Protocol"
	Protocol       = 1
	MinProtocol    = 1
)

// Request limits.
const (
	MaxPushOps       = 200 // operations per push request
	DefaultPullLimit = 500
	MaxPullLimit     = 1000
)

// Paths, relative to the server URL.
const (
	PathHealth   = "/api/v1/health"
	PathPair     = "/api/v1/devices/pair"
	PathPull     = "/api/v1/sync/pull"
	PathPush     = "/api/v1/sync/push"
	PathSnapshot = "/api/v1/sync/snapshot"
	PathBlobs    = "/api/v1/blobs/" // + lower-case hex SHA-256: PUT, GET, HEAD
	PathSelf     = "/api/v1/devices/self"

	// Feeds the server reads (decision 0116): GET their state; POST
	// PathFeedsRefresh to read one or all of them now.
	PathFeeds        = "/api/v1/feeds"
	PathFeedsRefresh = "/api/v1/feeds/refresh"

	// Admin devices only (decision 0070); 403 for the others.
	PathAdminDevices = "/api/v1/admin/devices"    // GET: list; + "/{id}/revoke" POST, + "/{id}/admin" PUT
	PathPairCodes    = "/api/v1/admin/pair-codes" // POST: a one-time pairing code (decision 0071)
	// PathAdminBackups (decision 0073): GET the settings and backups, POST
	// back up now; + "/settings" PUT; + "/{name}/download" GET (a tar);
	// + "/{name}/restore" POST (202: the restore runs on).
	PathAdminBackups = "/api/v1/admin/backups"
)

// Health is the answer to GET /api/v1/health. It needs no token.
type Health struct {
	Version     string `json:"version"`
	Epoch       string `json:"epoch"`
	ProtocolMin int    `json:"protocol_min"`
	ProtocolMax int    `json:"protocol_max"`
}

// PairRequest exchanges a one-time code from `lifed pair` for a device token.
type PairRequest struct {
	Code string `json:"code"`
	Name string `json:"name"` // device name, shown by `lifed devices list`
}

// PairResponse carries the new device's token. The server keeps only its hash.
type PairResponse struct {
	DeviceID string `json:"device_id"`
	Token    string `json:"token"`
	Epoch    string `json:"epoch"`
	Admin    bool   `json:"admin,omitempty"` // the device may use /api/v1/admin (decision 0070)
}

// Device is a paired device or DAV app password, as GET /api/v1/devices/self
// and the admin API return it.
type Device struct {
	ID         string           `json:"id"`
	Name       string           `json:"name"`
	Scope      string           `json:"scope"` // app | dav
	Created    model.Timestamp  `json:"created"`
	LastSeen   *model.Timestamp `json:"last_seen,omitempty"`
	LastCursor int64            `json:"last_cursor"`
	Revoked    bool             `json:"revoked"`
	Admin      bool             `json:"admin"`
	Self       bool             `json:"self,omitempty"` // the device asking
}

// PairCodeRequest asks an admin device for a pairing code, as `lifed pair`.
type PairCodeRequest struct {
	Admin bool `json:"admin,omitempty"` // the device it pairs becomes an admin
}

// PairCodeResponse is the new code, shown once.
type PairCodeResponse struct {
	Code    string          `json:"code"`
	Expires model.Timestamp `json:"expires"`
	Admin   bool            `json:"admin,omitempty"`
}

// BackupSettings say where and when the server backs itself up (decision
// 0072). Dir, At and KeepDays can be changed; the rest is read only.
type BackupSettings struct {
	Dir        string `json:"dir"`       // absolute path on the server; default <data_dir>/backups
	At         string `json:"at"`        // daily time HH:MM in the server's time zone; "" = no schedule
	KeepDays   int    `json:"keep_days"` // backups older than this are removed (never the newest)
	DefaultDir string `json:"default_dir"`
	Last       string `json:"last,omitempty"`       // name of the last backup made
	LastError  string `json:"last_error,omitempty"` // why the last scheduled backup failed
	// A client's copy on a network share (decision 0075): the share's name
	// and a folder in it; "" = no copy.
	Share     string `json:"share,omitempty"`
	SharePath string `json:"share_path,omitempty"`
}

// BackupInfo describes one backup: its manifest.json (decisions 0072, 0074).
type BackupInfo struct {
	Name        string    `json:"name"` // its folder: 20261213T030000Z
	Created     time.Time `json:"created"`
	Version     string    `json:"version"` // lifed's version
	Epoch       string    `json:"epoch"`
	DBBytes     int64     `json:"db_bytes"`
	Blobs       int       `json:"blobs"`      // attachment files it names
	BlobBytes   int64     `json:"blob_bytes"` // their size
	MissingBlob int       `json:"missing_blobs,omitempty"`
	Config      bool      `json:"config"` // the configuration file is in it (lifed.toml, config.toml)
	Schedule    bool      `json:"scheduled,omitempty"`
	Device      string    `json:"device,omitempty"` // a client backup: the device's name (decision 0074)
}

// Backups is the answer to GET /api/v1/admin/backups.
type Backups struct {
	Settings BackupSettings `json:"settings"`
	Backups  []BackupInfo   `json:"backups"`           // newest first
	Restore  *RestoreStatus `json:"restore,omitempty"` // the last restore since the server started
}

// RestoreStatus is how the last restore went (decision 0073). While it
// swaps the database in, the server answers every request with 503.
type RestoreStatus struct {
	Name     string     `json:"name"`
	State    string     `json:"state"` // RestoreRunning, RestoreDone or RestoreFailed
	Error    string     `json:"error,omitempty"`
	Epoch    string     `json:"epoch,omitempty"` // the server's new epoch
	Files    int        `json:"files,omitempty"` // attachment files copied back
	Started  time.Time  `json:"started"`
	Finished *time.Time `json:"finished,omitempty"`
}

// States of a RestoreStatus.
const (
	RestoreRunning = "running"
	RestoreDone    = "done"
	RestoreFailed  = "failed"
)

// RestoreRequest starts a restore: Confirm must repeat the backup's name.
type RestoreRequest struct {
	Confirm string `json:"confirm"`
}

// SetAdmin is the body of PUT /api/v1/admin/devices/{id}/admin.
type SetAdmin struct {
	Admin bool `json:"admin"`
}

// Change is one object in a pull page or a snapshot: its latest state. A
// delete carries no object. OpID is the idempotency key of the push that
// produced this state (empty when another device's change was not pushed
// with one); a client uses it to recognise its own in-flight pushes.
type Change struct {
	Rev    int64           `json:"rev"`
	Entity model.Entity    `json:"entity"`
	ID     string          `json:"id"`
	Op     model.Op        `json:"op"`
	OpID   string          `json:"op_id,omitempty"`
	Object json.RawMessage `json:"object,omitempty"`
}

// PullResponse is one page of GET /api/v1/sync/pull?since=<rev>&limit=<n>.
type PullResponse struct {
	Epoch   string   `json:"epoch"`
	Changes []Change `json:"changes"`
	Cursor  int64    `json:"cursor"`
	HasMore bool     `json:"has_more"`
}

// SnapshotEnd is the last line of GET /api/v1/sync/snapshot (NDJSON). Every
// line before it is a Change: collections first, then items, then
// attachments, then DAV objects, tombstones included. The client tells the
// trailer from a change by its epoch field; a stream without it was cut off
// and must not be applied.
type SnapshotEnd struct {
	Epoch  string `json:"epoch"`
	Cursor int64  `json:"cursor"`
}

// PushOp is one write. Object is the whole object after the change, also for
// a delete. BaseRev is the rev the change was made on top of (0 = new).
type PushOp struct {
	OpID    string          `json:"op_id"`
	Entity  model.Entity    `json:"entity"`
	ID      string          `json:"id"`
	Op      model.Op        `json:"op"`
	BaseRev int64           `json:"base_rev"`
	Object  json.RawMessage `json:"object,omitempty"`
}

// PushRequest is the body of POST /api/v1/sync/push.
type PushRequest struct {
	Ops []PushOp `json:"ops"`
}

// Status is the outcome of one push operation (section 8).
type Status string

const (
	Applied  Status = "applied"  // written; Rev is the new rev
	Stale    Status = "stale"    // base_rev is not the current rev; Object is the current object
	Gone     Status = "gone"     // the object is deleted (or purged) on the server; Rev is the tombstone's rev (0 if purged)
	Rejected Status = "rejected" // not written; Code and Error say why
)

// Reject codes. CodeInvalid is permanent until the object changes; the
// others describe a state the client can repair (decision 0015).
const (
	CodeInvalid    = "invalid"    // validation failed
	CodeCollection = "collection" // the item's notebook does not exist or is deleted
	CodeNotEmpty   = "not_empty"  // a notebook delete while the server still has items in it
	CodeSlugTaken  = "slug_taken" // another live collection of that kind has the slug
	CodeEntity     = "entity"     // an entity this server version cannot store yet
	CodeUIDTaken   = "uid_taken"  // another live object of the calendar or address book has the UID or href
	CodeComponent  = "component"  // the calendar does not take this component (or an event in an address book)
	CodeBlob       = "blob"       // an attachment whose bytes the server does not have: upload them, then push again
)

// PushResult answers one PushOp, in request order.
type PushResult struct {
	OpID   string          `json:"op_id"`
	Status Status          `json:"status"`
	Rev    int64           `json:"rev,omitempty"`
	Object json.RawMessage `json:"object,omitempty"`
	Code   string          `json:"code,omitempty"`
	Error  string          `json:"error,omitempty"`
}

// PushResponse is the answer to a push.
type PushResponse struct {
	Epoch   string       `json:"epoch"`
	Results []PushResult `json:"results"`
}

// Error is the body of every non-2xx answer.
type Error struct {
	Error string `json:"error"`
}

// FeedStatus is how the server last read one feed (GET /api/v1/feeds).
type FeedStatus struct {
	FeedID    string     `json:"feed_id"`
	Title     string     `json:"title"`
	URL       string     `json:"url"`
	Archived  bool       `json:"archived,omitempty"` // not read while archived
	LastFetch *time.Time `json:"last_fetch,omitempty"`
	LastOK    *time.Time `json:"last_ok,omitempty"`
	NextFetch *time.Time `json:"next_fetch,omitempty"` // nil = at the next look (within a minute)
	LastError string     `json:"last_error,omitempty"`
	Errors    int        `json:"errors,omitempty"` // failures in a row
	Gone      bool       `json:"gone,omitempty"`   // answered 410: not read until its URL changes
	Entries   int        `json:"entries"`
	Unread    int        `json:"unread"`
}

// Feeds is the answer to GET /api/v1/feeds.
type Feeds struct {
	Enabled bool         `json:"enabled"` // lifed.toml feeds.enabled
	Feeds   []FeedStatus `json:"feeds"`
}

// FeedRefresh asks the server to read a feed now, or every feed when
// FeedID is empty (POST /api/v1/feeds/refresh). The answer says how many
// were made due; they are read within seconds.
type FeedRefresh struct {
	FeedID string `json:"feed_id,omitempty"`
	Due    int    `json:"due,omitempty"`
}
