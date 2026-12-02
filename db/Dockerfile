# Postgres für Manduo: legt beim ersten Start die Anwendungsrolle ohne BYPASSRLS an.
FROM postgres:18-alpine@sha256:0115267ab5a509022df9319c77be365cef335adb71556c75f60f5360ee247e71
COPY 10-app-role.sh /docker-entrypoint-initdb.d/10-app-role.sh
