package dav

import (
	"context"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"life/core/model"
	"life/core/store"
)

// maxXMLBody bounds a PROPFIND, PROPPATCH, MKCOL or REPORT body.
const maxXMLBody = 1 << 20

// propRequest is what a PROPFIND or REPORT asks for.
type propRequest struct {
	all   bool
	names bool // DAV:propname
	props []name
}

// parsePropRequest reads the DAV:prop, DAV:allprop or DAV:propname child of
// a PROPFIND or REPORT element. Neither means allprop.
func parsePropRequest(root *node) propRequest {
	if root == nil {
		return propRequest{all: true}
	}
	if root.child(nsDAV, "propname") != nil {
		return propRequest{names: true}
	}
	if p := root.child(nsDAV, "prop"); p != nil {
		var pr propRequest
		for _, c := range p.Children {
			pr.props = append(pr.props, c.Name)
		}
		return pr
	}
	pr := propRequest{all: true}
	if inc := root.child(nsDAV, "include"); inc != nil {
		for _, c := range inc.Children {
			pr.props = append(pr.props, c.Name)
		}
	}
	return pr
}

// add writes one resource's response for the request.
func (pc *propCtx) add(m *multistatus, res *resource, pr propRequest) error {
	want := pr.props
	if pr.names || pr.all {
		want = append(allProps(res), pr.props...)
	}
	found, missing, err := pc.render(res, want)
	if err != nil {
		return err
	}
	if pr.names {
		found = found[:0]
		for _, p := range want {
			var b strings.Builder
			elem(&b, p, "")
			found = append(found, b.String())
		}
		missing = nil
	}
	if pr.all {
		missing = nil
	}
	m.props(res.path, found, missing)
	return nil
}

