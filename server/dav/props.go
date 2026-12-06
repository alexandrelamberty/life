package dav

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"life/core/model"
)

// syncTokenPrefix starts every sync-token: <prefix><epoch>/<rev> (section 7).
const syncTokenPrefix = "https://life.local/sync/"

func syncToken(epoch string, rev int64) string {
	return syncTokenPrefix + epoch + "/" + strconv.FormatInt(rev, 10)
}

func n(space, local string) name { return name{Space: space, Local: local} }

var (
	pResourceType     = n(nsDAV, "resourcetype")
	pDisplayName      = n(nsDAV, "displayname")
	pPrincipal        = n(nsDAV, "current-user-principal")
	pPrivileges       = n(nsDAV, "current-user-privilege-set")
	pOwner            = n(nsDAV, "owner")
	pPrincipalURL     = n(nsDAV, "principal-URL")
	pPrincipalColls   = n(nsDAV, "principal-collection-set")
	pReports          = n(nsDAV, "supported-report-set")
	pSyncToken        = n(nsDAV, "sync-token")
	pETag             = n(nsDAV, "getetag")
	pContentType      = n(nsDAV, "getcontenttype")
	pContentLength    = n(nsDAV, "getcontentlength")
	pLastModified     = n(nsDAV, "getlastmodified")
	pCalendarHome     = n(nsCalDAV, "calendar-home-set")
	pCalDescription   = n(nsCalDAV, "calendar-description")
	pComponents       = n(nsCalDAV, "supported-calendar-component-set")
	pCalData          = n(nsCalDAV, "supported-calendar-data")
	pCalMaxSize       = n(nsCalDAV, "max-resource-size")
	pCalendarData     = n(nsCalDAV, "calendar-data")
	pCalendarTimezone = n(nsCalDAV, "calendar-timezone")
	pAddressbookHome  = n(nsCardDAV, "addressbook-home-set")
	pBookDescription  = n(nsCardDAV, "addressbook-description")
	pAddressDataTypes = n(nsCardDAV, "supported-address-data")
	pCardMaxSize      = n(nsCardDAV, "max-resource-size")
	pAddressData      = n(nsCardDAV, "address-data")
	pCTag             = n(nsCS, "getctag")
	pColor            = n(nsApple, "calendar-color")
)

// protected properties cannot be set with PROPPATCH or MKCOL
// (DAV:cannot-modify-protected-property).
var protected = map[name]bool{
	pResourceType: true, pPrincipal: true, pPrivileges: true, pOwner: true, pPrincipalURL: true,
	pPrincipalColls: true, pReports: true, pSyncToken: true, pETag: true, pContentType: true,
	pContentLength: true, pLastModified: true, pCalendarHome: true, pCalData: true, pCalMaxSize: true,
	pCalendarData: true, pAddressbookHome: true, pAddressDataTypes: true, pCardMaxSize: true,
	pAddressData: true, pCTag: true,
}

// propCtx carries what property values of one request need.
type propCtx struct {
	ctx   context.Context
	h     *Handler
	epoch string
	revs  map[string]int64 // collection ID -> sync rev
}

func (h *Handler) newPropCtx(ctx context.Context) (*propCtx, error) {
	epoch, err := h.db.Epoch(ctx)
	if err != nil {
		return nil, err
	}
	return &propCtx{ctx: ctx, h: h, epoch: epoch, revs: map[string]int64{}}, nil
}

func (pc *propCtx) rev(c *model.Collection) (int64, error) {
	if r, ok := pc.revs[c.ID]; ok {
		return r, nil
	}
	r, err := pc.h.db.CollectionSyncRev(pc.ctx, c.ID)
	pc.revs[c.ID] = r
	return r, err
}

func href(p string) string { return el(nsDAV, "href", escape(p)) }

func privileges() string {
	var b strings.Builder
	for _, p := range []string{"all", "read", "write", "write-properties", "write-content", "bind", "unbind",
		"read-current-user-privilege-set", "read-acl"} {
		b.WriteString(el(nsDAV, "privilege", el(nsDAV, p, "")))
	}
	return b.String()
}

