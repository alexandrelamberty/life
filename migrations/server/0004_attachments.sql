-- Shared (section 6, decision 0032). An item's attachments are listed by
-- owner; the bytes are found by hash, and the server's cleanup of unused
-- files asks whether a live row still names a hash.
CREATE INDEX attachments_owner ON attachments(owner_id);
CREATE INDEX attachments_sha256 ON attachments(sha256);
