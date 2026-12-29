package apiclientlab

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestPostmanImportExportAndSafeSecrets(t *testing.T) {
	t.Parallel()

	raw := `{
		"info": {
			"name": "Demo API",
			"description": "Collection description",
			"schema": "https://schema.getpostman.com/json/collection/v2.1.0/collection.json"
		},
		"auth": {
			"type": "bearer",
			"bearer": [{"key": "token", "value": "root-secret", "type": "string"}]
		},
		"variable": [
			{"key": "base_url", "value": "https://api.example.test"},
			{"key": "api_secret", "value": "top-secret", "type": "secret"}
		],
		"item": [
			{
				"name": "Users",
				"item": [
					{
						"name": "Nested",
						"item": [
							{
								"name": "Create User",
								"request": {
									"method": "POST",
									"header": [
										{"key": "Content-Type", "value": "application/json"},
										{"key": "X-Off", "value": "nope", "disabled": true}
									],
									"url": {
										"raw": "{{base_url}}/users?active=true",
										"query": [{"key": "active", "value": "true"}]
									},
									"body": {
										"mode": "raw",
										"raw": "{\"name\":\"alice\"}",
										"options": {"raw": {"language": "json"}}
									}
								}
							}
						]
					},
					{
						"name": "GraphQL Viewer",
						"request": {
							"method": "POST",
							"url": "{{base_url}}/graphql",
							"body": {
								"mode": "graphql",
								"graphql": {
									"query": "{ viewer { id } }",
									"variables": "{\"limit\":5}"
								}
							}
						}
					},
					{
						"name": "Form Upload",
						"request": {
							"method": "POST",
							"url": "{{base_url}}/upload",
							"auth": {
								"type": "apikey",
								"apikey": [
									{"key": "key", "value": "X-API-Key"},
									{"key": "value", "value": "item-key"},
									{"key": "in", "value": "header"}
								]
							},
							"body": {
								"mode": "formdata",
								"formdata": [
									{"key": "title", "value": "hello", "type": "text"},
									{"key": "file", "src": "/tmp/a.png", "type": "file"}
								]
							}
						}
					}
				]
			}
		]
	}`

	col, err := ImportPostmanCollection([]byte(raw))
	if err != nil {
		t.Fatalf("ImportPostmanCollection failed: %v", err)
	}

	if col.Name != "Demo API" || len(col.Items) != 3 || len(col.Variables) != 2 {
		t.Fatalf(
			"unexpected imported collection: name=%q items=%d vars=%d",
			col.Name,
			len(col.Items),
			len(col.Variables),
		)
	}

	first := col.Items[0]
	if first.FolderPath != "Users/Nested" || first.Request.Auth.Type != AuthBearer ||
		first.Request.Auth.Token != "root-secret" {
		t.Fatalf("unexpected first item: %+v", first)
	}

	if first.Request.Body.Mode != BodyJSON || len(first.Request.Headers) != 2 || first.Request.Headers[1].Enabled {
		t.Fatalf("unexpected first request headers/body: %+v", first.Request)
	}

	gqlItem := col.Items[1]
	if gqlItem.Request.Protocol != ProtocolGraphQL || gqlItem.Request.GraphQL == nil ||
		gqlItem.Request.GraphQL.Query != "{ viewer { id } }" {
		t.Fatalf("unexpected graphql item: %+v", gqlItem)
	}

	uploadItem := col.Items[2]
	if uploadItem.Request.Auth.Type != AuthAPIKey || uploadItem.Request.Auth.APIKeyValue != "item-key" ||
		uploadItem.Request.Body.Mode != BodyMultipart || !uploadItem.Request.Body.Multipart[1].IsFile {
		t.Fatalf("unexpected upload item: %+v", uploadItem)
	}

	// Safe export (default IncludeSecrets: false) must blank all secrets.
	safePM, err := ExportPostmanCollection(*col, ExportOptions{})
	if err != nil {
		t.Fatalf("ExportPostmanCollection safe failed: %v", err)
	}

	if strings.Contains(string(safePM), "root-secret") || strings.Contains(string(safePM), "top-secret") ||
		strings.Contains(string(safePM), "item-key") {
		t.Fatalf("safe Postman export leaked secret: %s", string(safePM))
	}

	// Re-import exported Postman collection preserves folder hierarchy and items.
	reimported, err := ImportPostmanCollection(safePM)
	if err != nil {
		t.Fatalf("re-import Postman failed: %v", err)
	}

	if len(reimported.Items) != 3 || reimported.Items[0].FolderPath != "Users/Nested" {
		t.Fatalf("re-imported structure mismatch: %+v", reimported.Items)
	}

	// Toolsusy Collection export safe vs include secrets.
	safeToolsusy, err := ExportToolsusyCollection(*col, ExportOptions{})
	if err != nil {
		t.Fatalf("ExportToolsusyCollection safe failed: %v", err)
	}

	if strings.Contains(string(safeToolsusy), "root-secret") || strings.Contains(string(safeToolsusy), "top-secret") {
		t.Fatalf("safe Toolsusy export leaked secret: %s", string(safeToolsusy))
	}

	fullToolsusy, err := ExportToolsusyCollection(*col, ExportOptions{IncludeSecrets: true})
	if err != nil {
		t.Fatalf("ExportToolsusyCollection full failed: %v", err)
	}

	if !strings.Contains(string(fullToolsusy), "root-secret") || !strings.Contains(string(fullToolsusy), "top-secret") {
		t.Fatalf("full Toolsusy export missing expected secrets")
	}

	decoded, err := ImportToolsusyCollection(fullToolsusy)
	if err != nil {
		t.Fatalf("ImportToolsusyCollection failed: %v", err)
	}

	if decoded.Name != col.Name || len(decoded.Items) != len(col.Items) {
		t.Fatalf("Toolsusy round-trip mismatch: %+v", decoded)
	}
}

