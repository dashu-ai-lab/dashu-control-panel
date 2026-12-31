// Package target defines the control plane's consumer contract. It contains no
// persistence, credentials, or transport-specific downstream implementation.
package target

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
)

type Object = map[string]any

type Request struct {
	Path                                                   map[string]string
	Query                                                  Object
	Body                                                   Object
	IdempotencyKey, IfMatch, GovernanceRevision, RequestID string
}

type Response struct {
	Data                     Object
	ETag, GovernanceRevision string
}

type Endpoint func(context.Context, r.Actor, Request) (Response, error)

// Fault represents a registered, verified domain fact, never an arbitrary upstream status.
type Fault struct {
	Code        int
	OperationID string
}

func (f Fault) Error() string { return fmt.Sprintf("domain error %d", f.Code) }

type Schema struct {
	Ref                  string             `json:"$ref"`
	Type                 any                `json:"type"`
	Properties           map[string]*Schema `json:"properties"`
	Required             []string           `json:"required"`
	AdditionalProperties *bool              `json:"additionalProperties"`
	MinProperties        *int               `json:"minProperties"`
	Items                *Schema            `json:"items"`
	MinItems, MaxItems   *int
	UniqueItems          bool
	UniqueResourceID     bool `json:"x-unique-resource-id"`
	MinLength, MaxLength *int
	Pattern, Format      string
	Minimum, Maximum     *float64
	Enum                 []any
	Const, Default       any
	OneOf, AnyOf, AllOf  []*Schema
	If, Then, Else       *Schema
	Not                  *Schema `json:"not"`
	// 业务约束保留供领域验证和审查，不将自然语言解释成通用断言。
	BusinessInvariants []string `json:"x-business-invariants"`
}
type Parameter struct {
	Name     string
	In       string
	Required bool
	Schema   *Schema
}
type Header struct {
	Required bool
	Schema   *Schema
}
type Operation struct {
	Name, Method, Path, Authority, Action, Location string
	Public                                          bool
	Parameters                                      []Parameter
	Body, Response                                  *Schema
	Status                                          int
	Headers                                         map[string]Header
	Errors                                          []int
}
type Contract struct {
	Version    string
	Schemas    map[string]*Schema
	Operations []Operation
}

//go:embed contract_gen.json
var contractJSON []byte

func Load() (*Contract, error) {
	var c Contract
	if err := json.Unmarshal(contractJSON, &c); err != nil {
		return nil, err
	}
	if len(c.Operations) != 121 {
		return nil, errors.New("incomplete target manifest")
	}
	return &c, nil
}
func (c *Contract) Operation(name string) (Operation, bool) {
	for _, o := range c.Operations {
		if o.Name == name {
			return o, true
		}
	}
	return Operation{}, false
}

const (
	InvalidStructure = 400001
	Missing          = 400002
	InvalidValue     = 400003
)

// Validate implements the assertion vocabulary emitted by the contract generator.
// Structural errors, missing required fields and value errors remain distinct.
func (c *Contract) Validate(s *Schema, value any) int {
	if s == nil {
		return 0
	}
	if s.Ref != "" {
		ref := c.Schemas[strings.TrimPrefix(s.Ref, "#/components/schemas/")]
		if ref == nil {
			return InvalidStructure
		}
		return c.Validate(ref, value)
	}
	if len(s.OneOf) > 0 || len(s.AnyOf) > 0 {
		choices := s.OneOf
		if len(choices) == 0 {
			choices = s.AnyOf
		}
		matched := 0
		best := InvalidStructure
		for _, choice := range choices {
			code := c.Validate(choice, value)
			if code == 0 {
				matched++
			} else if code == Missing {
				best = Missing
			} else if code == InvalidValue && best != Missing {
				best = InvalidValue
			}
		}
		if matched == 0 {
			return best
		}
		if len(s.OneOf) > 0 && matched != 1 {
			return InvalidValue
		}
	}
	for _, sub := range s.AllOf {
		if code := c.Validate(sub, value); code != 0 {
			return code
		}
	}
	// not 与同层 allOf 一起生效；命中排除规则时拒绝该值。
	if s.Not != nil && c.Validate(s.Not, value) == 0 {
		return InvalidValue
	}
	if s.If != nil {
		sub := s.Else
		if c.Validate(s.If, value) == 0 {
			sub = s.Then
		}
		if code := c.Validate(sub, value); code != 0 {
			return code
		}
	}
	return c.validateValue(s, value)
}

// validateValue 校验组合分支之外的类型和取值约束，并递归校验对象及数组成员。
func (c *Contract) validateValue(s *Schema, value any) int {
	if s.Type != nil && !typeMatches(s.Type, value) {
		return InvalidStructure
	}
	if s.Const != nil && !reflect.DeepEqual(s.Const, value) {
		return InvalidValue
	}
	if len(s.Enum) > 0 {
		found := false
		for _, v := range s.Enum {
			if reflect.DeepEqual(v, value) {
				found = true
				break
			}
		}
		if !found {
			return InvalidValue
		}
	}
	switch v := value.(type) {
	case map[string]any:
		for _, name := range s.Required {
			if _, ok := v[name]; !ok {
				return Missing
			}
		}
		if s.MinProperties != nil && len(v) < *s.MinProperties {
			return InvalidValue
		}
		for name, field := range v {
			sub, ok := s.Properties[name]
			if !ok {
				if s.AdditionalProperties != nil && !*s.AdditionalProperties {
					return InvalidStructure
				}
				continue
			}
			if code := c.Validate(sub, field); code != 0 {
				return code
			}
		}
	case []any:
		return c.validateArray(s, v)
	case string:
		n := utf8.RuneCountInString(v)
		if s.MinLength != nil && n < *s.MinLength || s.MaxLength != nil && n > *s.MaxLength {
			return InvalidValue
		}
		if s.Pattern != "" {
			ok, e := regexp.MatchString(s.Pattern, v)
			if e != nil || !ok {
				return InvalidValue
			}
		}
		if s.Format == "date-time" {
			if _, e := time.Parse(time.RFC3339, v); e != nil {
				return InvalidValue
			}
		}
		if s.Format == "uri" {
			u, e := url.Parse(v)
			if e != nil || !u.IsAbs() || u.Host == "" || u.User != nil {
				return InvalidValue
			}
		}
	case float64:
		if s.Minimum != nil && v < *s.Minimum || s.Maximum != nil && v > *s.Maximum {
			return InvalidValue
		}
	}
	return 0
}

