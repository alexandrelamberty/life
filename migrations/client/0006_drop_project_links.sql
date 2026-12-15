-- Shared (section 6). A task's project:<id> category is no longer a link to
-- the project (decision 0077): the rows indexDav wrote for it go. Data only,
-- no schema change.
DELETE FROM links WHERE kind = 'project';