func reports(k model.CollectionKind) string {
	rs := []name{n(nsDAV, "sync-collection")}
	if k == model.KindCalendar {
		rs = append(rs, n(nsCalDAV, "calendar-query"), n(nsCalDAV, "calendar-multiget"))
	} else {
		rs = append(rs, n(nsCardDAV, "addressbook-query"), n(nsCardDAV, "addressbook-multiget"))
	}
	var b strings.Builder
	for _, r := range rs {
		var inner strings.Builder
		elem(&inner, r, "")
		b.WriteString(el(nsDAV, "supported-report", el(nsDAV, "report", inner.String())))
	}
	return b.String()
}

func contentType(o *model.DavObject) string {
	if o.Component == model.CompCard {
		return "text/vcard; charset=utf-8"
	}
	return "text/calendar; charset=utf-8; component=" + strings.ToLower(string(o.Component))
}

// value returns a property of a resource as inner XML, and whether the
// resource has it.
func (pc *propCtx) value(res *resource, p name) (string, bool, error) {
	switch p {
	case pPrincipal:
		return href(principalPath), true, nil
	case pPrincipalColls:
		return href(Prefix + "principals/"), true, nil
	}
	switch res.kind {
	case kRoot, kPrincipals, kHomeParent:
		switch p {
		case pResourceType:
			return el(nsDAV, "collection", ""), true, nil
		case pPrivileges:
			return privileges(), true, nil
		}
	case kPrincipal:
		switch p {
		case pResourceType:
			return el(nsDAV, "collection", "") + el(nsDAV, "principal", ""), true, nil
		case pDisplayName:
			return "me", true, nil
		case pPrincipalURL, pOwner:
			return href(principalPath), true, nil
		case pCalendarHome:
			return href(homePath(model.KindCalendar)), true, nil
		case pAddressbookHome:
			return href(homePath(model.KindAddressbook)), true, nil
		case pPrivileges:
			return privileges(), true, nil
		}
	case kHome:
		switch p {
		case pResourceType:
			return el(nsDAV, "collection", ""), true, nil
		case pDisplayName:
			if res.ckind == model.KindCalendar {
				return "Calendars", true, nil
			}
			return "Address books", true, nil
		case pOwner:
			return href(principalPath), true, nil
		case pPrivileges:
			return privileges(), true, nil
		}
	case kCollection:
		return pc.collectionValue(res.coll, p)
	case kObject:
		return pc.objectValue(res.obj, p)
	}
	return "", false, nil
}

func (pc *propCtx) collectionValue(c *model.Collection, p name) (string, bool, error) {
	cal := c.Kind == model.KindCalendar
	switch p {
	case pResourceType:
		if cal {
			return el(nsDAV, "collection", "") + el(nsCalDAV, "calendar", ""), true, nil
		}
		return el(nsDAV, "collection", "") + el(nsCardDAV, "addressbook", ""), true, nil
	case pDisplayName:
		return escape(c.DisplayName), true, nil
	case pOwner:
		return href(principalPath), true, nil
	case pPrivileges:
		return privileges(), true, nil
	case pReports:
		return reports(c.Kind), true, nil
	case pSyncToken, pCTag:
		rev, err := pc.rev(c)
		if err != nil {
			return "", false, err
		}
		if p == pCTag {
			return strconv.FormatInt(rev, 10), true, nil
		}
		return escape(syncToken(pc.epoch, rev)), true, nil
	}
	if cal {
		switch p {
		case pCalDescription:
			return escape(c.Description), c.Description != "", nil
		case pColor:
			return escape(c.Color), c.Color != "", nil
		case pComponents:
			var b strings.Builder
			for _, comp := range c.Components {
				fmt.Fprintf(&b, `<c:comp name="%s"/>`, escape(string(comp)))
			}
			return b.String(), true, nil
		case pCalData:
			return `<c:calendar-data content-type="text/calendar" version="2.0"/>`, true, nil
		case pCalMaxSize:
			return strconv.FormatInt(pc.h.opts.MaxObjectBytes, 10), true, nil
		}
	} else {
		switch p {
		case pBookDescription:
			return escape(c.Description), c.Description != "", nil
		case pAddressDataTypes:
			return `<card:address-data-type content-type="text/vcard" version="3.0"/>` +
				`<card:address-data-type content-type="text/vcard" version="4.0"/>`, true, nil
		case pCardMaxSize:
			return strconv.FormatInt(pc.h.opts.MaxObjectBytes, 10), true, nil
		}
	}
	if v, ok := c.Props[key(p)]; ok {
		return v, true, nil
	}
	return "", false, nil
}

