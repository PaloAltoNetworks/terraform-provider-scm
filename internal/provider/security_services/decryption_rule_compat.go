package provider

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/paloaltonetworks/scm-go/generated/security_services"
)

// decryptionRuleRequiredResponseFields mirrors the requiredProperties list in
// the generated scm-go DecryptionRules.UnmarshalJSON method. The live SCM API
// omits several of these properties on decryption rules returned by GET
// requests (for example built-in rules may only contain id, name, folder and
// logging fields), and the generated decoder rejects the response with
// "no value given for required property <field>" before the rule can be read.
var decryptionRuleRequiredResponseFields = []string{
	"action",
	"category",
	"destination",
	"from",
	"name",
	"service",
	"source",
	"source_user",
	"to",
}

// WithDecryptionRuleCompat wraps the security_services client's HTTP transport
// so GET responses for decryption rules tolerate properties that the live API
// omits but the generated scm-go model marks as required. Missing properties
// are filled with JSON null before the SDK decodes the response; the existing
// mappers translate the resulting zero values and nil slices to Terraform null
// values. Wrapping is idempotent.
//
// This workaround can be removed once the scm-go DecryptionRules model marks
// these properties as optional.
func WithDecryptionRuleCompat(client *security_services.APIClient) *security_services.APIClient {
	if client == nil {
		return client
	}
	cfg := client.GetConfig()
	if cfg == nil || cfg.HTTPClient == nil {
		return client
	}
	if _, alreadyWrapped := cfg.HTTPClient.Transport.(*decryptionRuleCompatTransport); alreadyWrapped {
		return client
	}
	cfg.HTTPClient.Transport = &decryptionRuleCompatTransport{Wrapped: cfg.HTTPClient.Transport}
	return client
}

type decryptionRuleCompatTransport struct {
	Wrapped http.RoundTripper
}

func (t *decryptionRuleCompatTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	wrapped := t.Wrapped
	if wrapped == nil {
		wrapped = http.DefaultTransport
	}

	resp, err := wrapped.RoundTrip(req)
	if err != nil || resp == nil {
		return resp, err
	}

	if req.Method != http.MethodGet || resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return resp, nil
	}

	path := strings.TrimSuffix(req.URL.Path, "/")
	isList := strings.HasSuffix(path, "/decryption-rules")
	isSingle := strings.Contains(path, "/decryption-rules/")
	if !isList && !isSingle {
		return resp, nil
	}

	if contentType := resp.Header.Get("Content-Type"); contentType != "" && !strings.Contains(strings.ToLower(contentType), "json") {
		return resp, nil
	}

	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		return nil, err
	}

	normalized, changed, err := normalizeDecryptionRulesResponse(body, isList)
	if err != nil || !changed {
		resp.Body = io.NopCloser(bytes.NewReader(body))
		return resp, nil
	}

	resp.Body = io.NopCloser(bytes.NewReader(normalized))
	resp.ContentLength = int64(len(normalized))
	resp.Header.Set("Content-Length", strconv.Itoa(len(normalized)))
	return resp, nil
}

func normalizeDecryptionRulesResponse(body []byte, isList bool) ([]byte, bool, error) {
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()

	var payload interface{}
	if err := decoder.Decode(&payload); err != nil {
		return nil, false, err
	}

	root, ok := payload.(map[string]interface{})
	if !ok {
		return nil, false, nil
	}

	changed := false
	if isList {
		items, ok := root["data"].([]interface{})
		if !ok {
			return nil, false, nil
		}
		for _, item := range items {
			object, ok := item.(map[string]interface{})
			if !ok {
				continue
			}
			if fillMissingDecryptionRuleRequiredFields(object) {
				changed = true
			}
		}
	} else if fillMissingDecryptionRuleRequiredFields(root) {
		changed = true
	}

	if !changed {
		return nil, false, nil
	}

	normalized, err := json.Marshal(root)
	if err != nil {
		return nil, false, err
	}
	return normalized, true, nil
}

func fillMissingDecryptionRuleRequiredFields(object map[string]interface{}) bool {
	changed := false
	for _, field := range decryptionRuleRequiredResponseFields {
		if _, exists := object[field]; !exists {
			object[field] = nil
			changed = true
		}
	}
	return changed
}
