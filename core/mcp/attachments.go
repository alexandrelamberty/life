package mcp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf8"

	"life/core/blobs"
	"life/core/items"
	"life/core/model"
	"life/core/secrets"
	"life/core/store"
)

// The attachments toolset (decision 0144): the files attached to items of
// any type. Values that look like credentials are hidden behind
// placeholders unless the model asks for them; an edit may name a
// placeholder, so a password can be replaced without being read. An
// attachment never changes (decision 0032), so its ID stands for one exact
// content: update makes a new one in the old one's place, and a stale ID
// matches nothing, which is the check the updated value is elsewhere.

// Files larger than these are not read as text.
const (
	maxTextFile   = 5 << 20
	maxSearchFile = 1 << 20
)

// attachmentInfo describes an attached file.
type attachmentInfo struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	MIME       string `json:"mime"`
	Size       int64  `json:"size" jsonschema:"bytes"`
	Created    string `json:"created" jsonschema:"when it was attached; a changed file is a new attachment"`
	Referenced bool   `json:"referenced" jsonschema:"an item links to it or has it as its cover; false is a file nothing shows"`
}

// itemRef names the item a file is attached to.
type itemRef struct {
	ID      string `json:"id"`
	Type    string `json:"type,omitempty"`
	Title   string `json:"title,omitempty"`
	Updated string `json:"updated,omitempty" jsonschema:"the item's last change; pass it to its update tool"`
	Deleted bool   `json:"deleted,omitempty" jsonschema:"the item was deleted, its files were not"`
}

type ownedAttachment struct {
	attachmentInfo
	Item itemRef `json:"item" jsonschema:"the item it is attached to"`
}

func info(a *model.Attachment, referenced bool) attachmentInfo {
	return attachmentInfo{ID: a.ID, Name: a.Filename, MIME: a.MIME, Size: a.Size, Created: a.Created.String(), Referenced: referenced}
}

// itemAttachments lists an item's files for the get tools.
func itemAttachments(ctx context.Context, env *Env, itemID string) ([]attachmentInfo, error) {
	list, err := env.C.Items.Attachments(ctx, itemID)
	if err != nil {
		return nil, err
	}
	refs, err := env.C.Items.Referenced(ctx, list)
	if err != nil {
		return nil, err
	}
	out := []attachmentInfo{}
	for _, a := range list {
		out = append(out, info(a, refs[a.ID]))
	}
	return out, nil
}

func owner(ctx context.Context, env *Env, id string) (itemRef, error) {
	it, err := env.C.DB.Item(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return itemRef{ID: id, Deleted: true}, nil
	}
	if err != nil {
		return itemRef{}, err
	}
	return itemRef{ID: it.ID, Type: string(it.Type), Title: it.DisplayTitle(), Updated: it.Updated.String()}, nil
}

func owned(ctx context.Context, env *Env, a *model.Attachment) (ownedAttachment, error) {
	refs, err := env.C.Items.Referenced(ctx, []*model.Attachment{a})
	if err != nil {
		return ownedAttachment{}, err
	}
	it, err := owner(ctx, env, a.OwnerID)
	return ownedAttachment{attachmentInfo: info(a, refs[a.ID]), Item: it}, err
}

// attachment finds a file by its full ID.
func attachment(ctx context.Context, env *Env, id string) (*model.Attachment, error) {
	up := strings.ToUpper(strings.TrimSpace(id))
	if !model.IsID(up) {
		return nil, &model.ValidationError{Field: "id", Msg: fmt.Sprintf("%q: want an attachment's full ID, as the item's get tool and attachments_list return it", id)}
	}
	a, err := env.C.DB.Attachment(ctx, up)
	if errors.Is(err, store.ErrNotFound) {
		return nil, fmt.Errorf("no attachment %s: it was deleted, or replaced by a new one, since you read its ID; the item's get tool lists its files now", up)
	}
	return a, err
}

// errNotHere: the file is on the server or another device only.
type errNotHere struct{ a *model.Attachment }

func (e errNotHere) Error() string {
	return fmt.Sprintf("the file %q is not on this device yet; the user can download it with: life attachment get %s -o - > /dev/null (or by opening it in the app)", e.a.Filename, e.a.ID)
}

