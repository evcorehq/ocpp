#!/usr/bin/env bats

# Tests of the functions of packaging/scripts/ocpp-ctl.sh that read the
# settings. systemd reads the same file for the services (EnvironmentFile in
# systemd.exec(5)), so both must see the same values.

setup() {
  package="${BATS_TEST_DIRNAME}/../packaging"
  # The part above the first command holds only names and functions.
  sed '/^command=/,$d' "${package}/scripts/ocpp-ctl.sh" \
    > "${BATS_TEST_TMPDIR}/functions.sh"
  # shellcheck disable=SC1091 # setup writes the file.
  source "${BATS_TEST_TMPDIR}/functions.sh"
  set +u
  settings="${BATS_TEST_TMPDIR}/ocpp.env"
  template="${package}/ocpp.env"
  cp "${template}" "${settings}"
}

@test "setting reads a value as systemd does" {
  for line in 'NAME="a b"' "NAME='a b'" 'NAME=a b' 'NAME="a b"  ' \
    ' NAME = "a b"' $'NAME="old"\nNAME="a b"' $'NAME="a b"\n#NAME="c"'; do
    echo "${line}" > "${settings}"
    [ "$(setting NAME "${settings}")" = "a b" ]
  done
}

@test "setting keeps the characters of an address" {
  address='postgres:///ocpp?host=/run/x&user=a="b"'
  echo "NAME='${address}'" > "${settings}"
  [ "$(setting NAME "${settings}")" = "${address}" ]
}

@test "is_default knows the value of the package" {
  is_default OCPP_DATABASE_URL
  is_default OCPP_QUEUE_URL
}

@test "is_default sees a later line with another address" {
  echo 'OCPP_DATABASE_URL="postgres://u:p@db.example.com/ocpp"' >> "${settings}"
  run is_default OCPP_DATABASE_URL
  [ "${status}" -ne 0 ]
}

@test "is_default is false for a setting that somebody removed" {
  sed -i.old '/^OCPP_QUEUE_URL=/d' "${settings}"
  run is_default OCPP_QUEUE_URL
  [ "${status}" -ne 0 ]
}

@test "services follows the size of the install" {
  [ "$(services)" = ocpp.service ]
  echo 'OCPP_QUEUE_URL="unix:///run/ocpp-queue/queue.sock"' >> "${settings}"
  [ "$(services)" = "ocpp-queue.service ocpp.service ocpp-gateway.service" ]
  echo 'OCPP_QUEUE_URL="redis://queue.example.com:6379"' >> "${settings}"
  [ "$(services)" = "ocpp.service ocpp-gateway.service" ]
}

@test "an unknown command is an error" {
  run sh "${package}/scripts/ocpp-ctl.sh" configure
  [ "${status}" -eq 2 ]
  [[ "${output}" == *"reconfigure"* ]]
}
