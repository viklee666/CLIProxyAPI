// Package decisions defines the native decision protocols supported by the proxy.
package decisions

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/MoeForge/moego/ojson"
)

const (
	OpenAI   = "openai"
	TypeSafe = "typesafe"
	Gemini   = "gemini"
)

func NormalizeProtocol(protocol string) (string, error) {
	protocol = strings.ToLower(strings.TrimSpace(protocol))
	switch protocol {
	case OpenAI, TypeSafe, Gemini:
		return protocol, nil
	default:
		return "", fmt.Errorf("decisions protocol must be openai, typesafe, or gemini")
	}
}

func Provider(protocol string) string { return "decisions-" + protocol }
func Format(protocol string) string   { return "decisions-" + protocol }

func IsProvider(provider string) bool {
	switch provider {
	case Provider(OpenAI), Provider(TypeSafe), Provider(Gemini):
		return true
	default:
		return false
	}
}

func DefaultBaseURL(protocol string) string {
	switch protocol {
	case OpenAI:
		return "https://api.openai.com/v1"
	case TypeSafe:
		return "https://api.typesafe.ai/v1"
	case Gemini:
		return "https://generativelanguage.googleapis.com/v1beta"
	default:
		return ""
	}
}

// Endpoint accepts a service root, a versioned base URL, or a full native
// endpoint. Custom path prefixes and query parameters are retained.
func Endpoint(base, protocol string) (string, error) {
	protocol, errProtocol := NormalizeProtocol(protocol)
	if errProtocol != nil {
		return "", errProtocol
	}
	if strings.TrimSpace(base) == "" {
		base = DefaultBaseURL(protocol)
	}
	u, errParse := url.Parse(strings.TrimSpace(base))
	if errParse != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Fragment != "" {
		return "", fmt.Errorf("decisions base-url must be an absolute HTTP or HTTPS URL without credentials or a fragment")
	}
	path := strings.TrimRight(u.EscapedPath(), "/")
	operation, version := "decisions", "v1"
	if protocol == TypeSafe {
		operation = "systemone"
	} else if protocol == Gemini {
		version = "v1beta"
	}
	if !strings.HasSuffix(path, "/"+operation) {
		if path == "" {
			path = "/" + version
		}
		path += "/" + operation
	}
	u.Path, _ = url.PathUnescape(path)
	u.RawPath = path
	return u.String(), nil
}

// ValidateRequest checks the native envelope while preserving vendor fields
// and the order of all JSON members for forwarding.
func ValidateRequest(body []byte, protocol string) (string, error) {
	protocol, errProtocol := NormalizeProtocol(protocol)
	if errProtocol != nil {
		return "", errProtocol
	}
	root := ojson.ParseBytes(body)
	if !ojson.ValidBytes(body) || !root.IsObject() {
		return "", fmt.Errorf("request body must be a JSON object")
	}
	model := root.Get("model")
	if model.Type != ojson.String || strings.TrimSpace(model.String()) == "" {
		return "", fmt.Errorf("model must be a non-empty string")
	}
	if stream := root.Get("stream"); stream.Exists() && stream.Type != ojson.False {
		return "", fmt.Errorf("decisions supports only non-streaming requests; omit stream or set it to false")
	}
	inputField := "input"
	if protocol == TypeSafe {
		inputField = "state"
	}
	input := root.Get(inputField)
	if input.Type != ojson.String && !input.IsArray() && !input.IsObject() {
		return "", fmt.Errorf("%s must be a string, object, or array", inputField)
	}
	questions := root.Get("questions")
	if protocol == OpenAI {
		if !questions.IsArray() || len(questions.Array()) == 0 {
			return "", fmt.Errorf("questions must be a non-empty array")
		}
	} else if !questions.IsObject() || len(questions.Map()) == 0 {
		return "", fmt.Errorf("questions must be a non-empty object")
	}
	var errQuestion error
	questions.ForEach(func(_, question ojson.Result) bool {
		if !question.IsObject() {
			errQuestion = fmt.Errorf("each question must be a JSON object")
			return false
		}
		kind := question.Get("type").String()
		valid := kind == "choice" || kind == "score"
		if protocol == OpenAI {
			valid = valid || kind == "predicate"
		} else {
			valid = valid || kind == "noul" || (protocol == TypeSafe && kind == "box")
		}
		if !valid {
			errQuestion = fmt.Errorf("unsupported question type %q for %s decisions", kind, protocol)
			return false
		}
		return true
	})
	return strings.TrimSpace(model.String()), errQuestion
}