// readFile returns a file's bytes; at most limit of them.
func readFile(env *Env, a *model.Attachment, limit int64) ([]byte, error) {
	f, err := env.C.Blobs.Open(a.SHA256)
	if errors.Is(err, blobs.ErrNotFound) {
		return nil, errNotHere{a}
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, limit))
}

func isText(b []byte) bool { return utf8.Valid(b) && bytes.IndexByte(b, 0) < 0 }

// textOf reads a text file. ok is false, with the reason, when it is not
// one, or too large.
func textOf(env *Env, a *model.Attachment, limit int64) (text, reason string, err error) {
	if a.Size > limit {
		return "", fmt.Sprintf("larger than %d MB: not read as text", limit>>20), nil
	}
	b, err := readFile(env, a, limit)
	if err != nil {
		return "", "", err
	}
	if !isText(b) {
		return "", "not a text file: details only", nil
	}
	return string(b), "", nil
}

// --- list

type attachmentsListInput struct {
	Ref          string `json:"ref,omitempty" jsonschema:"only this item's files: its full ID; a title also works"`
	Unreferenced bool   `json:"unreferenced,omitempty" jsonschema:"only files no item links to or has as its cover: leftovers"`
	Limit        int    `json:"limit,omitempty" jsonschema:"at most this many files; default 50, at most 200"`
}

type attachmentsListOutput struct {
	Attachments []ownedAttachment `json:"attachments"`
	More        bool              `json:"more" jsonschema:"more files match than the limit allowed"`
}

func attachmentsList(ctx context.Context, env *Env, in attachmentsListInput) (attachmentsListOutput, error) {
	out := attachmentsListOutput{Attachments: []ownedAttachment{}}
	n, err := limit(in.Limit)
	if err != nil {
		return out, err
	}
	var list []*model.Attachment
	if in.Ref != "" {
		it, err := env.C.Items.Resolve(ctx, "", in.Ref)
		if err != nil {
			return out, err
		}
		list, err = env.C.Items.Attachments(ctx, it.ID)
		if err != nil {
			return out, err
		}
	} else if list, err = env.C.DB.Attachments(ctx); err != nil {
		return out, err
	} else {
		slices.Reverse(list) // newest first
	}
	for _, a := range list {
		o, err := owned(ctx, env, a)
		if err != nil {
			return out, err
		}
		if in.Unreferenced && o.Referenced {
			continue
		}
		if len(out.Attachments) == n {
			out.More = true
			break
		}
		out.Attachments = append(out.Attachments, o)
	}
	return out, nil
}

// --- get

type attachmentGetInput struct {
	ID       string `json:"id" jsonschema:"the attachment's full ID"`
	Offset   int    `json:"offset,omitempty" jsonschema:"start reading the text here, in characters (next_offset of an earlier read)"`
	MaxChars int    `json:"max_chars,omitempty" jsonschema:"at most this many characters of text; default 10000, at most 50000"`
	Reveal   bool   `json:"reveal,omitempty" jsonschema:"show passwords, tokens and keys as they are; they then enter this conversation, so only when the user asks to see them"`
}

type attachmentGetOutput struct {
	ownedAttachment
	Text       string `json:"text,omitempty" jsonschema:"the text: the part asked for (all of it when short)"`
	TextLength int    `json:"text_length" jsonschema:"characters in the whole text, as returned"`
	TextOffset int    `json:"text_offset" jsonschema:"where the returned text starts, in characters"`
	Truncated  bool   `json:"truncated" jsonschema:"the text goes on after the returned part"`
	NextOffset int    `json:"next_offset,omitempty" jsonschema:"when truncated: the offset that reads on"`
	Hidden     int    `json:"hidden" jsonschema:"values that look like credentials, shown as ⟦secret 1⟧, ⟦secret 2⟧, … in the whole text"`
	Note       string `json:"note,omitempty" jsonschema:"why there is no text"`
}

