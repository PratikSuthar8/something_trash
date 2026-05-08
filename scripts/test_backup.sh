#!/bin/bash
set -e
BACKUP_FILE=$(ls -t backup-*.sql.gz 2>/dev/null | head -1)
if [ -z "$BACKUP_FILE" ]; then
    echo "No backup file found"
    exit 1
fi
# Create a temporary database
DB_NAME="innowebix_restore_test_$(date +%s)"
psql -h localhost -U postgres -c "CREATE DATABASE $DB_NAME"
# Restore into it
gunzip -c "$BACKUP_FILE" | psql -h localhost -U postgres -d "$DB_NAME"
# Verify a known table exists
TABLE_COUNT=$(psql -h localhost -U postgres -d "$DB_NAME" -t -c "SELECT count(*) FROM core.module;")
if [ "$TABLE_COUNT" -gt 0 ]; then
    echo "Backup verification successful"
else
    echo "Backup verification failed"
    psql -h localhost -U postgres -c "DROP DATABASE $DB_NAME"
    exit 1
fi
psql -h localhost -U postgres -c "DROP DATABASE $DB_NAME"
echo "Restore test passed"
