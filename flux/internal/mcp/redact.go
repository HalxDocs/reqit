package mcp

import (
	"encoding/json"
	"strings"

	"flux/internal/models"
)

// Secrets must never cross the MCP boundary by default: the peer is often a
// cloud model, and whatever it receives can be logged outside reqit's
// control. Read tools mask credential fields; includeSecrets opts back in.
const redactedValue = "«redacted»"

var sensitiveHeaderKeys = []string{
	"authorization", "cookie", "x-api-key", "api-key", "apikey",
	"proxy-authorization",
}

func isSensitiveName(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	n = strings.NewReplacer("_", "", "-", "").Replace(n)
	for _, s := range sensitiveHeaderKeys {
		if strings.ReplaceAll(s, "-", "") == n {
			return true
		}
	}
	for _, sub := range []string{"token", "secret", "password", "passwd", "apikey", "privatekey", "clientkey"} {
		if strings.Contains(n, sub) {
			return true
		}
	}
	return false
}

func redactHeaderValues(headers []models.Header) []models.Header {
	out := make([]models.Header, len(headers))
	for i, h := range headers {
		out[i] = h
		if h.Value != "" && isSensitiveName(h.Key) {
			out[i].Value = redactedValue
		}
	}
	return out
}

// redactPayload copies a request payload with credentials masked.
func redactPayload(p models.RequestPayload) models.RequestPayload {
	out := p
	if out.AuthValue != "" {
		out.AuthValue = redactedValue
	}
	if out.ClientKey != "" {
		out.ClientKey = redactedValue
	}
	out.Headers = redactHeaderValues(p.Headers)
	out.Params = redactHeaderValues(p.Params)
	out.BodyForm = redactHeaderValues(p.BodyForm)
	if out.Origin != nil {
		o := *p.Origin
		o.Headers = redactHeaderValues(p.Origin.Headers)
		o.Params = redactHeaderValues(p.Origin.Params)
		o.BodyForm = redactHeaderValues(p.Origin.BodyForm)
		out.Origin = &o
	}
	return out
}

func redactEnvVars(vars []models.EnvVar) []models.EnvVar {
	out := make([]models.EnvVar, len(vars))
	for i, v := range vars {
		out[i] = v
		if v.Value != "" {
			out[i].Value = redactedValue
		}
	}
	return out
}

func redactRequest(r models.SavedRequest, includeSecrets bool) models.SavedRequest {
	out := r
	if !includeSecrets {
		out.Payload = redactPayload(r.Payload)
		// PreSetVars carry literal values applied before each run.
		for i := range out.PreSetVars {
			if out.PreSetVars[i].Value != "" {
				out.PreSetVars[i].Value = redactedValue
			}
		}
	}
	return out
}

func redactCollection(c models.Collection, includeSecrets bool) models.Collection {
	out := c
	if !includeSecrets {
		out.Variables = redactEnvVars(c.Variables)
	}
	out.Requests = make([]models.SavedRequest, len(c.Requests))
	for i, r := range c.Requests {
		out.Requests[i] = redactRequest(r, includeSecrets)
	}
	return out
}

func redactEnvironment(e models.Environment, includeSecrets bool) models.Environment {
	out := e
	if !includeSecrets {
		out.Vars = redactEnvVars(e.Vars)
	}
	return out
}

// sensitiveArgKeys are tool argument names whose values are dropped from the
// persisted traffic log (mcp_traffic.json).
var sensitiveArgKeys = map[string]bool{
	"value": true, "password": true, "token": true, "secret": true,
	"clientsecret": true, "authorization": true, "apikey": true,
	"body": true, "headers": true,
}

// redactTrafficParams masks credential-bearing arguments before a frame is
// written to the traffic store. The live inspector still shows results; the
// at-rest log never holds the secrets an agent sent in.
func redactTrafficParams(toolName string, params json.RawMessage) json.RawMessage {
	if len(params) == 0 || toolName == "" {
		return params
	}
	var p struct {
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(params, &p); err != nil || len(p.Arguments) == 0 {
		return params
	}
	var args map[string]json.RawMessage
	if err := json.Unmarshal(p.Arguments, &args); err != nil {
		return params
	}
	changed := false
	for k := range args {
		n := strings.NewReplacer("_", "", "-", "").Replace(strings.ToLower(k))
		if sensitiveArgKeys[n] {
			b, _ := json.Marshal(redactedValue)
			args[k] = b
			changed = true
		}
	}
	if !changed {
		return params
	}
	newArgs, err := json.Marshal(args)
	if err != nil {
		return params
	}
	p.Arguments = newArgs
	out, err := json.Marshal(p)
	if err != nil {
		return params
	}
	return out
}