// validateArray 先验证每个成员的结构，再核对数组成员及资源身份的唯一性。
func (c *Contract) validateArray(s *Schema, items []any) int {
	if s.MinItems != nil && len(items) < *s.MinItems || s.MaxItems != nil && len(items) > *s.MaxItems {
		return InvalidValue
	}
	seen, resources := map[string]bool{}, map[string]bool{}
	for _, item := range items {
		if code := c.Validate(s.Items, item); code != 0 {
			return code
		}
		if s.UniqueItems {
			b, _ := json.Marshal(item)
			if seen[string(b)] {
				return InvalidValue
			}
			seen[string(b)] = true
		}
		if s.UniqueResourceID {
			// 版本、摘要和类型不是选集的去重键，不能用不同版本绕开资源唯一性。
			selection, _ := item.(map[string]any)
			ref, _ := selection["resource_ref"].(map[string]any)
			id, _ := ref["id"].(string)
			if id == "" || resources[id] {
				return InvalidValue
			}
			resources[id] = true
		}
	}
	return 0
}

func typeMatches(t any, v any) bool {
	if options, ok := t.([]any); ok {
		for _, option := range options {
			if typeMatches(option, v) {
				return true
			}
		}
		return false
	}
	switch t {
	case "object":
		_, ok := v.(map[string]any)
		return ok
	case "array":
		_, ok := v.([]any)
		return ok
	case "string":
		_, ok := v.(string)
		return ok
	case "boolean":
		_, ok := v.(bool)
		return ok
	case "null":
		return v == nil
	case "integer":
		n, ok := v.(float64)
		return ok && math.Trunc(n) == n && math.Abs(n) <= 9007199254740991
	case "number":
		_, ok := v.(float64)
		return ok
	}
	return false
}

// DecodeObject rejects ambiguous duplicate JSON keys, trailing values and excessive nesting.
func DecodeObject(reader io.Reader) (Object, error) {
	return decodeObject(reader, false)
}

// DecodeWorkflowObject preserves arbitrary DSL numbers without rounding values
// stored in literals or config. The Definition service owns their validation.
func DecodeWorkflowObject(reader io.Reader) (Object, error) {
	return decodeObject(reader, true)
}

func IsWorkflowDraftOperation(name string) bool {
	switch name {
	case "listWorkflowDefinitions", "getWorkflowDraft", "replaceWorkflowDraft":
		return true
	}
	return false
}

// IsWorkflowDefinitionOperation selects the Definition contract, not the
// smaller explicitly mounted managed draft pilot.
func IsWorkflowDefinitionOperation(name string) bool {
	if IsWorkflowDraftOperation(name) {
		return true
	}
	switch name {
	case "createDefinition", "getWorkflowDefinition", "validateWorkflowDraft", "createWorkflowVersion", "listWorkflowVersions", "getWorkflowVersion", "submitWorkflowPublication", "getWorkflowDefinitionOperation":
		return true
	}
	return false
}

func decodeObject(reader io.Reader, preserveNumbers bool) (Object, error) {
	dec := json.NewDecoder(reader)
	if preserveNumbers {
		dec.UseNumber()
	}
	v, e := decodeValue(dec, 0)
	if e != nil {
		return nil, e
	}
	obj, ok := v.(map[string]any)
	if !ok {
		return nil, errors.New("expected object")
	}
	if _, e = dec.Token(); e != io.EOF {
		return nil, errors.New("trailing JSON")
	}
	return obj, nil
}
func decodeValue(dec *json.Decoder, depth int) (any, error) {
	if depth > 64 {
		return nil, errors.New("JSON nesting exceeds limit")
	}
	tok, e := dec.Token()
	if e != nil {
		return nil, e
	}
	switch tok {
	case json.Delim('{'):
		result := Object{}
		for dec.More() {
			key, e := dec.Token()
			if e != nil {
				return nil, e
			}
			name, ok := key.(string)
			if !ok {
				return nil, errors.New("invalid key")
			}
			if _, found := result[name]; found {
				return nil, errors.New("duplicate key")
			}
			v, e := decodeValue(dec, depth+1)
			if e != nil {
				return nil, e
			}
			result[name] = v
		}
		end, e := dec.Token()
		if e != nil || end != json.Delim('}') {
			return nil, errors.New("invalid object")
		}
		return result, nil
	case json.Delim('['):
		result := []any{}
		for dec.More() {
			v, e := decodeValue(dec, depth+1)
			if e != nil {
				return nil, e
			}
			result = append(result, v)
		}
		end, e := dec.Token()
		if e != nil || end != json.Delim(']') {
			return nil, errors.New("invalid array")
		}
		return result, nil
	default:
		return tok, nil
	}
}

// Normalize produces the JSON representation actually delivered to the caller.
func Normalize(value any) (Object, error) {
	b, e := json.Marshal(value)
	if e != nil {
		return nil, e
	}
	return DecodeObject(strings.NewReader(string(b)))
}
