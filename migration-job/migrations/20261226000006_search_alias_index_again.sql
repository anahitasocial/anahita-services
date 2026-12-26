-- +goose Up
-- The full-text index on handles made again, with no stopwords
-- (20261211000003). Adding a column to nodes rebuilds the table, the
-- index with it, and 20261223000002 did so with stopwords on: every piece
-- of two letters with an "a" or an "i" in it was left out, and "alice"
-- was looked for as "ce". The server keeps stopwords off now
-- (innodb_ft_enable_stopword, docs/deploying.md), so that a rebuild keeps
-- them out; this makes the index right where it was rebuilt before.
SET SESSION innodb_ft_enable_stopword = OFF;
ALTER TABLE nodes
    DROP KEY `ft_alias`;
ALTER TABLE nodes
    ADD FULLTEXT KEY `ft_alias` (`alias`) WITH PARSER ngram;
SET SESSION innodb_ft_enable_stopword = ON;

-- +goose Down
-- Nothing: the index is the same, made right.
SELECT 1;
