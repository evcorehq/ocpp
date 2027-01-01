#!/bin/sh
# Runs at the end of the whole rpm transaction, so PostgreSQL is there when the
# same command installs it.

# In place of the package ocpp, this is a new install: rpm removes ocpp after the
# script postinstall.sh, and its removal stops the engine and deletes this file.
if [ ! -e /var/lib/ocpp/installed ]; then
  mkdir -p /var/lib/ocpp
  : >/var/lib/ocpp/installed
  : >/var/lib/ocpp/setup-pending
fi
ocpp-ctl reconfigure --install
