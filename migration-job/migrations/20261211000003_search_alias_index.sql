-- +goose Up
-- A full-text index on handles, so that search finds one by any part of it,
-- as LIKE '%...%' did, without reading every node (graph-grpc-service,
-- search.go: aliasHas). Its ngram parser cuts a handle into pieces of two
-- letters; with stopwords, a piece that is one ("is", "an", "at") would be
-- left out of the index, and isabel not found by "isa". The setting is kept
-- with the index when it is made, and goose runs a migration on one
-- connection, in a transaction, so the SET holds for the ALTER. The first
-- full-text index on a table rebuilds it once.
SET SESSION innodb_ft_enable_stopword = OFF;
ALTER TABLE nodes
    ADD FULLTEXT KEY `ft_alias` (`alias`) WITH PARSER ngram;
SET SESSION innodb_ft_enable_stopword = ON;

-- +goose Down
ALTER TABLE nodes
    DROP KEY `ft_alias`;