func attachmentGet(ctx context.Context, env *Env, in attachmentGetInput) (attachmentGetOutput, error) {
	var out attachmentGetOutput
	n := in.MaxChars
	switch {
	case n == 0:
		n = defaultMaxChars
	case n < 0 || n > maxMaxChars:
		return out, &model.ValidationError{Field: "max_chars", Msg: fmt.Sprintf("%d: want 1 to %d", n, maxMaxChars)}
	}
	a, err := attachment(ctx, env, in.ID)
	if err != nil {
		return out, err
	}
	if out.ownedAttachment, err = owned(ctx, env, a); err != nil {
		return out, err
	}
	text, reason, err := textOf(env, a, maxTextFile)
	var away errNotHere
	if errors.As(err, &away) {
		out.Note = away.Error()
		return out, nil
	}
	if err != nil || reason != "" {
		out.Note = reason
		return out, err
	}
	if !in.Reveal {
		m := secrets.Mask(text)
		text, out.Hidden = m.Text, m.Count
	}
	out.TextLength = utf8.RuneCountInString(text)
	p, err := window(text, in.Offset, out.TextLength, n)
	if err != nil {
		return out, err
	}
	out.Text, out.TextOffset, out.Truncated, out.NextOffset = p.Text, p.Offset, p.Truncated, p.Next
	return out, nil
}

// --- search

type attachmentsSearchInput struct {
	Query string `json:"query" jsonschema:"text to find in file names and in the text of files, case ignored"`
	Limit int    `json:"limit,omitempty" jsonschema:"at most this many files; default 50, at most 200"`
}

type attachmentHit struct {
	ownedAttachment
	InName  bool   `json:"in_name" jsonschema:"the file name matches"`
	Snippet string `json:"snippet,omitempty" jsonschema:"the line of text that matches, credentials hidden"`
	Offset  int    `json:"offset,omitempty" jsonschema:"where the match is, for attachment_get"`
}

type attachmentsSearchOutput struct {
	Results  []attachmentHit `json:"results"`
	More     bool            `json:"more" jsonschema:"more files match than the limit allowed"`
	NotHere  int             `json:"not_here" jsonschema:"files searched by name only: their content is not on this device"`
	TooLarge int             `json:"too_large" jsonschema:"files searched by name only: larger than 1 MB"`
}

func attachmentsSearch(ctx context.Context, env *Env, in attachmentsSearchInput) (attachmentsSearchOutput, error) {
	out := attachmentsSearchOutput{Results: []attachmentHit{}}
	n, err := limit(in.Limit)
	if err != nil {
		return out, err
	}
	q := strings.ToLower(strings.TrimSpace(in.Query))
	if q == "" {
		return out, &model.ValidationError{Field: "query", Msg: "empty"}
	}
	list, err := env.C.DB.Attachments(ctx)
	if err != nil {
		return out, err
	}
	var named, inText []attachmentHit
	for i := len(list) - 1; i >= 0; i-- { // newest first
		if err := ctx.Err(); err != nil {
			return out, err
		}
		a := list[i]
		h := attachmentHit{InName: strings.Contains(strings.ToLower(a.Filename), q)}
		if a.Size > maxSearchFile {
			if maybeText(a.MIME) {
				out.TooLarge++
			}
		} else if text, reason, err := textOf(env, a, maxSearchFile); errors.As(err, new(errNotHere)) {
			if maybeText(a.MIME) {
				out.NotHere++
			}
		} else if err != nil {
			return out, err
		} else if reason == "" {
			// The hidden text is searched: a match never tells what a
			// hidden value holds.
			h.Snippet, h.Offset = findLine(secrets.Mask(text).Text, q)
		}
		if !h.InName && h.Snippet == "" {
			continue
		}
		h.ownedAttachment.ID = a.ID
		if h.InName {
			named = append(named, h)
		} else {
			inText = append(inText, h)
		}
	}
	hits := append(named, inText...)
	out.More = len(hits) > n
	for _, h := range hits[:min(n, len(hits))] {
		a, err := env.C.DB.Attachment(ctx, h.ID)
		if errors.Is(err, store.ErrNotFound) {
			continue // deleted meanwhile
		}
		if err != nil {
			return out, err
		}
		if h.ownedAttachment, err = owned(ctx, env, a); err != nil {
			return out, err
		}
		out.Results = append(out.Results, h)
	}
	return out, nil
}

// maybeText leaves out the media types that never hold text, so the counts
// of files not searched say something.
func maybeText(mt string) bool {
	for _, p := range []string{"image/", "audio/", "video/", "model/", "font/", "application/pdf", "application/zip", "application/vnd."} {
		if strings.HasPrefix(mt, p) && !strings.HasPrefix(mt, "image/svg") {
			return false
		}
	}
	return true
}

