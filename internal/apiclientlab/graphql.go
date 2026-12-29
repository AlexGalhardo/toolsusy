package apiclientlab

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
)

// GraphQLLocation identifies a line and column in a GraphQL document.
type GraphQLLocation struct {
	Line   int `json:"line"`
	Column int `json:"column"`
}

// GraphQLError represents a single error entry in a GraphQL response.
type GraphQLError struct {
	Message    string            `json:"message"`
	Locations  []GraphQLLocation `json:"locations,omitempty"`
	Path       []any             `json:"path,omitempty"`
	Extensions map[string]any    `json:"extensions,omitempty"`
}

// GraphQLResponse holds the parsed GraphQL envelope along with the raw HTTP response.
type GraphQLResponse struct {
	HTTP       *Response       `json:"http"`
	Data       json.RawMessage `json:"data,omitempty"`
	Errors     []GraphQLError  `json:"errors,omitempty"`
	Extensions json.RawMessage `json:"extensions,omitempty"`
}

// GraphQLTypeRef represents a possibly wrapped GraphQL type reference (NON_NULL, LIST, named).
type GraphQLTypeRef struct {
	Kind   string          `json:"kind"`
	Name   string          `json:"name,omitempty"`
	OfType *GraphQLTypeRef `json:"ofType,omitempty"`
}

// String renders the type reference in standard GraphQL SDL notation (for example, [String!]!).
func (t GraphQLTypeRef) String() string {
	switch t.Kind {
	case "NON_NULL":
		if t.OfType != nil {
			return t.OfType.String() + "!"
		}

		return "!"
	case "LIST":
		if t.OfType != nil {
			return "[" + t.OfType.String() + "]"
		}

		return "[]"
	default:
		return t.Name
	}
}

// GraphQLInputValue represents an argument or input object field in a GraphQL schema.
type GraphQLInputValue struct {
	Name         string         `json:"name"`
	Description  string         `json:"description,omitempty"`
	Type         GraphQLTypeRef `json:"type"`
	DefaultValue *string        `json:"defaultValue,omitempty"`
}

// GraphQLField represents a field on a GraphQL object or interface type.
type GraphQLField struct {
	Name              string              `json:"name"`
	Description       string              `json:"description,omitempty"`
	Args              []GraphQLInputValue `json:"args,omitempty"`
	Type              GraphQLTypeRef      `json:"type"`
	IsDeprecated      bool                `json:"isDeprecated,omitempty"`
	DeprecationReason string              `json:"deprecationReason,omitempty"`
}

// GraphQLEnumValue represents a value on a GraphQL enum type.
type GraphQLEnumValue struct {
	Name              string `json:"name"`
	Description       string `json:"description,omitempty"`
	IsDeprecated      bool   `json:"isDeprecated,omitempty"`
	DeprecationReason string `json:"deprecationReason,omitempty"`
}

// GraphQLType represents a normalized named type from a GraphQL introspection schema.
type GraphQLType struct {
	Kind          string              `json:"kind"`
	Name          string              `json:"name"`
	Description   string              `json:"description,omitempty"`
	Fields        []GraphQLField      `json:"fields,omitempty"`
	InputFields   []GraphQLInputValue `json:"inputFields,omitempty"`
	EnumValues    []GraphQLEnumValue  `json:"enumValues,omitempty"`
	Interfaces    []string            `json:"interfaces,omitempty"`
	PossibleTypes []string            `json:"possibleTypes,omitempty"`
}

// GraphQLSchema represents a normalized GraphQL schema tree returned by Introspect.
type GraphQLSchema struct {
	QueryType        string         `json:"query_type,omitempty"`
	MutationType     string         `json:"mutation_type,omitempty"`
	SubscriptionType string         `json:"subscription_type,omitempty"`
	Queries          []GraphQLField `json:"queries,omitempty"`
	Mutations        []GraphQLField `json:"mutations,omitempty"`
	Subscriptions    []GraphQLField `json:"subscriptions,omitempty"`
	Types            []GraphQLType  `json:"types,omitempty"`
}

