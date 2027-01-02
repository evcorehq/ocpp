//go:build !unit && !integration

package command_test

// command16 is a command and the messages that an OCPP 1.6 station gets and
// answers.
type command16 struct {
	// method and request are the request of the API.
	method, request string
	// action and payload are the CALL.
	action, payload string
	// conf is the payload of the CALLRESULT.
	conf string
	// response is the response of the API.
	response string
	// omitted holds the fields that the CALL has no place for.
	omitted []string
}

const (
	// noFields is a message without a field.
	noFields            = `{}`
	changeConfiguration = "ChangeConfiguration"
	getConfiguration    = "GetConfiguration"
	getDiagnostics      = "GetDiagnostics"
	setChargingProfile  = "SetChargingProfile"
	triggerMessage      = "TriggerMessage"
	updateFirmware      = "UpdateFirmware"

	hash = `{"hashAlgorithm":"SHA256","issuerNameHash":"aa",` +
		`"issuerKeyHash":"bb","serialNumber":"c"}`
	moment = `"2026-12-29T10:00:00Z"`
	// download is where a firmware comes from, in the form of the API.
	download = `"location":"ftp://x","retrieveDateTime":` + moment
	signed   = `{` + download +
		`,"signingCertificate":` + pemText + `,"signature":"c2ln"}`
)

// pemText is a JSON string with a certificate in PEM format. Its content is an
// empty ASN.1 sequence, because the engine does not read it.
const pemText = `"-----BEGIN CERTIFICATE-----\nMAA=\n` +
	`-----END CERTIFICATE-----\n"`

// commands16 has each operation of OCPP 1.6 (chapter 5) and of the Security
// Whitepaper that the Central System starts.
func commands16() []command16 {
	return append(chapter5(), securityWhitepaper()...)
}

//nolint:funlen,revive // one entry for each operation
func chapter5() []command16 {
	const (
		tag       = `{"idToken":"A","type":"Central"}`
		tagType   = "idToken.type"
		reference = `{"reservationId":7}`
		setting   = `{"key":"HeartbeatInterval","value":"60"}`
	)

	return []command16{
		{
			"CancelReservation", reference,
			"CancelReservation", reference, accepted, accepted, nil,
		},
		{
			"ChangeAvailability", `{"operationalStatus":"Inoperative"}`,
			"ChangeAvailability", `{"connectorId":0,"type":"Inoperative"}`,
			`{"status":"Scheduled"}`, `{"status":"Scheduled"}`, nil,
		},
		{
			changeConfiguration, setting, changeConfiguration, setting,
			`{"status":"RebootRequired"}`, `{"status":"RebootRequired"}`, nil,
		},
		{
			"ClearCache",
			noFields,
			"ClearCache",
			noFields,
			accepted,
			accepted,
			nil,
		},
		{
			"ClearChargingProfile", `{"chargingProfileId":7}`,
			"ClearChargingProfile", `{"id":7}`,
			`{"status":"Unknown"}`, `{"status":"Unknown"}`, nil,
		},
		{
			"DataTransfer", `{"vendorId":"v","data":"text"}`,
			"DataTransfer", `{"vendorId":"v","data":"text"}`,
			`{"status":"Accepted","data":"ok"}`,
			`{"status":"Accepted","data":"ok"}`, nil,
		},
		{
			"GetCompositeSchedule",
			`{"evseId":1,"duration":600}`,
			"GetCompositeSchedule",
			`{"connectorId":1,"duration":600}`,
			`{"status":"Accepted","connectorId":1,"scheduleStart":` + moment +
				`,"chargingSchedule":{"duration":600,"chargingRateUnit":"A",` +
				`"chargingSchedulePeriod":[{"startPeriod":0,"limit":16}]}}`,
			`{"status":"Accepted","schedule":{"evseId":1,"scheduleStart":` + moment +
				`,"duration":600,"chargingRateUnit":"A",` +
				`"chargingSchedulePeriod":[{"startPeriod":0,"limit":16}]}}`,
			nil,
		},
		{
			getConfiguration, `{"key":["A","B"]}`,
			getConfiguration, `{"key":["A","B"]}`,
			`{"configurationKey":[{"key":"A","readonly":false,"value":"1"}],` +
				`"unknownKey":["B"]}`,
			`{"configurationKey":[{"key":"A","readonly":false,"value":"1"}],` +
				`"unknownKey":["B"]}`,
			nil,
		},
		{
			getDiagnostics, `{"location":"ftp://x"}`,
			getDiagnostics, `{"location":"ftp://x"}`,
			`{"fileName":"log"}`, `{"fileName":"log"}`, nil,
		},
		{
			"GetLocalListVersion", noFields, "GetLocalListVersion", noFields,
			`{"listVersion":3}`, `{"versionNumber":3}`, nil,
		},
		{
			"RequestStartTransaction",
			`{"evseId":1,"remoteStartId":9,"idToken":` + tag + `}`,
			"RemoteStartTransaction", `{"connectorId":1,"idTag":"A"}`,
			accepted, accepted,
			[]string{tagType, "remoteStartId"},
		},
		{
			"RequestStopTransaction", `{"transactionId":"42"}`,
			"RemoteStopTransaction", `{"transactionId":42}`,
			accepted, accepted, nil,
		},
		{
			"ReserveNow",
			`{"id":7,"expiryDateTime":` + moment + `,"idToken":` + tag + `}`,
			"ReserveNow",
			`{"connectorId":0,"expiryDate":` + moment +
				`,"idTag":"A","reservationId":7}`,
			`{"status":"Occupied"}`, `{"status":"Occupied"}`,
			[]string{tagType},
		},
		{
			reset, `{"type":"Immediate"}`,
			reset, `{"type":"Soft"}`, accepted, accepted, nil,
		},
		{
			"SendLocalList", `{"versionNumber":4,"updateType":"Differential"}`,
			"SendLocalList", `{"listVersion":4,"updateType":"Differential"}`,
			accepted, accepted, nil,
		},
		{
			setChargingProfile,
			`{"evseId":1,"chargingProfile":{"id":1,"stackLevel":0,` +
				`"chargingProfilePurpose":"TxDefaultProfile",` +
				`"chargingProfileKind":"Relative","chargingSchedule":[` +
				`{"id":3,"chargingRateUnit":"A","chargingSchedulePeriod":` +
				`[{"startPeriod":0,"limit":16.5}]}]}}`,
			setChargingProfile,
			`{"connectorId":1,"csChargingProfiles":{"chargingProfileId":1,` +
				`"stackLevel":0,"chargingProfilePurpose":"TxDefaultProfile",` +
				`"chargingProfileKind":"Relative","chargingSchedule":` +
				`{"chargingRateUnit":"A","chargingSchedulePeriod":` +
				`[{"startPeriod":0,"limit":16.5}]}}}`,
			accepted, accepted,
			[]string{"chargingProfile.chargingSchedule[0].id"},
		},
		{
			triggerMessage,
			`{"requestedMessage":"MeterValues","evse":{"id":1}}`,
			triggerMessage,
			`{"connectorId":1,"requestedMessage":"MeterValues"}`,
			accepted, accepted, nil,
		},
		{
			"UnlockConnector", `{"evseId":2,"connectorId":1}`,
			"UnlockConnector", `{"connectorId":2}`,
			`{"status":"Unlocked"}`, `{"status":"Unlocked"}`, nil,
		},
		{
			updateFirmware,
			`{"requestId":8,"firmware":{` + download + `}}`,
			updateFirmware,
			`{"location":"ftp://x","retrieveDate":` + moment + `}`,
			noFields,
			noFields,
			[]string{"requestId"},
		},
	}
}