func (h *Handler) propfind(w http.ResponseWriter, r *http.Request, res *resource) {
	if !res.exists() {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	root, err := parseXML(http.MaxBytesReader(w, r.Body, maxXMLBody))
	if err != nil {
		http.Error(w, "bad PROPFIND body: "+err.Error(), http.StatusBadRequest)
		return
	}
	if root != nil && (root.Name.Space != nsDAV || root.Name.Local != "propfind") {
		http.Error(w, "want DAV:propfind", http.StatusBadRequest)
		return
	}
	pr := parsePropRequest(root)
	pc, err := h.newPropCtx(r.Context())
	if err != nil {
		h.internal(w, r, err)
		return
	}
	if res.kind == kRoot && r.URL.Path == "/" {
		res.path = "/"
	}
	var m multistatus
	if err := pc.add(&m, res, pr); err != nil {
		h.internal(w, r, err)
		return
	}
	if r.Header.Get("Depth") != "0" {
		// Depth 1; infinity is answered as 1.
		members, err := h.members(r.Context(), res)
		if err != nil {
			h.internal(w, r, err)
			return
		}
		for _, mem := range members {
			if err := pc.add(&m, mem, pr); err != nil {
				h.internal(w, r, err)
				return
			}
		}
	}
	m.write(w)
}

// members lists the children of a collection resource.
func (h *Handler) members(ctx context.Context, res *resource) ([]*resource, error) {
	switch res.kind {
	case kRoot:
		return []*resource{{kind: kPrincipals, path: Prefix + "principals/"},
			{kind: kHomeParent, ckind: model.KindCalendar, path: Prefix + "calendars/"},
			{kind: kHomeParent, ckind: model.KindAddressbook, path: Prefix + "addressbooks/"}}, nil
	case kPrincipals:
		return []*resource{{kind: kPrincipal, path: principalPath}}, nil
	case kHomeParent:
		return []*resource{{kind: kHome, ckind: res.ckind, path: homePath(res.ckind)}}, nil
	case kHome:
		cs, err := h.db.Collections(ctx, res.ckind)
		if err != nil {
			return nil, err
		}
		var out []*resource
		for _, c := range cs {
			out = append(out, &resource{kind: kCollection, ckind: c.Kind, slug: c.Slug, coll: c, path: collPath(c.Kind, c.Slug)})
		}
		return out, nil
	case kCollection:
		objs, err := h.db.DavObjects(ctx, res.coll.ID)
		if err != nil {
			return nil, err
		}
		out := make([]*resource, 0, len(objs))
		for _, o := range objs {
			out = append(out, objResource(res.coll, o))
		}
		return out, nil
	}
	return nil, nil
}

func objResource(c *model.Collection, o *model.DavObject) *resource {
	return &resource{kind: kObject, ckind: c.Kind, slug: c.Slug, coll: c, href: o.Href, obj: o,
		path: objPath(c.Kind, c.Slug, o.Href), parentOK: true}
}

var colorRe = regexp.MustCompile(`^#[0-9A-Fa-f]{6}([0-9A-Fa-f]{2})?$`)

// propUpdate is one set or remove of a PROPPATCH or MKCOL.
type propUpdate struct {
	prop   *node
	remove bool
}

// applyProps applies property updates to c. It returns the status of each
// property; when one fails, nothing is applied and the others are 424.
func applyProps(c *model.Collection, ups []propUpdate, creating bool) (map[name]int, bool) {
	status := map[name]int{}
	failed := false
	for _, u := range ups {
		p := u.prop.Name
		switch {
		case p == pResourceType && creating:
			status[p] = http.StatusOK
		case p == pComponents && creating && c.Kind == model.KindCalendar && !u.remove:
			comps, ok := parseComponents(u.prop)
			if !ok {
				status[p], failed = http.StatusForbidden, true
				continue
			}
			c.Components = comps
			status[p] = http.StatusOK
		case protected[p] || p == pComponents:
			status[p], failed = http.StatusForbidden, true
		default:
			status[p] = http.StatusOK
		}
	}
	if failed {
		for p, s := range status {
			if s == http.StatusOK {
				status[p] = http.StatusFailedDependency
			}
		}
		return status, false
	}
	if c.Props == nil {
		c.Props = map[string]string{}
	}
	for _, u := range ups {
		p := u.prop.Name
		if p == pResourceType || p == pComponents {
			continue
		}
		text := u.prop.Text
		switch {
		case p == pDisplayName:
			if u.remove || strings.TrimSpace(text) == "" {
				c.DisplayName = c.Slug
			} else {
				c.DisplayName = text
			}
		case p == pCalDescription && c.Kind == model.KindCalendar, p == pBookDescription && c.Kind == model.KindAddressbook:
			if u.remove {
				c.Description = ""
			} else {
				c.Description = text
			}
		case p == pColor && c.Kind == model.KindCalendar && (u.remove || colorRe.MatchString(text)):
			// An unusual colour value is kept below as a dead property.
			delete(c.Props, key(p))
			if u.remove {
				c.Color = ""
			} else {
				c.Color = text
			}
		case u.remove:
			delete(c.Props, key(p))
		default:
			c.Props[key(p)] = u.prop.fragment()
		}
	}
	return status, true
}

func parseComponents(n *node) ([]model.Component, bool) {
	var out []model.Component
	for _, c := range n.all(nsCalDAV, "comp") {
		comp := model.Component(strings.ToUpper(c.attr("name")))
		if !comp.Calendar() {
			return nil, false
		}
		out = append(out, comp)
	}
	return out, len(out) > 0
}

// propUpdates reads the DAV:set and DAV:remove children of root in order.
func propUpdates(root *node) []propUpdate {
	var ups []propUpdate
	for _, c := range root.Children {
		if c.Name.Space != nsDAV || (c.Name.Local != "set" && c.Name.Local != "remove") {
			continue
		}
		for _, prop := range c.all(nsDAV, "prop") {
			for _, p := range prop.Children {
				ups = append(ups, propUpdate{prop: p, remove: c.Name.Local == "remove"})
			}
		}
	}
	return ups
}

func (h *Handler) proppatch(w http.ResponseWriter, r *http.Request, res *resource) {
	if !res.exists() {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	root, err := parseXML(http.MaxBytesReader(w, r.Body, maxXMLBody))
	if err != nil || root == nil || root.Name.Space != nsDAV || root.Name.Local != "propertyupdate" {
		http.Error(w, "want DAV:propertyupdate", http.StatusBadRequest)
		return
	}
	ups := propUpdates(root)
	var status map[name]int
	if res.kind != kCollection {
		// Only calendars and address books keep properties.
		status = map[name]int{}
		for _, u := range ups {
			status[u.prop.Name] = http.StatusForbidden
		}
	} else {
		err = h.db.ServerUpdate(r.Context(), func(tx *store.Tx) error {
			c, err := tx.Collection(res.coll.ID)
			if err != nil {
				return err
			}
			var ok bool
			if status, ok = applyProps(c, ups, false); !ok {
				return nil
			}
			c.Updated = model.Now()
			return tx.PutCollection(c)
		})
		if err != nil {
			h.internal(w, r, err)
			return
		}
	}
	var m multistatus
	m.raw("<d:response>" + href(res.path))
	for _, u := range ups {
		var b strings.Builder
		elem(&b, u.prop.Name, "")
		code := status[u.prop.Name]
		m.raw("<d:propstat><d:prop>" + b.String() + "</d:prop><d:status>HTTP/1.1 " +
			strconv.Itoa(code) + " " + http.StatusText(code) + "</d:status></d:propstat>")
	}
	m.raw("</d:response>")
	m.write(w)
}
