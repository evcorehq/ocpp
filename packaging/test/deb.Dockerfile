# A Debian or Ubuntu host with systemd, and the PostgreSQL and the Redis of
# the distribution, to test the .deb.
ARG BASE=debian:13
FROM ${BASE}
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update \
 && apt-get install -y --no-install-recommends curl systemd systemd-sysv \
    postgresql redis-server
CMD ["/sbin/init"]
