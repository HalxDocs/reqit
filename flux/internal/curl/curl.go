package curl

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"flux/internal/models"
)

// Parser handles high-fidelity cURL command parsing.
type Parser struct {
	// When true, attempts to resolve --data-binary @file references.
	ResolveFileRefs bool
	// Base directory for resolving relative file paths.
	BaseDir string
}

// ParseResult holds the parsed request data.
type ParseResult struct {
	Method       string          `json:"method"`
	URL          string          `json:"url"`
	Headers      []models.Header `json:"headers"`
	Body         string          `json:"body"`
	BodyForm     []models.Header `json:"bodyForm,omitempty"`
	BodyType     string          `json:"bodyType"`
	Cookies      []models.Header `json:"cookies"`
	Insecure     bool            `json:"insecure"`
	Compressed   bool            `json:"compressed"`
	ResolvedRefs []string        `json:"resolvedRefs,omitempty"`
}

// New creates a cURL parser.
func New() *Parser {
	return &Parser{
		ResolveFileRefs: true,
		BaseDir:         ".",
	}
}

// Parse parses a raw cURL command string and returns the request data.
func (p *Parser) Parse(curlCmd string) (*ParseResult, error) {
	if curlCmd == "" {
		return nil, errors.New("empty cURL command")
	}
	// Normalize line continuations and trim whitespace
	normalized := p.normalize(curlCmd)
	// Tokenize respecting quotes and escapes
	tokens := p.tokenize(normalized)
	if len(tokens) < 2 {
		return nil, errors.New("cURL command too short")
	}
	if !isCurl(tokens[0]) {
		return nil, fmt.Errorf("not a cURL command: %s", tokens[0])
	}
	result := &ParseResult{
		Method:   "GET",
		BodyType: "none",
	}
	// State for multi-value flags
	var dataFromFlag string
	var dataBinary string
	var dataRaw string
	var dataURLEnc []string
	var formData []string
	hasData := false
	hasURL := false

	i := 1
	for i < len(tokens) {
		tok := tokens[i]
		switch {
		case tok == "-X" || tok == "--request" || tok == "-request":
			if i+1 < len(tokens) {
				i++
				result.Method = strings.ToUpper(tokens[i])
			}
		case tok == "-H" || tok == "--header" || tok == "-header":
			if i+1 < len(tokens) {
				i++
				p.parseHeader(tokens[i], result)
			}
		case tok == "-b" || tok == "--cookie" || tok == "-cookie":
			if i+1 < len(tokens) {
				i++
				p.parseCookie(tokens[i], result)
			}
		case tok == "-d" || tok == "--data" || tok == "-data":
			if i+1 < len(tokens) {
				i++
				if dataFromFlag != "" {
					dataFromFlag += "&"
				}
				dataFromFlag += tokens[i]
				hasData = true
			}
		case tok == "--data-binary" || tok == "-data-binary":
			if i+1 < len(tokens) {
				i++
				dataBinary = tokens[i]
				hasData = true
			}
		case tok == "--data-raw" || tok == "-data-raw":
			if i+1 < len(tokens) {
				i++
				dataRaw = tokens[i]
				hasData = true
			}
		case tok == "--data-urlencode" || tok == "-data-urlencode":
			if i+1 < len(tokens) {
				i++
				dataURLEnc = append(dataURLEnc, tokens[i])
				hasData = true
			}
		case tok == "-F" || tok == "--form" || tok == "-form":
			if i+1 < len(tokens) {
				i++
				formData = append(formData, tokens[i])
				hasData = true
				result.BodyType = "form"
			}
		case tok == "-u" || tok == "--user" || tok == "-user":
			if i+1 < len(tokens) {
				i++
				result.Headers = append(result.Headers, models.Header{
					Key: "Authorization", Value: "Basic " + tokens[i], Enabled: true,
				})
			}
		case tok == "-A" || tok == "--user-agent" || tok == "-user-agent":
			if i+1 < len(tokens) {
				i++
				result.Headers = append(result.Headers, models.Header{
					Key: "User-Agent", Value: tokens[i], Enabled: true,
				})
			}
		case tok == "-k" || tok == "--insecure" || tok == "-insecure":
			result.Insecure = true
		case tok == "--compressed" || tok == "-compressed":
			result.Compressed = true
		case tok == "-L" || tok == "--location" || tok == "-location":
			// Follow redirects — no-op for import
		case tok == "-o" || tok == "--output" || tok == "-output":
			// Output file — skip value
			if i+1 < len(tokens) {
				i++
			}
		case tok == "-s" || tok == "--silent" || tok == "-silent":
			// Silent mode — no-op
		case tok == "-v" || tok == "--verbose" || tok == "-verbose":
			// Verbose — no-op
		case strings.HasPrefix(tok, "-"):
			// Unknown flag — skip
		default:
			// Positional argument — URL
			if !hasURL && !strings.HasPrefix(tok, "-") {
				result.URL = tok
				hasURL = true
			}
		}
		i++
	}

	// Process data
	if hasData {
		p.processData(result, dataFromFlag, dataBinary, dataRaw, dataURLEnc, formData)
	}

	// Determine method
	p.determineMethod(result, hasData)

	return result, nil
}

