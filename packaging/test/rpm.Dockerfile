# An Enterprise Linux host with systemd and PostgreSQL 19 and Redis, to
# test the .rpm.
ARG BASE=rockylinux/rockylinux:9
FROM ${BASE}
RUN dnf install -y "https://download.postgresql.org/pub/repos/yum/reporpms/EL-$(rpm -E %rhel)-$(uname -m)/pgdg-redhat-repo-latest.noarch.rpm" \
 && { dnf module disable -y postgresql || true; } \
 && dnf install -y curl-minimal hostname procps-ng systemd util-linux postgresql19-server redis
CMD ["/sbin/init"]
