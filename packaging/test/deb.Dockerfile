# A Debian or Ubuntu host with systemd, to test the .deb files. It keeps the
# package lists: the test installs PostgreSQL and the queue server. The images
# have a policy-rc.d that starts no service, which a real host does not have.
ARG BASE=debian:13
FROM ${BASE}
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates curl \
    systemd systemd-sysv \
 && rm -f /usr/sbin/policy-rc.d
CMD ["/sbin/init"]
