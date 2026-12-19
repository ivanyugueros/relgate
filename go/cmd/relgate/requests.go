package main

import (
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/ivanyugueros/relgate/go"
)

var requestAtom = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

// Read objects token by token. The standard struct decoder accepts duplicate
// keys and case variations, which are ambiguous for authorization inputs.
func requestObject(d *json.Decoder, field func(string) error) error {
	if tok, err := d.Token(); err != nil || tok != json.Delim('{') {
		return fmt.Errorf("expected JSON object at byte %d", d.InputOffset())
	}
	seen := map[string]bool{}
	for d.More() {
		tok, err := d.Token()
		name, ok := tok.(string)
		if err != nil || !ok || !requestAtom.MatchString(name) || seen[name] {
			return fmt.Errorf("duplicate or invalid field at byte %d", d.InputOffset())
		}
		seen[name] = true
		if err := field(name); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	if tok, err := d.Token(); err != nil || tok != json.Delim('}') {
		return fmt.Errorf("expected end of object at byte %d", d.InputOffset())
	}
	return nil
}

func requestName(d *json.Decoder) (string, error) {
	tok, err := d.Token()
	name, ok := tok.(string)
	if err != nil || !ok || !requestAtom.MatchString(name) {
		return "", fmt.Errorf("expected a nonempty identifier string")
	}
	return name, nil
}

func requestEntity(d *json.Decoder, scope string, attrs map[string]string) (string, error) {
	var kind, id string
	err := requestObject(d, func(name string) error {
		if scope != "context" && (name == "type" || name == "id") {
			value, err := requestName(d)
			if name == "type" {
				kind = value
			} else {
				id = value
			}
			return err
		}
		val, err := d.Token()
		if err != nil {
			return err
		}
		key := scope + "." + name
		switch v := val.(type) {
		case string:
			attrs[key] = v
		case bool:
			attrs[key] = strconv.FormatBool(v)
		case json.Number:
			attrs[key] = v.String()
		default:
			return fmt.Errorf("expected a string, number or boolean")
		}
		return nil
	})
	if err != nil || scope == "context" {
		return "", err
	}
	if kind == "" || id == "" {
		return "", fmt.Errorf("type and id are required")
	}
	return kind + ":" + id, nil
}

func readJSONRequest(d *json.Decoder) (relgate.Request, error) {
	r := relgate.Request{Attrs: map[string]string{}}
	err := requestObject(d, func(name string) error {
		var err error
		switch name {
		case "principal":
			r.Principal, err = requestEntity(d, name, r.Attrs)
		case "action":
			r.Action, err = requestName(d)
		case "resource":
			r.Resource, err = requestEntity(d, name, r.Attrs)
		case "context":
			_, err = requestEntity(d, name, r.Attrs)
		default:
			return fmt.Errorf("unknown request field")
		}
		return err
	})
	if err == nil && (r.Principal == "" || r.Action == "" || r.Resource == "") {
		err = fmt.Errorf("principal, action and resource are required")
	}
	return r, err
}

func jsonRequests(source string, array bool) ([]relgate.Request, error) {
	if !utf8.ValidString(source) {
		return nil, fmt.Errorf("invalid UTF-8 request")
	}
	d := json.NewDecoder(strings.NewReader(source))
	d.UseNumber() // Keep decimal values exact, including amounts beyond float64 precision.
	if array {
		if tok, err := d.Token(); err != nil || tok != json.Delim('[') {
			return nil, fmt.Errorf("expected a JSON array of requests")
		}
	}
	var out []relgate.Request
	for !array || d.More() {
		r, err := readJSONRequest(d)
		if err != nil {
			return nil, fmt.Errorf("request %d: %w", len(out)+1, err)
		}
		out = append(out, r)
		if !array {
			break
		}
	}
	if array {
		if tok, err := d.Token(); err != nil || tok != json.Delim(']') {
			return nil, fmt.Errorf("expected end of request array")
		}
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, fmt.Errorf("unexpected trailing data after request")
	}
	return out, nil
}

func requestArgs(args []string) (relgate.Request, error) {
	if len(args) != 1 {
		return parseRequest(args)
	}
	data, err := load(args[0])
	if err != nil {
		return relgate.Request{}, err
	}
	requests, err := jsonRequests(data, false)
	if err != nil {
		return relgate.Request{}, err
	}
	return requests[0], nil
}
