package shares

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
)

// Storage use (decision 0104): how full the disk or account behind a share
// is, as each protocol tells it.

// Usage is the space of the volume a share is on, in bytes.
type Usage struct {
	Used  int64 `json:"used"`
	Total int64 `json:"total"`
}

// ErrNoUsage: the share does not say how full it is (a WebDAV server
// without RFC 4331 quotas, an SFTP server without statvfs, a platform
// without a call for it).
var ErrNoUsage = errors.New("the share does not say how full it is")

// UsageFS is an FS that can say how full it is.
type UsageFS interface {
	Usage(ctx context.Context) (Usage, error)
}

// UsageOf asks f how full it is.
func UsageOf(ctx context.Context, f FS) (Usage, error) {
	if u, ok := f.(UsageFS); ok {
		return u.Usage(ctx)
	}
	return Usage{}, ErrNoUsage
}

// usageOf is a Usage from a volume's total and available bytes: what is
// not available is used (by others too, and the filesystem's own reserve).
func usageOf(total, avail uint64) (Usage, error) {
	if total == 0 || avail > total {
		return Usage{}, ErrNoUsage
	}
	return Usage{Used: int64(total - avail), Total: int64(total)}, nil
}

// Local: the volume holding the folder (statfs, GetDiskFreeSpaceEx).
func (l *localFS) Usage(context.Context) (Usage, error) { return diskUsage(l.root) }

// SMB: FileFsFullSizeInformation of the share's folder, as the server
// counts it for this user (a quota shows as the volume's size).
func (f *smbFS) Usage(ctx context.Context) (Usage, error) {
	name := f.folder
	if name == "" {
		name = "."
	}
	fi, err := f.on(ctx).Statfs(name)
	if err != nil {
		return Usage{}, fmt.Errorf("SMB: %w", err)
	}
	unit := fi.BlockSize() * fi.FragmentSize()
	return usageOf(fi.TotalBlockCount()*unit, fi.AvailableBlockCount()*unit)
}

// SFTP: the statvfs@openssh.com extension, which OpenSSH servers have.
func (f *sftpFS) Usage(context.Context) (Usage, error) {
	st, err := f.c.StatVFS(f.root)
	if err != nil {
		return Usage{}, fmt.Errorf("%w: %v", ErrNoUsage, err)
	}
	return usageOf(st.Blocks*st.Frsize, st.Bavail*st.Frsize)
}

const quotaBody = `<?xml version="1.0" encoding="utf-8"?>
<d:propfind xmlns:d="DAV:"><d:prop><d:quota-available-bytes/><d:quota-used-bytes/></d:prop></d:propfind>`

type quotaStatus struct {
	Responses []struct {
		Propstat []struct {
			Status string `xml:"status"`
			Prop   struct {
				Available string `xml:"quota-available-bytes"`
				Used      string `xml:"quota-used-bytes"`
			} `xml:"prop"`
		} `xml:"propstat"`
	} `xml:"response"`
}

// WebDAV: the RFC 4331 properties of the share's folder (Nextcloud,
// ownCloud, Synology, Apache with quotas). Without them, ErrNoUsage.
func (w *webdavFS) Usage(ctx context.Context) (Usage, error) {
	res, err := w.do(ctx, "PROPFIND", "", true, strings.NewReader(quotaBody), int64(len(quotaBody)),
		map[string]string{"Depth": "0", "Content-Type": "application/xml; charset=utf-8"}, http.StatusMultiStatus)
	if err != nil {
		return Usage{}, err
	}
	defer res.Body.Close()
	var qs quotaStatus
	if err := xml.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&qs); err != nil {
		return Usage{}, fmt.Errorf("WebDAV PROPFIND quota: %w", err)
	}
	return parseQuota(qs)
}

// parseQuota reads the first answer with both properties. A negative or
// missing available (Nextcloud's -3: no quota set) says nothing.
func parseQuota(qs quotaStatus) (Usage, error) {
	for _, r := range qs.Responses {
		for _, ps := range r.Propstat {
			if !strings.Contains(ps.Status, " 200") {
				continue
			}
			avail, err1 := strconv.ParseInt(strings.TrimSpace(ps.Prop.Available), 10, 64)
			used, err2 := strconv.ParseInt(strings.TrimSpace(ps.Prop.Used), 10, 64)
			if err1 != nil || err2 != nil || avail < 0 || used < 0 {
				continue
			}
			return Usage{Used: used, Total: used + avail}, nil
		}
	}
	return Usage{}, ErrNoUsage
}