// findLine returns the first line of text that contains q (in lower case),
// shortened around the match, and the match's offset in characters.
func findLine(text, q string) (string, int) {
	pos := 0
	for _, line := range strings.SplitAfter(text, "\n") {
		low := strings.ToLower(line)
		i := strings.Index(low, q)
		if i < 0 {
			pos += utf8.RuneCountInString(line)
			continue
		}
		at := utf8.RuneCountInString(low[:i])
		r := []rune(strings.TrimRight(line, "\r\n"))
		at = min(at, len(r))
		from, to := max(0, at-80), min(len(r), at+utf8.RuneCountInString(q)+120)
		s := strings.TrimSpace(string(r[from:to]))
		if from > 0 {
			s = "…" + s
		}
		if to < len(r) {
			s += "…"
		}
		return s, pos + at
	}
	return "", 0
}

// --- create

type attachmentCreateInput struct {
	Ref     string `json:"ref" jsonschema:"the item to attach it to: its full ID; a title also works"`
	Name    string `json:"name" jsonschema:"file name with its extension, no folders"`
	Content string `json:"content" jsonschema:"the text of the file"`
	Link    bool   `json:"link,omitempty" jsonschema:"also add a link to it at the end of the item's body"`
}

type attachmentWriteOutput struct {
	ownedAttachment
	Reference string `json:"reference" jsonschema:"the Markdown that shows the file in a body"`
}

func written(ctx context.Context, env *Env, a *model.Attachment) (attachmentWriteOutput, error) {
	o, err := owned(ctx, env, a)
	return attachmentWriteOutput{ownedAttachment: o, Reference: items.Reference(a)}, err
}

func attachmentCreate(ctx context.Context, env *Env, in attachmentCreateInput) (attachmentWriteOutput, error) {
	if secrets.HasPlaceholder(in.Content) {
		return attachmentWriteOutput{}, &model.ValidationError{Field: "content", Msg: "⟦secret n⟧ stands for a hidden value of another file; it cannot be copied here"}
	}
	it, err := env.C.Items.Resolve(ctx, "", in.Ref)
	if err != nil {
		return attachmentWriteOutput{}, err
	}
	if err := plainName(in.Name); err != nil {
		return attachmentWriteOutput{}, err
	}
	a, err := env.C.Items.Attach(ctx, it.ID, in.Name, strings.NewReader(in.Content), in.Link)
	if err != nil {
		return attachmentWriteOutput{}, err
	}
	return written(ctx, env, a)
}

// plainName refuses what items.Attach would cut to its last part.
func plainName(name string) error { return model.ValidateFilename(strings.TrimSpace(name)) }

// --- what a delete or a replacement leaves

// removal says where the old bytes still are.
type removal struct {
	FileRemoved bool     `json:"file_removed" jsonschema:"the old content is gone from this device"`
	SameContent []string `json:"same_content,omitempty" jsonschema:"IDs of other attachments with exactly this content, which keep it"`
	MayRemainIn []string `json:"may_remain_in" jsonschema:"where copies of the old content can still be; tell the user before calling a secret gone, and advise changing a real password"`
}

// removalOf reports on the content a had. sent: the server may have it.
func removalOf(ctx context.Context, env *Env, a *model.Attachment, sent bool) (removal, error) {
	out := removal{MayRemainIn: []string{}}
	same, err := env.C.DB.AttachmentsWithContent(ctx, a.SHA256)
	if err != nil {
		return out, err
	}
	for _, o := range same {
		out.SameContent = append(out.SameContent, o.ID)
	}
	here, err := env.C.Blobs.Has(a.SHA256)
	if err != nil {
		return out, err
	}
	out.FileRemoved = !here
	if here && len(same) == 0 {
		out.MayRemainIn = append(out.MayRemainIn, "this device: until its next sync")
	}
	if sent {
		out.MayRemainIn = append(out.MayRemainIn,
			"the server: until this change syncs and its daily cleanup runs (lifed 0.12 or later)",
			"other devices that downloaded the file: until they sync (Life 0.12 or later)")
	}
	out.MayRemainIn = append(out.MayRemainIn, "backups and exports made before now")
	return out, nil
}

