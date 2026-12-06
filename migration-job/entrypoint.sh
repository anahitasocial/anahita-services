#!/bin/bash
set -e  # Exit immediately if a command fails

# Set Goose environment variables
export GOOSE_DRIVER=mysql
export GOOSE_DBSTRING="$MYSQL_USER:$MYSQL_PASSWORD@tcp($MYSQL_HOST:3306)/$MYSQL_DATABASE?parseTime=true"

# TLS to MySQL, decided as the services decide it (anahita-libs/data):
# MYSQL_TLS on or off; unset, on unless ENV is dev or unset. The server is
# checked against MYSQL_TLS_CA, the installation's authority by default.
# goose takes it in -certfile: it drops any tls= from its DSN.
case "$(echo "${MYSQL_TLS:-}" | tr '[:upper:]' '[:lower:]')" in
    on) mysql_tls=on ;;
    off) mysql_tls=off ;;
    "") if [ -n "${ENV:-}" ] && [ "$ENV" != dev ]; then mysql_tls=on; else mysql_tls=off; fi ;;
    *) echo "MYSQL_TLS must be on or off, not $MYSQL_TLS" >&2; exit 1 ;;
esac
MYSQL_TLS_FLAGS=()
GOOSE_TLS_FLAGS=()
if [ "$mysql_tls" = on ]; then
    ca="${MYSQL_TLS_CA:-/run/secrets/grpc/ca.crt}"
    if [ ! -r "$ca" ]; then
        echo "MYSQL_TLS is on, and the authority $ca cannot be read (set MYSQL_TLS_CA, or MYSQL_TLS=off)" >&2
        exit 1
    fi
    MYSQL_TLS_FLAGS=(--ssl --ssl-ca="$ca" --ssl-verify-server-cert)
    GOOSE_TLS_FLAGS=(-certfile "$ca")
    echo "MySQL over TLS, checked against $ca."
fi

