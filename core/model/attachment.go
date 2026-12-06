package model

import (
	"mime"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxBlobSize is the default limit on one attachment's bytes (section 14).
// The server's limit is configurable (limits.blob_bytes); clients refuse
// larger files before storing them.
const MaxBlobSize = 50 << 20

// maxFilenameBytes keeps file names usable on every file system.
const maxFilenameBytes = 255

// Attachment is a file attached to an item (section 13). The row syncs like
// any object; the bytes are stored apart, content-addressed by SHA256, and
// travel through /api/v1/blobs. An attachment never changes once created:
// renaming or replacing a file makes a new attachment (decision 0032).
type Attachment struct {
	ID       string    `json:"id"`
	OwnerID  string    `json:"owner_id"` // the item it belongs to
	Filename string    `json:"filename"`
	MIME     string    `json:"mime"`
	Size     int64     `json:"size"`
	SHA256   string    `json:"sha256"` // lower-case hex
	Created  Timestamp `json:"created"`
	Rev      int64     `json:"rev"`
	Deleted  bool      `json:"deleted,omitempty"`
}

// Validate checks the row. The size limit is the caller's: it depends on the
// server's configuration.
func (a *Attachment) Validate() error {
	if !IsID(a.ID) {
		return invalid("id", "%q is not a ULID", a.ID)
	}
	if !IsID(a.OwnerID) {
		return invalid("owner_id", "%q is not a ULID", a.OwnerID)
	}
	if err := ValidateFilename(a.Filename); err != nil {
		return err
	}
	if mt, _, err := mime.ParseMediaType(a.MIME); err != nil || !strings.Contains(mt, "/") {
		return invalid("mime", "%q is not a media type", a.MIME)
	}
	if a.Size < 0 {
		return invalid("size", "negative")
	}
	if !IsSHA256(a.SHA256) {
		return invalid("sha256", "%q is not a lower-case hex SHA-256", a.SHA256)
	}
	return nil
}

// IsSHA256 reports whether s is a SHA-256 digest in lower-case hex.
func IsSHA256(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// ValidateFilename accepts a plain file name: no directories, no control
// characters, valid UTF-8, at most 255 bytes, and not "." or "..". It is
// used as the name of exported and saved files.
func ValidateFilename(name string) error {
	switch {
	case name == "":
		return invalid("filename", "empty")
	case len(name) > maxFilenameBytes:
		return invalid("filename", "longer than %d bytes", maxFilenameBytes)
	case !utf8.ValidString(name):
		return invalid("filename", "not valid UTF-8")
	case name == "." || name == "..":
		return invalid("filename", "%q is not a file name", name)
	case strings.TrimSpace(name) != name:
		return invalid("filename", "starts or ends with a space")
	}
	for _, r := range name {
		if r == '/' || r == '\\' || unicode.IsControl(r) {
			return invalid("filename", "%q contains a slash, backslash or control character", name)
		}
	}
	return nil
}