// BuildGraphQLRequest validates a GraphQL Request and converts it into a POST REST Request.
func BuildGraphQLRequest(req Request) (Request, error) {
	if req.GraphQL == nil {
		return Request{}, fmt.Errorf("%w: missing graphql configuration", ErrInvalidRequest)
	}

	query := strings.TrimSpace(req.GraphQL.Query)
	if query == "" {
		return Request{}, fmt.Errorf("%w: graphql query is required", ErrInvalidRequest)
	}

	payload := struct {
		Query         string          `json:"query"`
		OperationName string          `json:"operationName,omitempty"`
		Variables     json.RawMessage `json:"variables,omitempty"`
	}{
		Query:         query,
		OperationName: strings.TrimSpace(req.GraphQL.OperationName),
	}

	rawVars := strings.TrimSpace(req.GraphQL.Variables)
	if rawVars != "" {
		var obj map[string]any
		if err := json.Unmarshal([]byte(rawVars), &obj); err != nil {
			return Request{}, fmt.Errorf("%w: graphql variables must be a JSON object: %w", ErrInvalidJSON, err)
		}

		if obj == nil {
			return Request{}, fmt.Errorf("%w: graphql variables must be a JSON object", ErrInvalidJSON)
		}

		var compacted bytes.Buffer
		if err := json.Compact(&compacted, []byte(rawVars)); err != nil {
			return Request{}, fmt.Errorf("%w: compact graphql variables: %w", ErrInvalidJSON, err)
		}

		payload.Variables = compacted.Bytes()
	}

	encoded, err := json.Marshal(payload)
	if err != nil {
		return Request{}, fmt.Errorf("encode graphql payload: %w", err)
	}

	out := cloneRequest(req)
	out.Protocol = ProtocolREST
	out.Method = http.MethodPost
	out.Body = BodyConfig{
		Mode:        BodyJSON,
		Raw:         string(encoded),
		ContentType: "application/json",
	}

	return out, nil
}

// ExecuteGraphQL builds and executes a GraphQL request and parses the GraphQL JSON response.
func ExecuteGraphQL(ctx context.Context, req Request, limits Limits) (*GraphQLResponse, error) {
	built, err := BuildGraphQLRequest(req)
	if err != nil {
		return nil, err
	}

	httpResp, err := ExecuteREST(ctx, built, limits)
	if err != nil {
		return nil, err
	}

	gqlResp := &GraphQLResponse{HTTP: httpResp}

	if len(bytes.TrimSpace(httpResp.Body)) > 0 {
		var envelope struct {
			Data       json.RawMessage `json:"data"`
			Errors     []GraphQLError  `json:"errors"`
			Extensions json.RawMessage `json:"extensions"`
		}

		if err := json.Unmarshal(httpResp.Body, &envelope); err == nil {
			gqlResp.Data = envelope.Data
			gqlResp.Errors = envelope.Errors
			gqlResp.Extensions = envelope.Extensions
		}
	}

	return gqlResp, nil
}

const graphqlIntrospectionQuery = `query IntrospectionQuery {
  __schema {
    queryType { name }
    mutationType { name }
    subscriptionType { name }
    types {
      ...FullType
    }
  }
}

fragment FullType on __Type {
  kind
  name
  description
  fields(includeDeprecated: true) {
    name
    description
    args {
      ...InputValue
    }
    type {
      ...TypeRef
    }
    isDeprecated
    deprecationReason
  }
  inputFields {
    ...InputValue
  }
  interfaces {
    ...TypeRef
  }
  enumValues(includeDeprecated: true) {
    name
    description
    isDeprecated
    deprecationReason
  }
  possibleTypes {
    ...TypeRef
  }
}

fragment InputValue on __InputValue {
  name
  description
  type { ...TypeRef }
  defaultValue
}

fragment TypeRef on __Type {
  kind
  name
  ofType {
    kind
    name
    ofType {
      kind
      name
      ofType {
        kind
        name
        ofType {
          kind
          name
          ofType {
            kind
            name
            ofType {
              kind
              name
              ofType {
                kind
                name
              }
            }
          }
        }
      }
    }
  }
}`