# stamp_migrations records every migration as already applied.
#
# schema/init.sql and legacy/upgrade.sql both produce the whole schema, every
# migration under ./migrations included: they are kept in step by hand, and
# make schema_test checks that the two agree. Without the stamp, the next
# start of the same database would find tables and no legacy ones, and run
# every migration against a schema that already has it.
#
# Goose has no baseline or stamp command, so the version rows are written
# directly. The table definition matches the one goose creates for MySQL; the
# WHERE NOT EXISTS makes this safe to run against a table that already has rows.
stamp_migrations() {
    echo "Recording the schema as current so goose does not replay it..."

    mysql "${MYSQL_TLS_FLAGS[@]}" -h "$MYSQL_HOST" -P 3306 -u "$MYSQL_USER" -p"$MYSQL_PASSWORD" "$MYSQL_DATABASE" <<'SQL'
CREATE TABLE IF NOT EXISTS goose_db_version (
    id serial NOT NULL,
    version_id bigint NOT NULL,
    is_applied boolean NOT NULL,
    tstamp timestamp NULL DEFAULT now(),
    PRIMARY KEY(id)
);
SQL

    # Version 0 is goose's own baseline row, then one per migration file. The
    # version id is the numeric prefix of the filename, which is how goose
    # identifies a migration.
    local versions="0"
    for file in ./migrations/*.sql; do
        [ -e "$file" ] || continue
        versions="$versions $(basename "$file" | cut -d_ -f1)"
    done

    for version in $versions; do
        mysql "${MYSQL_TLS_FLAGS[@]}" -h "$MYSQL_HOST" -P 3306 -u "$MYSQL_USER" -p"$MYSQL_PASSWORD" "$MYSQL_DATABASE" -e "
            INSERT INTO goose_db_version (version_id, is_applied)
            SELECT $version, 1 FROM DUAL
            WHERE NOT EXISTS (
                SELECT 1 FROM goose_db_version WHERE version_id = $version
            );"
    done

    echo "Recorded $(echo "$versions" | wc -w | tr -d ' ') migration versions."
}

echo "Checking database migration status..."

# Wait for MySQL to be ready
echo "Waiting for MySQL to be available..."
until mysql "${MYSQL_TLS_FLAGS[@]}" -h "$MYSQL_HOST" -P 3306 -u "$MYSQL_USER" -p"$MYSQL_PASSWORD" -e "SELECT 1" &>/dev/null; do
  sleep 2
  echo "Still waiting for MySQL..."
done

echo "MySQL is ready. Proceeding with migration..."

# Check if the database is empty (no tables at all)
TABLE_COUNT=$(mysql "${MYSQL_TLS_FLAGS[@]}" -h "$MYSQL_HOST" -P 3306 -u "$MYSQL_USER" -p"$MYSQL_PASSWORD" -D "$MYSQL_DATABASE" -se "
SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = '$MYSQL_DATABASE';")

TABLE_COUNT=${TABLE_COUNT//[^0-9]/}  # Trim non-numeric chars

if [[ -z "$TABLE_COUNT" || "$TABLE_COUNT" -eq 0 ]]; then
    echo "No tables found. Running initial schema setup..."
    mysql "${MYSQL_TLS_FLAGS[@]}" -h "$MYSQL_HOST" -P 3306 -u "$MYSQL_USER" -p"$MYSQL_PASSWORD" "$MYSQL_DATABASE" < ./schema/init.sql
    echo "Initial schema setup completed."
    stamp_migrations
    exit 0
fi

# Check if legacy tables exist
LEGACY_TABLES=$(mysql "${MYSQL_TLS_FLAGS[@]}" -h "$MYSQL_HOST" -P 3306 -u "$MYSQL_USER" -p"$MYSQL_PASSWORD" -D "$MYSQL_DATABASE" -se "
SELECT COUNT(*) FROM information_schema.tables
WHERE table_schema = '$MYSQL_DATABASE'
AND (table_name LIKE '%_edges' OR table_name LIKE '%_nodes');")

LEGACY_TABLES=${LEGACY_TABLES//[^0-9]/}

if [[ -n "$LEGACY_TABLES" && "$LEGACY_TABLES" -gt 0 ]]; then
    echo "Legacy tables detected. Running legacy schema upgrade..."
    mysql "${MYSQL_TLS_FLAGS[@]}" -h "$MYSQL_HOST" -P 3306 -u "$MYSQL_USER" -p"$MYSQL_PASSWORD" "$MYSQL_DATABASE" < ./legacy/upgrade.sql
    echo "Legacy schema upgrade completed."
    stamp_migrations
    exit 0
fi

# If there are tables but no legacy tables, proceed with Goose migrations.
#
# The migrations up to 20261122000001 were folded into schema/init.sql and
# legacy/upgrade.sql on 2026-10-17 (roadmap row 27), and their files are
# gone. A database that ran them still has their version rows; they are
# taken out, so goose sees only its baseline and what was written since. A
# database older than the last of them has no way forward from here: it is
# upgraded with the release before.
#
# Only theirs: a version with a file in ./migrations is one written since,
# whatever its number, and is kept. The folded ones were numbered as far as
# 20261122000001, ahead of the dates they were written, and the first
# migrations written after (2026-10-19) were numbered by their real date,
# inside that range: their versions were taken out on every start, so they
# ran again, and the first, which empties the notifications, emptied them
# again each time (roadmap row 97).
echo "Tables found but no legacy tables. Proceeding with Goose migrations..."
kept="0"
for file in ./migrations/*.sql; do
    [ -e "$file" ] || continue
    kept="$kept, $(basename "$file" | cut -d_ -f1)"
done
mysql "${MYSQL_TLS_FLAGS[@]}" -h "$MYSQL_HOST" -P 3306 -u "$MYSQL_USER" -p"$MYSQL_PASSWORD" "$MYSQL_DATABASE" -e "
    DELETE FROM goose_db_version
    WHERE version_id BETWEEN 1 AND 20261122000001
        AND version_id NOT IN ($kept);"
goose "${GOOSE_TLS_FLAGS[@]}" -dir ./migrations up
echo "Goose migrations completed."
