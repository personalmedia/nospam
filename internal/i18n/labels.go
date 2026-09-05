package i18n

// Label translates a stored enumeration value (history status, task type,
// response type, region, category...) into a display label using the key
// label.<kind>.<value>. Unknown values are returned unchanged so nothing is
// ever hidden.
func Label(loc *Loc, kind, value string) string {
	if value == "" {
		return ""
	}
	id := "label." + kind + "." + value
	if !loc.Has(id) {
		return value
	}
	return loc.T(id)
}

// reasonKeys maps the English classification sentences persisted by
// internal/inbox (classifier.go getClassificationReason and friends) to
// catalog keys. The stored text stays English; only display is localized.
var reasonKeys = map[string]string{
	"Email contains link to opt-out form that needs to be filled": "label.reason.form_required",
	"Email requests confirmation via link":                        "label.reason.confirmation",
	"Request appears to have been completed successfully":         "label.reason.success",
	"Request was rejected or additional verification is required": "label.reason.rejected",
	"Request is being processed":                                  "label.reason.pending",
	"Automated response, no action needed":                        "label.reason.auto_reply",
	"Unable to determine response type":                           "label.reason.unknown",
	"Test email from NOSPAM.PM - email configuration verified":    "label.reason.test_email",
	"Email delivery failed - address may be invalid":              "label.reason.bounce",
}

// Reason translates a stored classification reason sentence, falling back to
// the sentence itself when it is not one of the known ones.
func Reason(loc *Loc, sentence string) string {
	if key, ok := reasonKeys[sentence]; ok && loc.Has(key) {
		return loc.T(key)
	}
	return sentence
}
