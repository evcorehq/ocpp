//go:build !unit && !functional

package main

const (
	requestStart = "RequestStartTransaction"
	acceptedConf = `{"status":"Accepted"}`
	hash16       = `{"hashAlgorithm":"SHA256","issuerNameHash":"aa",` +
		`"issuerKeyHash":"bb","serialNumber":"c"}`
	tag16 = `{"idToken":"TAG1","type":"Central"}`
)

// station16 is a station of OCPP 1.6 with one transaction. The engine gives
// the first transaction the id 1.
func station16() speaker {
	return speaker{
		commands: commands16(),
		reports: []string{
			`[2,"boot","BootNotification",{"chargePointVendor":"V",` +
				`"chargePointModel":"M"}]`,
			`[2,"status","StatusNotification",{"connectorId":1,` +
				`"errorCode":"NoError","status":"Available"}]`,
			`[2,"start","StartTransaction",{"connectorId":1,"idTag":"TAG1",` +
				`"meterStart":0,"timestamp":"2026-12-29T10:00:00Z"}]`,
		},
		subprotocol: restartVersion,
		transaction: "1", transactionID: `"transactionId":1`,
		hasVariables: false,
		renamed: map[string]string{
			requestStart:             "RemoteStartTransaction",
			"RequestStopTransaction": "RemoteStopTransaction",
		},
	}
}

// pemText is a JSON string with a certificate in PEM format. Its content is an
// empty ASN.1 sequence, because the engine does not read it.
const pemText = `"-----BEGIN CERTIFICATE-----\nMAA=\n` +
	`-----END CERTIFICATE-----\n"`

// commands16 has a request of each command that OCPP 1.6 has (chapter 5 and
// the Security Whitepaper), and the answer of the station.
//
//nolint:funlen,revive // one entry for each command
func commands16() map[string]restCommand {
	return map[string]restCommand{
		"CancelReservation": {`{"reservationId":7}`, acceptedConf},
		"CertificateSigned": {
			`{"certificateChain":` + pemText + `}`, acceptedConf,
		},
		"ChangeAvailability": {
			`{"operationalStatus":"Operative"}`, acceptedConf,
		},
		"ChangeConfiguration": {
			`{"key":"HeartbeatInterval","value":"60"}`, acceptedConf,
		},
		"ClearCache":           {emptyBody, acceptedConf},
		"ClearChargingProfile": {`{"chargingProfileId":7}`, acceptedConf},
		"DataTransfer":         {`{"vendorId":"v"}`, acceptedConf},
		"DeleteCertificate": {
			`{"certificateHashData":` + hash16 + `}`, acceptedConf,
		},
		"GetCompositeSchedule": {
			`{"evseId":1,"duration":600}`,
			`{"status":"Accepted","connectorId":1,` +
				`"scheduleStart":"2026-12-29T10:00:00Z","chargingSchedule":` +
				`{"duration":600,"chargingRateUnit":"A",` +
				`"chargingSchedulePeriod":[{"startPeriod":0,"limit":16}]}}`,
		},
		"GetConfiguration": {
			`{"key":["A","B"]}`,
			`{"configurationKey":[{"key":"A","readonly":false,"value":"1"}],` +
				`"unknownKey":["B"]}`,
		},
		"GetDiagnostics": {`{"location":"ftp://x"}`, `{"fileName":"log"}`},
		"GetInstalledCertificateIds": {
			`{"certificateType":["CSMSRootCertificate"]}`,
			`{"status":"Accepted","certificateHashData":[` + hash16 + `]}`,
		},
		"GetLocalListVersion": {emptyBody, `{"listVersion":3}`},
		"GetLog": {
			`{"log":{"remoteLocation":"ftp://x"},"logType":"SecurityLog",` +
				`"requestId":4}`,
			`{"status":"Accepted","filename":"log"}`,
		},
		"InstallCertificate": {
			`{"certificateType":"ManufacturerRootCertificate",` +
				`"certificate":` + pemText + `}`,
			acceptedConf,
		},
		requestStart: {
			`{"evseId":1,"remoteStartId":9,"idToken":` + tag16 + `}`,
			acceptedConf,
		},
		"RequestStopTransaction": {`{"transactionId":"1"}`, acceptedConf},
		"ReserveNow": {
			`{"id":7,"expiryDateTime":"2026-12-29T10:00:00Z","idToken":` +
				tag16 + `}`,
			acceptedConf,
		},
		"Reset": {`{"type":"Immediate"}`, acceptedConf},
		"SendLocalList": {
			`{"versionNumber":4,"updateType":"Differential"}`, acceptedConf,
		},
		"SetChargingProfile": {
			`{"evseId":1,"chargingProfile":{"id":1,"stackLevel":0,` +
				`"chargingProfilePurpose":"TxDefaultProfile",` +
				`"chargingProfileKind":"Relative","chargingSchedule":[` +
				`{"id":3,"chargingRateUnit":"A","chargingSchedulePeriod":` +
				`[{"startPeriod":0,"limit":16.5}]}]}}`,
			acceptedConf,
		},
		"TriggerMessage": {
			`{"requestedMessage":"MeterValues","evse":{"id":1}}`, acceptedConf,
		},
		"UnlockConnector": {
			`{"evseId":1,"connectorId":1}`, `{"status":"Unlocked"}`,
		},
		"UpdateFirmware": {
			`{"requestId":8,"firmware":{"location":"ftp://x",` +
				`"retrieveDateTime":"2026-12-29T10:00:00Z"}}`,
			emptyBody,
		},
	}
}

