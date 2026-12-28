# A Debian or Ubuntu host with systemd and PostgreSQL 19 and Redis, to test the .deb.
ARG BASE=debian:13
FROM ${BASE}
ENV DEBIAN_FRONTEND=noninteractive
# PostgreSQL's own repository gives version 19 where the distribution has an
# older one.
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates curl systemd systemd-sysv \
 && { apt-cache show postgresql-19 >/dev/null 2>&1 \
   || { apt-get install -y --no-install-recommends postgresql-common \
     && /usr/share/postgresql-common/pgdg/apt.postgresql.org.sh -y; }; } \
 && apt-get install -y --no-install-recommends postgresql-19 redis-server
CMD ["/sbin/init"]