// Introspect runs the standard GraphQL __schema introspection query against endpoint
// and returns a normalized GraphQLSchema tree.
func Introspect(
	ctx context.Context,
	endpoint string,
	headers []KeyValue,
	auth AuthConfig,
	limits Limits,
) (*GraphQLSchema, error) {
	req := Request{
		Protocol: ProtocolGraphQL,
		Method:   http.MethodPost,
		URL:      endpoint,
		Headers:  headers,
		Auth:     auth,
		GraphQL: &GraphQLConfig{
			Query:         graphqlIntrospectionQuery,
			OperationName: "IntrospectionQuery",
		},
	}

	resp, err := ExecuteGraphQL(ctx, req, limits)
	if err != nil {
		return nil, err
	}

	if resp.HTTP.StatusCode < 200 || resp.HTTP.StatusCode >= 300 {
		return nil, fmt.Errorf("graphql introspection failed with HTTP %d", resp.HTTP.StatusCode)
	}

	if len(resp.Errors) > 0 && len(resp.Data) == 0 {
		return nil, fmt.Errorf("graphql introspection error: %s", resp.Errors[0].Message)
	}

	return ParseGraphQLIntrospection(resp.Data)
}

// ParseGraphQLIntrospection parses raw introspection response data (either the
// contents of "data" containing "__schema" or a direct "__schema" object).
func ParseGraphQLIntrospection(data []byte) (*GraphQLSchema, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, fmt.Errorf("%w: empty introspection payload", ErrInvalidJSON)
	}

	type namedRef struct {
		Name string `json:"name"`
	}

	type rawType struct {
		Kind          string              `json:"kind"`
		Name          string              `json:"name"`
		Description   string              `json:"description"`
		Fields        []GraphQLField      `json:"fields"`
		InputFields   []GraphQLInputValue `json:"inputFields"`
		EnumValues    []GraphQLEnumValue  `json:"enumValues"`
		Interfaces    []namedRef          `json:"interfaces"`
		PossibleTypes []namedRef          `json:"possibleTypes"`
	}

	type rawSchema struct {
		QueryType        *namedRef `json:"queryType"`
		MutationType     *namedRef `json:"mutationType"`
		SubscriptionType *namedRef `json:"subscriptionType"`
		Types            []rawType `json:"types"`
	}

	var wrapper struct {
		Data *struct {
			Schema *rawSchema `json:"__schema"`
		} `json:"data"`
		Schema *rawSchema `json:"__schema"`
	}

	if err := json.Unmarshal(data, &wrapper); err != nil {
		return nil, fmt.Errorf("%w: parse introspection response: %w", ErrInvalidJSON, err)
	}

	raw := wrapper.Schema
	if raw == nil && wrapper.Data != nil {
		raw = wrapper.Data.Schema
	}

	if raw == nil {
		return nil, fmt.Errorf("%w: introspection response missing __schema", ErrInvalidJSON)
	}

	schema := &GraphQLSchema{}
	if raw.QueryType != nil {
		schema.QueryType = raw.QueryType.Name
	}

	if raw.MutationType != nil {
		schema.MutationType = raw.MutationType.Name
	}

	if raw.SubscriptionType != nil {
		schema.SubscriptionType = raw.SubscriptionType.Name
	}

	for i := range raw.Types {
		t := &raw.Types[i]
		if strings.HasPrefix(t.Name, "__") {
			continue
		}

		gt := GraphQLType{
			Kind:        t.Kind,
			Name:        t.Name,
			Description: t.Description,
			Fields:      t.Fields,
			InputFields: t.InputFields,
			EnumValues:  t.EnumValues,
		}

		for _, iface := range t.Interfaces {
			if iface.Name != "" {
				gt.Interfaces = append(gt.Interfaces, iface.Name)
			}
		}

		for _, pt := range t.PossibleTypes {
			if pt.Name != "" {
				gt.PossibleTypes = append(gt.PossibleTypes, pt.Name)
			}
		}

		if t.Name == schema.QueryType && schema.QueryType != "" {
			schema.Queries = slices.Clone(t.Fields)
		}

		if t.Name == schema.MutationType && schema.MutationType != "" {
			schema.Mutations = slices.Clone(t.Fields)
		}

		if t.Name == schema.SubscriptionType && schema.SubscriptionType != "" {
			schema.Subscriptions = slices.Clone(t.Fields)
		}

		schema.Types = append(schema.Types, gt)
	}

	slices.SortFunc(schema.Types, func(a, b GraphQLType) int {
		return strings.Compare(a.Name, b.Name)
	})

	return schema, nil
}
