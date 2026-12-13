# Backup tooling for the production stack: Postgres 16 client tools, age for encryption and
# tzdata for the schedule. Plain Alpine rather than the postgres image: the server and its
# helpers (e.g. gosu) aren't needed here, which keeps known vulnerabilities out.
FROM alpine:3.22
# apk upgrade: take the security fixes published since the base image was built.
RUN apk upgrade --no-cache && apk add --no-cache postgresql16-client age tzdata
COPY backup.sh restore-test.sh /usr/local/bin/
RUN chmod +x /usr/local/bin/backup.sh /usr/local/bin/restore-test.sh
