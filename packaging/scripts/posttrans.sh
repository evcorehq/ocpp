#!/bin/sh
# Runs at the end of the whole rpm transaction, so PostgreSQL is there when the
# same command installs it.
ocpp-setup --install