// wasSent reports whether a's content may have reached the server.
func wasSent(ctx context.Context, env *Env, a *model.Attachment) (bool, error) {
	if a.Rev > 0 {
		return true, nil
	}
	ob, err := env.C.DB.Outbox(ctx)
	if err != nil {
		return false, err
	}
	for _, o := range ob {
		if o.Entity == model.EntityAttachment && o.EntityID == a.ID && o.Attempts == 0 && !o.Rejected && o.LastError == "" {
			return false, nil
		}
	}
	return true, nil
}

// --- update

type fileEdit struct {
	Old string `json:"old" jsonschema:"text that occurs exactly once in the file, as attachment_get shows it; may be or hold a placeholder ⟦secret n⟧"`
	New string `json:"new" jsonschema:"its replacement; empty removes it"`
}

type attachmentUpdateInput struct {
	ID      string     `json:"id" jsonschema:"the attachment's full ID, as you read it; refused when the file was changed since (it then has another ID)"`
	Name    string     `json:"name,omitempty" jsonschema:"new file name"`
	Content *string    `json:"content,omitempty" jsonschema:"the whole new text; not with edits. A placeholder ⟦secret n⟧ left in it keeps that value"`
	Edits   []fileEdit `json:"edits,omitempty" jsonschema:"replacements in the text, applied in order"`
}

type attachmentUpdateOutput struct {
	attachmentWriteOutput
	Replaced string `json:"replaced" jsonschema:"the old ID; links and covers that had it have the new one"`
	removal
}

func attachmentUpdate(ctx context.Context, env *Env, in attachmentUpdateInput) (attachmentUpdateOutput, error) {
	var out attachmentUpdateOutput
	if in.Name == "" && in.Content == nil && len(in.Edits) == 0 {
		return out, &model.ValidationError{Field: "update", Msg: "nothing to change"}
	}
	if in.Content != nil && len(in.Edits) > 0 {
		return out, &model.ValidationError{Field: "content", Msg: "give the whole content or edits, not both"}
	}
	a, err := attachment(ctx, env, in.ID)
	if err != nil {
		return out, err
	}
	it, err := env.C.DB.Item(ctx, a.OwnerID)
	if errors.Is(err, store.ErrNotFound) {
		return out, errors.New("the item this file was attached to is deleted; the file can only be deleted")
	}
	if err != nil {
		return out, err
	}
	if items.IsBoard(it) && a.Filename == items.BoardFile {
		return out, errors.New("this file is a whiteboard's drawing; it is changed in the app")
	}
	name := a.Filename
	if in.Name != "" {
		if err := plainName(in.Name); err != nil {
			return out, err
		}
		name = strings.TrimSpace(in.Name)
	}
	var data []byte
	if in.Content == nil && len(in.Edits) == 0 {
		if data, err = readFile(env, a, a.Size); err != nil {
			return out, err
		}
	} else {
		text, reason, err := textOf(env, a, maxTextFile)
		if err != nil {
			return out, err
		}
		if reason != "" {
			return out, fmt.Errorf("the content of %q cannot be changed: %s", a.Filename, reason)
		}
		if text, err = editText(text, in.Content, in.Edits); err != nil {
			return out, err
		}
		data = []byte(text)
	}
	if name == a.Filename && blobs.Sum(data) == a.SHA256 {
		return out, &model.ValidationError{Field: "update", Msg: "nothing to change: the file is like this already"}
	}
	sent, err := wasSent(ctx, env, a)
	if err != nil {
		return out, err
	}
	n, err := env.C.Items.ReplaceAttachment(ctx, a.ID, name, bytes.NewReader(data))
	if err != nil {
		return out, err
	}
	if out.attachmentWriteOutput, err = written(ctx, env, n); err != nil {
		return out, err
	}
	out.Replaced = a.ID
	out.removal, err = removalOf(ctx, env, a, sent)
	return out, err
}

