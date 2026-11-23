-- Shared (section 6). Backlinks query links by dst_ref; filtering items by
-- notebook queries items by collection_id.
CREATE INDEX links_dst ON links(dst_ref);
CREATE INDEX items_collection ON items(collection_id);
