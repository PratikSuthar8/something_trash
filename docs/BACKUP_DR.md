# Backup & Disaster Recovery
## Daily Backup
pg_dump -h localhost -U postgres innowebix | gzip > backup-$(date +%Y%m%d).sql.gz
## Restore
gunzip -c backup-YYYYMMDD.sql.gz | psql -h localhost -U postgres innowebix
## Recommended: continuous WAL archiving with pgBackRest or wal-g