// normalize removes backslash-newline continuations and collapses
// whitespace runs — but only OUTSIDE quotes. Inside quotes whitespace is
// payload (JSON bodies, header values) and must survive verbatim.
func (p *Parser) normalize(cmd string) string {
	runes := []rune(cmd)
	var out strings.Builder
	inSingle, inDouble := false, false
	pendingSpace := false
	flushSpace := func() {
		if pendingSpace && out.Len() > 0 {
			out.WriteByte(' ')
		}
		pendingSpace = false
	}
	for i := 0; i < len(runes); i++ {
		ch := runes[i]
		if inSingle {
			out.WriteRune(ch)
			if ch == '\'' {
				inSingle = false
			}
			continue
		}
		if inDouble {
			out.WriteRune(ch)
			if ch == '"' {
				inDouble = false
			}
			continue
		}
		switch {
		case ch == '\\' && i+1 < len(runes) && runes[i+1] == '\n':
			// Line continuation: drop both, keep separation via pendingSpace.
			i++
			pendingSpace = true
		case ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r':
			pendingSpace = true
		case ch == '\'':
			flushSpace()
			inSingle = true
			out.WriteRune(ch)
		case ch == '"':
			flushSpace()
			inDouble = true
			out.WriteRune(ch)
		default:
			flushSpace()
			out.WriteRune(ch)
		}
	}
	return out.String()
}

// tokenize splits a command line with POSIX quoting: single quotes are
// fully literal, double quotes let backslash escape only $, `, ", \ and
// newline, and unquoted backslash escapes the next character.
func (p *Parser) tokenize(cmd string) []string {
	runes := []rune(cmd)
	var tokens []string
	var current strings.Builder
	hasCurrent := false
	flush := func() {
		if hasCurrent {
			tokens = append(tokens, current.String())
			current.Reset()
			hasCurrent = false
		}
	}
	for i := 0; i < len(runes); {
		ch := runes[i]
		switch {
		case ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r':
			flush()
			i++
		case ch == '\'':
			hasCurrent = true
			i++
			for i < len(runes) && runes[i] != '\'' {
				current.WriteRune(runes[i])
				i++
			}
			i++ // closing quote (or EOF)
		case ch == '"':
			hasCurrent = true
			i++
			for i < len(runes) && runes[i] != '"' {
				if runes[i] == '\\' && i+1 < len(runes) {
					next := runes[i+1]
					if next == '$' || next == '`' || next == '"' || next == '\\' || next == '\n' {
						if next != '\n' {
							current.WriteRune(next)
						}
						i += 2
						continue
					}
				}
				current.WriteRune(runes[i])
				i++
			}
			i++
		case ch == '\\':
			hasCurrent = true
			if i+1 < len(runes) {
				current.WriteRune(runes[i+1])
				i += 2
			} else {
				i++
			}
		default:
			hasCurrent = true
			current.WriteRune(ch)
			i++
		}
	}
	flush()
	return tokens
}

func isCurl(tok string) bool {
	lower := strings.ToLower(strings.TrimSpace(tok))
	return lower == "curl" || lower == "curl.exe" || strings.HasSuffix(lower, "/curl") || strings.HasSuffix(lower, "\\curl")
}

func (p *Parser) parseHeader(raw string, result *ParseResult) {
	idx := strings.Index(raw, ":")
	if idx < 0 {
		result.Headers = append(result.Headers, models.Header{Key: raw, Value: "", Enabled: true})
		return
	}
	key := strings.TrimSpace(raw[:idx])
	value := strings.TrimSpace(raw[idx+1:])
	// If it's a Cookie header, parse cookies separately
	if strings.EqualFold(key, "Cookie") {
		p.parseCookie(value, result)
		return
	}
	result.Headers = append(result.Headers, models.Header{Key: key, Value: value, Enabled: true})
}

