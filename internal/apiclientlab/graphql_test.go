package apiclientlab

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGraphQLValidationAndExecution(t *testing.T) {
	t.Parallel()

	// Validation errors.
	if _, err := BuildGraphQLRequest(
		Request{Protocol: ProtocolGraphQL, URL: "http://example.test"},
	); !errors.Is(
		err,
		ErrInvalidRequest,
	) {
		t.Fatalf("expected ErrInvalidRequest for nil config, got %v", err)
	}

	if _, err := BuildGraphQLRequest(Request{
		Protocol: ProtocolGraphQL,
		URL:      "http://example.test",
		GraphQL:  &GraphQLConfig{Query: "{ viewer { id } }", Variables: `[1,2,3]`},
	}); !errors.Is(err, ErrInvalidJSON) {
		t.Fatalf("expected ErrInvalidJSON for array variables, got %v", err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Query         string         `json:"query"`
			OperationName string         `json:"operationName"`
			Variables     map[string]any `json:"variables"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]any{
			"data": map[string]any{
				"user": map[string]any{
					"id": body.Variables["id"],
					"op": body.OperationName,
				},
			},
			"errors": []map[string]any{
				{"message": "partial warning", "locations": []map[string]int{{"line": 1, "column": 3}}},
			},
		}); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	}))
	defer srv.Close()

	resp, err := ExecuteGraphQL(t.Context(), Request{
		Protocol: ProtocolGraphQL,
		URL:      srv.URL,
		GraphQL: &GraphQLConfig{
			Query:         "query GetUser($id: ID!) { user(id: $id) { id } }",
			OperationName: "GetUser",
			Variables:     `{"id": "u-7"}`,
		},
	}, Limits{})
	if err != nil {
		t.Fatalf("ExecuteGraphQL failed: %v", err)
	}

	if resp.HTTP.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.HTTP.StatusCode)
	}

	if len(resp.Errors) != 1 || resp.Errors[0].Message != "partial warning" {
		t.Fatalf("unexpected errors: %+v", resp.Errors)
	}

	var data map[string]map[string]any
	if err := json.Unmarshal(resp.Data, &data); err != nil {
		t.Fatalf("decode data: %v", err)
	}

	if data["user"]["id"] != "u-7" || data["user"]["op"] != "GetUser" {
		t.Fatalf("unexpected data: %+v", data)
	}
}

func TestGraphQLIntrospect(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer gql-tok" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"data": {
				"__schema": {
					"queryType": {"name": "Query"},
					"mutationType": {"name": "Mutation"},
					"subscriptionType": null,
					"types": [
						{"kind": "OBJECT", "name": "__Schema", "fields": []},
						{
							"kind": "OBJECT",
							"name": "Query",
							"fields": [
								{
									"name": "items",
									"description": "List items",
									"args": [
										{"name": "limit", "type": {"kind": "SCALAR", "name": "Int"}}
									],
									"type": {
										"kind": "NON_NULL",
										"ofType": {
											"kind": "LIST",
											"ofType": {
												"kind": "NON_NULL",
												"ofType": {"kind": "SCALAR", "name": "String"}
											}
										}
									}
								}
							]
						},
						{
							"kind": "OBJECT",
							"name": "Mutation",
							"fields": [
								{
									"name": "createItem",
									"type": {"kind": "OBJECT", "name": "Item"}
								}
							]
						},
						{
							"kind": "ENUM",
							"name": "Status",
							"enumValues": [{"name": "ACTIVE"}, {"name": "ARCHIVED"}]
						}
					]
				}
			}
		}`))
	}))
	defer srv.Close()

	schema, err := Introspect(
		t.Context(),
		srv.URL,
		nil,
		AuthConfig{Type: AuthBearer, Token: "gql-tok"},
		Limits{},
	)
	if err != nil {
		t.Fatalf("Introspect failed: %v", err)
	}

	if schema.QueryType != "Query" || schema.MutationType != "Mutation" {
		t.Fatalf("root types = %q/%q", schema.QueryType, schema.MutationType)
	}

	if len(schema.Queries) != 1 || schema.Queries[0].Name != "items" {
		t.Fatalf("unexpected queries: %+v", schema.Queries)
	}

	if got := schema.Queries[0].Type.String(); got != "[String!]!" {
		t.Fatalf("type string = %q, want [String!]!", got)
	}

	if len(schema.Mutations) != 1 || schema.Mutations[0].Name != "createItem" {
		t.Fatalf("unexpected mutations: %+v", schema.Mutations)
	}

	// Built-in __Schema must be excluded and types sorted alphabetically.
	if len(schema.Types) != 3 || schema.Types[0].Name != "Mutation" || schema.Types[1].Name != "Query" ||
		schema.Types[2].Name != "Status" {
		t.Fatalf("unexpected types: %+v", schema.Types)
	}
}
