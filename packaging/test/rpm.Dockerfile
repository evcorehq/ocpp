# An Enterprise Linux host with systemd and PostgreSQL 19, to test the .rpm.
ARG BASE=rockylinux/rockylinux:9
FROM ${BASE}
RUN dnf install -y "https://download.postgresql.org/pub/repos/yum/reporpms/EL-$(rpm -E %rhel)-$(uname -m)/pgdg-redhat-repo-latest.noarch.rpm" \
 && { dnf module disable -y postgresql || true; } \
 && dnf install -y curl-minimal hostname procps-ng systemd util-linux postgresql19-server \
 && printf '[Unit]\nConditionPathExists=!/var/lib/pgsql/19/data/PG_VERSION\n[Service]\nType=oneshot\nExecStart=/usr/pgsql-19/bin/postgresql-19-setup initdb\n' \
    > /etc/systemd/system/postgresql-19-initdb.service
CMD ["/sbin/init"]
