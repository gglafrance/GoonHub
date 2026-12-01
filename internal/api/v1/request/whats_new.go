package request

// MarkWhatsNewReadRequest is the body of POST /whats-new/read: the keys of the items read
// (changelog entry ids, "announcement:<id>"), or all to mark every unread item.
type MarkWhatsNewReadRequest struct {
	Keys []string `json:"keys"`
	All  bool     `json:"all"`
}

// AnnouncementRequest is the body of POST /announcements and PUT /announcements/:id.
type AnnouncementRequest struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}