func securityWhitepaper() []command16 {
	const (
		certificate = `{"certificateChain":` + pemText + `}`
		install     = `{"certificateType":"ManufacturerRootCertificate",` +
			`"certificate":` + pemText + `}`
		getLog = `{"log":{"remoteLocation":"ftp://x"},` +
			`"logType":"SecurityLog","requestId":4}`
	)

	return []command16{
		{
			"CertificateSigned", certificate,
			"CertificateSigned", certificate, accepted, accepted, nil,
		},
		{
			"DeleteCertificate", `{"certificateHashData":` + hash + `}`,
			"DeleteCertificate", `{"certificateHashData":` + hash + `}`,
			`{"status":"NotFound"}`, `{"status":"NotFound"}`, nil,
		},
		{
			triggerMessage, `{"requestedMessage":"LogStatusNotification"}`,
			"ExtendedTriggerMessage",
			`{"requestedMessage":"LogStatusNotification"}`,
			accepted, accepted, nil,
		},
		{
			"GetInstalledCertificateIds",
			`{"certificateType":["CSMSRootCertificate"]}`,
			"GetInstalledCertificateIds",
			`{"certificateType":"CentralSystemRootCertificate"}`,
			`{"status":"Accepted","certificateHashData":[` + hash + `]}`,
			`{"status":"Accepted","certificateHashDataChain":[{` +
				`"certificateType":"CSMSRootCertificate",` +
				`"certificateHashData":` + hash + `}]}`,
			nil,
		},
		{
			"GetLog", getLog, "GetLog", getLog,
			`{"status":"Accepted","filename":"log"}`,
			`{"status":"Accepted","filename":"log"}`, nil,
		},
		{
			"InstallCertificate", install, "InstallCertificate", install,
			accepted, accepted, nil,
		},
		{
			updateFirmware, `{"requestId":8,"firmware":` + signed + `}`,
			"SignedUpdateFirmware",
			`{"requestId":8,"firmware":` + signed + `}`,
			accepted, accepted, nil,
		},
	}
}