// legal2 has the commands whose sample with every field breaks a rule of OCPP
// 2.x. The rule is next to each request.
func legal2() map[string]string {
	const (
		schedule = `"chargingSchedule":[{"id":1,"chargingRateUnit":"A",` +
			`"chargingSchedulePeriod":[{"startPeriod":0,"limit":16}]}]`
		tariff = `"tariff":{"tariffId":"T1","currency":"EUR"}`
	)

	return map[string]string{
		// The currency is a code of ISO 4217 (Datatypes, section 2.104 of OCPP
		// 2.1).
		"ChangeTransactionTariff": `{"transactionId":"id1",` + tariff + `}`,
		// Either an id or criteria (K10.FR.02).
		"ClearChargingProfile": `{"chargingProfileId":1}`,
		// Only one way to name the customer (N09.FR.09).
		"CustomerInformation": `{"requestId":1,"report":true,"clear":false,` +
			`"customerIdentifier":"C1"}`,
		// No transactionId in the profile (F01.FR.11).
		requestStart: `{"evseId":1,"remoteStartId":9,` +
			`"idToken":{"idToken":"TAG1","type":"Central"},` +
			`"chargingProfile":{"id":1,"stackLevel":0,` +
			`"chargingProfilePurpose":"TxProfile",` +
			`"chargingProfileKind":"Relative",` + schedule + `}}`,
		// A language is a tag of RFC 5646 (C01.FR.17).
		"SendLocalList": `{"versionNumber":1,"updateType":"Full",` +
			`"localAuthorizationList":[{"idToken":{"idToken":"TAG1",` +
			`"type":"Central"},"idTokenInfo":{"status":"Accepted",` +
			`"language1":"en-US"}}]}`,
		// The first period starts at 0 (K01.FR.31).
		"SetChargingProfile": `{"evseId":1,"chargingProfile":{"id":1,` +
			`"stackLevel":0,"chargingProfilePurpose":"TxDefaultProfile",` +
			`"chargingProfileKind":"Relative",` + schedule + `}}`,
		// Only the control of its type (R04.FR.16).
		"SetDERControl": `{"isDefault":true,"controlId":"C1",` +
			`"controlType":"Gradients",` +
			`"gradient":{"priority":1,"gradient":1,"softGradient":1}}`,
		"SetDefaultTariff": `{"evseId":1,` + tariff + `}`,
		// A language is a tag of RFC 5646 (O01.FR.17).
		"SetDisplayMessage": `{"message":{"id":1,"priority":"AlwaysFront",` +
			`"message":{"format":"UTF8","language":"en-US",` +
			`"content":"Hi"}}}`,
		// The password has at least 16 characters (A00.FR.205). OCPP 2.0.1
		// requires ocppVersion.
		"SetNetworkProfile": `{"configurationSlot":1,"connectionData":{` +
			`"ocppInterface":"Wired0","ocppTransport":"JSON",` +
			`"messageTimeout":30,"ocppCsmsUrl":"wss://csms.example.com",` +
			`"ocppVersion":"OCPP20","securityProfile":2}}`,
	}
}
