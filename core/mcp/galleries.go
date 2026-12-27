package mcp

import (
	"life/core/model"
	"life/core/store"
)

// The galleries toolset: photos on the website (decision 0132). A
// gallery's body is its photo list, one image line each,
// ![caption](attachment:<id>): captions and order are changed in the body.

var galleryKind = itemKind{Type: model.TypeGallery, One: "gallery", Many: "galleries",
	Fields: webFields + ". The body is the photo list: one line ![caption](attachment:<id>) per photo, in order, with any text between them; " +
		"keep the attachment IDs as they are (photos are added in the app or with life gallery attach)"}

type galleriesListInput struct {
	listCommon
	Status string `json:"status,omitempty" jsonschema:"only galleries in this state: draft, scheduled (published with a later date) or published (on the site)"`
}

func init() {
	register(Toolset{
		Name:        "galleries",
		Description: "Galleries: photos on the user's website, with status (draft, scheduled, published), publish date, summary and cover; the body lists the photos with their captions.",
		Tools: []Tool{
			listTool(galleryKind, "Filter by notebook, tags, title, status or archive state.",
				func(in galleriesListInput, f *store.ItemFilter) error {
					if err := webStatusFilter(in.Status); err != nil {
						return err
					}
					f.Status = in.Status
					return nil
				}),
			searchTool(galleryKind),
			getTool(galleryKind),
			createTool(galleryKind, nil),
			updateTool(galleryKind),
			webSetStatusTool(galleryKind),
			archiveTool(galleryKind),
			notebooksTool,
			tagsTool,
		},
	})
}
