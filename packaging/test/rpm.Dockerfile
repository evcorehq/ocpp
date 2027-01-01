# An Enterprise Linux host with systemd, and the PostgreSQL 16 and the Redis
# of the distribution, to test the .rpm.
ARG BASE=rockylinux/rockylinux:9
FROM ${BASE}
RUN dnf module enable -y postgresql:16 \
 && dnf install -y curl-minimal hostname procps-ng systemd util-linux \
    postgresql-server redis
CMD ["/sbin/init"]
