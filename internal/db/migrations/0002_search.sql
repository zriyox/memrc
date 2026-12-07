-- Only the index is kept, not a second copy of the text. rowid is memory.num,
-- and memrc splits the words before they get here.
CREATE VIRTUAL TABLE memory_fts USING fts5(title, summary, body, content='', contentless_delete=1, tokenize='unicode61');
