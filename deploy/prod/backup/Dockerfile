# Backup tooling for the production stack: Postgres client tools plus age for encryption.
FROM postgres:16-alpine
RUN apk add --no-cache age
COPY backup.sh restore-test.sh /usr/local/bin/
RUN chmod +x /usr/local/bin/backup.sh /usr/local/bin/restore-test.sh