func (p *Parser) parseCookie(raw string, result *ParseResult) {
	for _, part := range strings.Split(raw, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		idx := strings.Index(part, "=")
		if idx < 0 {
			result.Cookies = append(result.Cookies, models.Header{Key: part, Value: "", Enabled: true})
		} else {
			result.Cookies = append(result.Cookies, models.Header{
				Key:     strings.TrimSpace(part[:idx]),
				Value:   strings.TrimSpace(part[idx+1:]),
				Enabled: true,
			})
		}
	}
}

func (p *Parser) resolveFileRef(path string) (string, bool) {
	if !p.ResolveFileRefs {
		return "", false
	}
	if !filepath.IsAbs(path) && p.BaseDir != "" {
		path = filepath.Join(p.BaseDir, path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	return string(data), true
}

// parseFormFields parses -F/--form entries: name=value, name=@file,
// name=value;type=mime (params stripped).
func (p *Parser) parseFormFields(result *ParseResult, entries []string) []models.Header {
	fields := make([]models.Header, 0, len(entries))
	for _, e := range entries {
		key, value, _ := strings.Cut(e, "=")
		if i := strings.Index(value, ";"); i >= 0 {
			value = value[:i]
		}
		f := models.Header{Key: key, Enabled: true}
		if strings.HasPrefix(value, "@") {
			f.Value = value[1:]
			f.ValueType = "file"
			if _, ok := p.resolveFileRef(f.Value); ok {
				result.ResolvedRefs = append(result.ResolvedRefs, f.Value)
			}
		} else {
			f.Value = value
		}
		fields = append(fields, f)
	}
	return fields
}

// encodeURLEncData handles --data-urlencode entries: name=value, name@file
// and @file (whole content). Returns the encoded body and decoded fields.
func (p *Parser) encodeURLEncData(entries []string) (string, []models.Header) {
	var parts []string
	var fields []models.Header
	for _, e := range entries {
		if strings.HasPrefix(e, "@") {
			content := e[1:]
			if c, ok := p.resolveFileRef(content); ok {
				parts = append(parts, url.QueryEscape(c))
			} else {
				parts = append(parts, url.QueryEscape(content))
			}
			continue
		}
		if name, value, found := strings.Cut(e, "="); found {
			parts = append(parts, name+"="+url.QueryEscape(value))
			fields = append(fields, models.Header{Key: name, Value: value, Enabled: true})
			continue
		}
		if name, file, found := strings.Cut(e, "@"); found {
			content := file
			if c, ok := p.resolveFileRef(file); ok {
				content = c
			}
			parts = append(parts, name+"="+url.QueryEscape(content))
			fields = append(fields, models.Header{Key: name, Value: content, Enabled: true})
			continue
		}
		parts = append(parts, url.QueryEscape(e))
	}
	return strings.Join(parts, "&"), fields
}

func (p *Parser) processData(result *ParseResult, data, dataBinary, dataRaw string, dataURLEnc, formData []string) {
	// -F/--form: structured fields, no raw body.
	if len(formData) > 0 {
		result.BodyType = "form"
		result.Body = ""
		result.BodyForm = p.parseFormFields(result, formData)
		p.addContentType(result, "multipart/form-data")
		return
	}

	// Prefer data-binary over data-raw over data
	payload := data
	source := "data"
	if dataBinary != "" {
		payload = dataBinary
		source = "data-binary"
	} else if dataRaw != "" {
		payload = dataRaw
		source = "data-raw"
	}

	// --data-urlencode entries append (url-encoded) to any -d payload.
	if len(dataURLEnc) > 0 {
		enc, fields := p.encodeURLEncData(dataURLEnc)
		result.BodyForm = fields
		if payload != "" {
			enc = payload + "&" + enc
		}
		payload = enc
		source = "data-urlencode"
	}

	// Handle @file references
	if strings.HasPrefix(payload, "@") {
		if content, ok := p.resolveFileRef(payload[1:]); ok {
			result.ResolvedRefs = append(result.ResolvedRefs, payload[1:])
			payload = content
		}
	}
	// Guess body type
	result.Body = payload
	switch {
	case source == "data-urlencode":
		result.BodyType = "urlencoded"
	case source == "data-binary" || strings.HasPrefix(payload, "{") || strings.HasPrefix(payload, "["):
		result.BodyType = "json"
	case strings.HasPrefix(payload, "<?xml") || strings.HasPrefix(payload, "<"):
		result.BodyType = "xml"
	default:
		result.BodyType = "raw"
	}

	ct := "application/x-www-form-urlencoded"
	if result.BodyType == "json" {
		ct = "application/json"
	} else if result.BodyType == "xml" {
		ct = "application/xml"
	}
	p.addContentType(result, ct)
}

func (p *Parser) addContentType(result *ParseResult, ct string) {
	for _, h := range result.Headers {
		if strings.EqualFold(h.Key, "Content-Type") {
			return
		}
	}
	result.Headers = append(result.Headers, models.Header{Key: "Content-Type", Value: ct, Enabled: true})
}

func (p *Parser) determineMethod(result *ParseResult, hasData bool) {
	if result.Method != "GET" {
		return
	}
	if hasData {
		result.Method = "POST"
	}
	// Check for explicit -X POST or override via method override header
	for _, h := range result.Headers {
		if strings.EqualFold(h.Key, "X-HTTP-Method-Override") {
			result.Method = strings.ToUpper(h.Value)
			return
		}
	}
}

// ToRequestPayload converts a ParseResult to a models.RequestPayload.
func ToRequestPayload(pr *ParseResult) models.RequestPayload {
	payload := models.RequestPayload{
		Method:   pr.Method,
		URL:      pr.URL,
		Headers:  pr.Headers,
		Body:     pr.Body,
		BodyForm: pr.BodyForm,
		BodyType: pr.BodyType,
		AuthType: "none",
	}
	// Add cookies as pseudo-headers if they're not already present
	for _, c := range pr.Cookies {
		hasCookie := false
		for _, h := range pr.Headers {
			if strings.EqualFold(h.Key, "Cookie") && strings.Contains(h.Value, c.Key+"=") {
				hasCookie = true
				break
			}
		}
		if !hasCookie {
			payload.Headers = append(payload.Headers, c)
		}
	}
	// Detect auth from Authorization header
	for _, h := range pr.Headers {
		lowerKey := strings.ToLower(h.Key)
		if lowerKey == "authorization" {
			lowerVal := strings.ToLower(h.Value)
			if strings.HasPrefix(lowerVal, "bearer ") {
				payload.AuthType = "bearer"
				payload.AuthValue = strings.TrimSpace(h.Value[7:])
			} else if strings.HasPrefix(lowerVal, "token ") {
				payload.AuthType = "token"
				payload.AuthValue = strings.TrimSpace(h.Value[6:])
			} else if strings.HasPrefix(lowerVal, "basic ") {
				payload.AuthType = "basic"
				payload.AuthValue = strings.TrimSpace(h.Value[6:])
			}
		}
	}
	return payload
}

// ParseCurlString is a convenience function for single-use parsing.
func ParseCurlString(curlCmd string) (*ParseResult, error) {
	return New().Parse(curlCmd)
}

// ValidateCurl checks if a string is a valid cURL command.
func ValidateCurl(curlCmd string) bool {
	_, err := ParseCurlString(curlCmd)
	return err == nil
}

// GenerateCurl generates a cURL command string from a request payload.
func GenerateCurl(payload models.RequestPayload) string {
	var sb strings.Builder
	sb.WriteString("curl")
	if payload.Method != "GET" && payload.Method != "POST" {
		sb.WriteString(fmt.Sprintf(" -X %s", payload.Method))
	}
	for _, h := range payload.Headers {
		if !h.Enabled {
			continue
		}
		sb.WriteString(fmt.Sprintf(" -H '%s: %s'", h.Key, h.Value))
	}
	if payload.Body != "" && payload.BodyType != "none" {
		sb.WriteString(fmt.Sprintf(" --data-binary '%s'", jsonEscape(payload.Body)))
	} else if payload.Method == "POST" && len(payload.BodyForm) > 0 {
		var parts []string
		for _, f := range payload.BodyForm {
			parts = append(parts, f.Key+"="+f.Value)
		}
		sb.WriteString(" -d '" + strings.Join(parts, "&") + "'")
	}
	sb.WriteString(fmt.Sprintf(" '%s'", payload.URL))
	return sb.String()
}

func jsonEscape(s string) string {
	// Escape single quotes for shell safety
	s = strings.ReplaceAll(s, "'", "'\\''")
	return s
}
