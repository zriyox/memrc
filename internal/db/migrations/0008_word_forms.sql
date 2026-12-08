-- "deploying" finds "deployed". Whatever was indexed is indexed again the next
-- time memrc runs.
DROP TABLE memory_fts;
CREATE VIRTUAL TABLE memory_fts USING fts5(title, summary, body, content='', contentless_delete=1, tokenize='porter unicode61');