func TestImportOpenAPIYAMLAndJSON(t *testing.T) {
	t.Parallel()

	yamlSpec := `
openapi: 3.0.3
info:
  title: Petstore Mini
  description: Sample spec
servers:
  - url: https://pets.example.test/v1
security:
  - bearerAuth: []
paths:
  /pets/{id}:
    get:
      tags: [Pets]
      summary: Get pet by ID
      parameters:
        - name: verbose
          in: query
          required: true
          schema:
            type: boolean
            default: true
        - name: X-Trace
          in: header
          schema:
            type: string
            format: uuid
  /pets:
    post:
      tags: [Pets]
      summary: Create pet
      requestBody:
        required: true
        content:
          application/json:
            schema:
              $ref: '#/components/schemas/PetInput'
components:
  securitySchemes:
    bearerAuth:
      type: http
      scheme: bearer
  schemas:
    PetInput:
      type: object
      properties:
        name:
          type: string
          example: Milo
        ownerEmail:
          type: string
          format: email
        tags:
          type: array
          items:
            type: string
        parent:
          $ref: '#/components/schemas/PetInput'
`

	col, err := ImportOpenAPI([]byte(yamlSpec))
	if err != nil {
		t.Fatalf("ImportOpenAPI YAML failed: %v", err)
	}

	if col.Name != "Petstore Mini" || len(col.Items) != 2 {
		t.Fatalf("unexpected OpenAPI collection: name=%q items=%d", col.Name, len(col.Items))
	}

	// Paths sorted: /pets comes before /pets/{id}.
	postItem := col.Items[0]
	if postItem.FolderPath != "Pets" || postItem.Request.Method != http.MethodPost ||
		postItem.Request.Auth.Type != AuthBearer {
		t.Fatalf("unexpected POST item: %+v", postItem)
	}

	if postItem.Request.Body.Mode != BodyJSON {
		t.Fatalf("expected JSON body, got %q", postItem.Request.Body.Mode)
	}

	var bodyObj map[string]any
	if err := json.Unmarshal([]byte(postItem.Request.Body.Raw), &bodyObj); err != nil {
		t.Fatalf("generated body invalid JSON: %v\n%s", err, postItem.Request.Body.Raw)
	}

	if bodyObj["name"] != "Milo" || bodyObj["ownerEmail"] != "user@example.com" {
		t.Fatalf("unexpected generated body: %+v", bodyObj)
	}

	getItem := col.Items[1]
	if getItem.Request.URL != "https://pets.example.test/v1/pets/{{id}}" {
		t.Fatalf("GET URL = %q", getItem.Request.URL)
	}

	if len(getItem.Request.QueryParams) != 1 || getItem.Request.QueryParams[0].Key != "verbose" {
		t.Fatalf("unexpected query params: %+v", getItem.Request.QueryParams)
	}

	// OpenAPI 3.1 JSON with type array ["string", "null"].
	jsonSpec := `{
		"openapi": "3.1.0",
		"info": {"title": "JSON API"},
		"paths": {
			"/items": {
				"post": {
					"operationId": "createItem",
					"requestBody": {
						"content": {
							"application/json": {
								"schema": {
									"type": "object",
									"properties": {
										"label": {"type": ["string", "null"]}
									}
								}
							}
						}
					}
				}
			}
		}
	}`

	col31, err := ImportOpenAPI([]byte(jsonSpec))
	if err != nil {
		t.Fatalf("ImportOpenAPI 3.1 JSON failed: %v", err)
	}

	if col31.Name != "JSON API" || len(col31.Items) != 1 ||
		!strings.Contains(col31.Items[0].Request.Body.Raw, `"label"`) {
		t.Fatalf("unexpected OpenAPI 3.1 result: %+v", col31)
	}
}

func TestImportCURLItem(t *testing.T) {
	t.Parallel()

	item, err := ImportCURLItem(`curl -X DELETE https://api.example.test/v1/tasks/9`, "")
	if err != nil {
		t.Fatalf("ImportCURLItem failed: %v", err)
	}

	if item.Name != "DELETE /v1/tasks/9" || item.Request.Method != http.MethodDelete {
		t.Fatalf("unexpected item: %+v", item)
	}
}