func (pc *propCtx) objectValue(o *model.DavObject, p name) (string, bool, error) {
	switch p {
	case pResourceType:
		return "", true, nil
	case pETag:
		return escape(o.ETag), true, nil
	case pContentType:
		return escape(contentType(o)), true, nil
	case pContentLength:
		return strconv.Itoa(len(o.Raw)), true, nil
	case pLastModified:
		return o.Updated.UTC().Format(http.TimeFormat), true, nil
	case pOwner:
		return href(principalPath), true, nil
	case pPrivileges:
		return privileges(), true, nil
	case pCalendarData:
		return escape(o.Raw), o.Component != model.CompCard, nil
	case pAddressData:
		return escape(o.Raw), o.Component == model.CompCard, nil
	}
	return "", false, nil
}

// allProps lists the properties of DAV:allprop: the live ones a client can
// expect plus the dead ones; not calendar-data or address-data.
func allProps(res *resource) []name {
	ps := []name{pResourceType, pPrincipal}
	switch res.kind {
	case kPrincipal:
		ps = append(ps, pDisplayName, pPrincipalURL, pCalendarHome, pAddressbookHome)
	case kHome:
		ps = append(ps, pDisplayName)
	case kCollection:
		ps = append(ps, pDisplayName, pSyncToken, pCTag, pReports)
		if res.coll.Kind == model.KindCalendar {
			ps = append(ps, pCalDescription, pColor, pComponents)
		} else {
			ps = append(ps, pBookDescription)
		}
		for k := range res.coll.Props {
			if pn, ok := parseKey(k); ok {
				ps = append(ps, pn)
			}
		}
	case kObject:
		ps = append(ps, pETag, pContentType, pContentLength, pLastModified)
	}
	return ps
}

// multistatus builds a 207 response.
type multistatus struct {
	b strings.Builder
}

func (m *multistatus) props(path string, found []string, missing []name) {
	m.b.WriteString("<d:response>" + href(path))
	if len(found) > 0 {
		m.b.WriteString("<d:propstat><d:prop>" + strings.Join(found, "") + "</d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat>")
	}
	if len(missing) > 0 {
		m.b.WriteString("<d:propstat><d:prop>")
		for _, p := range missing {
			elem(&m.b, p, "")
		}
		m.b.WriteString("</d:prop><d:status>HTTP/1.1 404 Not Found</d:status></d:propstat>")
	}
	m.b.WriteString("</d:response>")
}

func (m *multistatus) status(path string, code int) {
	fmt.Fprintf(&m.b, "<d:response>%s<d:status>HTTP/1.1 %d %s</d:status></d:response>", href(path), code, http.StatusText(code))
}

func (m *multistatus) raw(s string) { m.b.WriteString(s) }

func (m *multistatus) write(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.WriteHeader(http.StatusMultiStatus)
	fmt.Fprintf(w, `<?xml version="1.0" encoding="utf-8"?>`+"\n<d:multistatus%s>%s</d:multistatus>\n", nsDecl(), m.b.String())
}

// render returns the found properties and the missing ones of res.
func (pc *propCtx) render(res *resource, want []name) (found []string, missing []name, err error) {
	for _, p := range want {
		v, ok, err := pc.value(res, p)
		if err != nil {
			return nil, nil, err
		}
		if !ok {
			missing = append(missing, p)
			continue
		}
		var b strings.Builder
		elem(&b, p, v)
		found = append(found, b.String())
	}
	return found, missing, nil
}