// editText applies the change to text. With a placeholder in it, the change
// is made on the hidden text the model saw, where every placeholder occurs
// once, and the values left are put back.
func editText(text string, whole *string, edits []fileEdit) (string, error) {
	hidden := whole != nil && secrets.HasPlaceholder(*whole)
	for _, e := range edits {
		hidden = hidden || secrets.HasPlaceholder(e.Old) || secrets.HasPlaceholder(e.New)
	}
	m := secrets.Masked{Text: text}
	if hidden {
		m = secrets.Mask(text)
	}
	out := m.Text
	if whole != nil {
		out = *whole
	}
	for i, e := range edits {
		if e.Old == "" {
			return "", &model.ValidationError{Field: "edits", Msg: fmt.Sprintf("edit %d: old is empty", i+1)}
		}
		if n := strings.Count(out, e.Old); n != 1 {
			return "", &model.ValidationError{Field: "edits", Msg: fmt.Sprintf("edit %d: old occurs %d times in the file; it must occur exactly once (give more of the text around it, as attachment_get shows it)", i+1, n)}
		}
		out = strings.Replace(out, e.Old, e.New, 1)
	}
	if !hidden {
		return out, nil
	}
	out, err := m.Unmask(out)
	if err != nil {
		return "", &model.ValidationError{Field: "edits", Msg: err.Error() + "; read the file again"}
	}
	return out, nil
}

// --- delete

type attachmentDeleteInput struct {
	ID string `json:"id" jsonschema:"the attachment's full ID, as you read it; refused when the file was changed since (it then has another ID)"`
}

type attachmentDeleteOutput struct {
	Deleted bool     `json:"deleted"`
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Item    itemRef  `json:"item" jsonschema:"the item it was attached to"`
	LinksIn []string `json:"links_in,omitempty" jsonschema:"IDs of other items that still link to the file and now show it as missing"`
	removal
}

func attachmentDelete(ctx context.Context, env *Env, in attachmentDeleteInput) (attachmentDeleteOutput, error) {
	var out attachmentDeleteOutput
	a, err := attachment(ctx, env, in.ID)
	if err != nil {
		return out, err
	}
	sent, err := wasSent(ctx, env, a)
	if err != nil {
		return out, err
	}
	if err := env.C.Items.RemoveAttachment(ctx, a.ID, true); err != nil {
		return out, err
	}
	out.Deleted, out.ID, out.Name = true, a.ID, a.Filename
	if out.Item, err = owner(ctx, env, a.OwnerID); err != nil {
		return out, err
	}
	still, err := env.C.DB.ItemsNaming(ctx, a.ID)
	if err != nil {
		return out, err
	}
	for _, it := range still {
		if it.ID != a.OwnerID {
			out.LinksIn = append(out.LinksIn, it.ID)
		}
	}
	out.removal, err = removalOf(ctx, env, a, sent)
	return out, err
}

func init() {
	register(Toolset{
		Name:        "attachments",
		Description: "Attachments: the files attached to notes and other items; text files can be read and changed.",
		Tools: []Tool{
			NewTool(Tool{Name: "attachments_list", Title: "List attachments", Access: Read,
				Description: "List the files attached to one item, or of all items, newest first. unreferenced lists the leftovers: files no item links to."},
				attachmentsList),
			NewTool(Tool{Name: "attachments_search", Title: "Search attachments", Access: Read,
				Description: "Find attached files by name and by the text in them, name matches first. " +
					"Only files on this device have their text searched; the counts say how many did not."},
				attachmentsSearch),
			NewTool(Tool{Name: "attachment_get", Title: "Read an attachment", Access: Read,
				Description: "Read an attached file: its details and, for a text file, its text, in parts of at most max_chars characters. " +
					"Values that look like passwords, tokens and keys are shown as placeholders ⟦secret 1⟧, which attachment_update accepts; " +
					"the detection goes by pattern and can miss one."},
				attachmentGet),
			NewTool(Tool{Name: "attachment_create", Title: "Attach a text file", Access: Write,
				Description: "Attach a new text file to an item. Returns its ID and the Markdown that shows it in a body."},
				attachmentCreate),
			NewTool(Tool{Name: "attachment_update", Title: "Change an attachment", Access: Destructive,
				Description: "Change an attached text file (whole content, or exact replacements) or rename any file. The old version is deleted. " +
					"The changed file is a new attachment with a new ID; links and covers that had the old ID get the new one, which also changes the updated value of their items. " +
					"To replace a hidden password, use its placeholder ⟦secret 1⟧ as old: no need to reveal it."},
				attachmentUpdate),
			NewTool(Tool{Name: "attachment_delete", Title: "Delete an attachment", Access: Destructive,
				Description: "Delete an attached file for good, with the links to it in its item's body. Only a backup can bring it back. " +
					"may_remain_in says where copies can still be."},
				attachmentDelete),
		},
	})
}
