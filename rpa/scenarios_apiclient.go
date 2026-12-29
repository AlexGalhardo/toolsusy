package main

func runAPIClientFull(r *robot) error {
	baseHTTP := r.mocks.HTTPURL()
	wsURL := r.mocks.WSURL()
	grpcAddr := r.mocks.GRPCAddr()

	samplePostman := `{"info":{"name":"RPA Postman"},"item":[{"name":"Health","request":{"method":"GET","url":{"raw":"` +
		baseHTTP + `/rest/health"}}}]}`
	sampleOpenAPI := `{"openapi":"3.0.0","info":{"title":"RPA OpenAPI","version":"1.0"},"servers":[{"url":"` +
		baseHTTP + `"}],"paths":{"/rest/spec":{"get":{"summary":"Spec Check"}}}}`

	return steps(
		r.pressStep("API Client"),
		r.seeStep("Copy as cURL"),
		r.captureStep("screen-apiclient"),

		// Toggle left drawer collapse & expand.
		r.pressStep("Toggle sidebar drawer"),
		r.pressStep("Toggle sidebar drawer"),

		// Environment editor: create QA env, add {{base_url}} & secret {{tok}}, toggle & remove secret, close.
		r.pressStep("Edit"),
		r.seeStep("Environment variables ({{var}})"),
		r.fillStep("New env name", "QA"),
		r.pressStep("Create"),
		r.pressAnyStep("QA"),
		r.fillStep("Variable key", "base_url"),
		r.fillStep("Variable value", baseHTTP),
		r.pressStep("Add variable"),
		r.seeStep("{{base_url}}"),
		r.fillStep("Variable key", "api_tok"),
		r.fillStep("Variable value", "secret-rpa-token"),
		r.pressRoleStep("checkBox", "Secret"),
		r.pressStep("Add variable"),
		r.seeStep("{{api_tok}}"),
		r.pressNthStep("button", "Toggle", 1),
		r.seeStep("Disabled"),
		r.pressStep("Remove variable api_tok"),
		r.pressStep("Close"),
		// Switch between env pills and keep QA active for {{base_url}} interpolation.
		r.pressAnyStep("No Env"),
		r.pressAnyStep("Local"),
		r.pressAnyStep("QA"),

		// REST: Params tab -> add/toggle/remove row.
		r.pressAnyStep("Params"),
		r.fillStep("Key", "mode"),
		r.fillStep("Value", "rpa"),
		r.pressStep("Add"),
		r.seeStep("mode"),
		r.pressStep("Toggle"),
		r.pressStep("Toggle"),
		r.pressStep("Remove mode"),
		// REST: Headers tab -> add header with secret checkbox -> remove.
		r.pressAnyStep("Headers"),
		r.fillStep("Header", "X-RPA-Test"),
		r.fillStep("Value", "1"),
		r.pressRoleStep("checkBox", "Secret"),
		r.pressStep("Add"),
		r.seeStep("X-RPA-Test"),
		r.pressStep("Remove X-RPA-Test"),
		// REST: Auth tab -> cycle Bearer, Basic, API Key (Header/Query), back to Bearer.
		r.pressAnyStep("Auth"),
		r.pressAnyStep("Bearer"),
		r.fillStep("Bearer token or {{token}}", "rpa-bearer-123"),
		r.pressAnyStep("Basic"),
		r.fillStep("Username", "rpauser"),
		r.fillStep("Password", "rpapass"),
		r.pressAnyStep("API Key"),
		r.fillStep("Key name", "X-API-Key"),
		r.fillStep("Key value", "k-123"),
		r.pressAnyStep("Query"),
		r.pressAnyStep("Header"),
		r.pressAnyStep("None"),
		// REST: Body tab -> cycle JSON, Text, Form (add row), Raw, back to JSON.
		r.pressAnyStep("Body"),
		r.pressAnyStep("Form"),
		r.fillStep("Key", "field1"),
		r.fillStep("Value", "val1"),
		r.pressStep("Add"),
		r.pressStep("Remove field1"),
		r.pressAnyStep("Text"),
		r.pressAnyStep("Raw"),
		r.pressAnyStep("JSON"),
		r.fillStep("Body", `{"from":"rpa","ok":true}`),
		// Change HTTP method to POST, use {{base_url}}/rest/items, and Send!
		r.selectStep("HTTP method", "POST"),
		r.writeStep("Request URL", "{{base_url}}/rest/items"),
		r.pressStep("Send"),
		r.seeStep("200 OK"),
		r.seeContainsStep("toolsusy-rpa"),
		r.captureStep("screen-apiclient-response"),
		// Inspect ALL 5 Response tabs (Raw, Headers, Trailers, Timings, Pretty) + Copy + Copy as cURL.
		r.pressAnyStep("Raw"),
		r.pressNthStep("radio", "Headers", 1),
		r.seeContainsStep("X-Toolsusy-Rpa"),
		r.pressAnyStep("Trailers"),
		r.pressAnyStep("Timings"),
		r.seeStep("TTFB"),
		r.pressAnyStep("Pretty"),
		r.pressStep("Copy"),
		r.seeStep("Response copied."),
		r.pressStep("Copy as cURL"),
		r.seeStep("cURL command copied."),

		// Save to Collection -> switch to History drawer tab -> back to Collections -> load & delete.
		r.fillStep("Request name", "RPA Items POST"),
		r.pressStep("Save"),
		r.seeStep("Saved RPA Items POST"),
		r.pressRoleStep("radio", "History"),
		r.pressRoleStep("radio", "Collections"),
		r.pressAnyStep("RPA Items POST"),
		r.pressStep("Delete RPA Items POST"),

		// Import drawer: test cURL, Postman v2.1, and OpenAPI 3.x imports!
		r.pressStep("Import"),
		r.seeStep("Import cURL, Postman, or OpenAPI"),
		r.fillStep("Import cURL, Postman, or OpenAPI", "curl -X GET "+baseHTTP+"/rest/imported"),
		r.pressNthStep("button", "Import", 1),
		r.seeStep("Imported cURL request."),
		r.pressStep("Import"),
		r.pressAnyStep("Postman v2.1"),
		r.fillStep("Import cURL, Postman, or OpenAPI", samplePostman),
		r.pressNthStep("button", "Import", 1),
		r.seeContainsStep("Imported RPA Postman"),
		r.pressStep("Import"),
		r.pressAnyStep("OpenAPI 3.x"),
		r.fillStep("Import cURL, Postman, or OpenAPI", sampleOpenAPI),
		r.pressNthStep("button", "Import", 1),
		r.seeContainsStep("Imported RPA OpenAPI"),

		// GraphQL: Introspect Schema + browse Queries + Variables + live Send!
		r.pressAnyStep("GraphQL"),
		r.fillStep("Request URL", baseHTTP+"/graphql"),
		r.pressStep("Introspect Schema"),
		r.pressAnyStep("Schema"),
		r.seeStep("Queries (1)"),
		r.seeStep("Mutations (1)"),
		r.pressAnyStep("viewer"),
		r.pressAnyStep("Variables"),
		r.fillStep("Variables", `{"id":"42"}`),
		r.pressStep("Send"),
		r.seeStep("200 OK"),
		r.seeContainsStep("toolsusy-rpa-user"),

		// JSON-RPC: MCP presets + live Single request + Notification checkbox + live Batch request!
		r.pressAnyStep("JSON-RPC"),
		r.fillStep("Request URL", baseHTTP+"/rpc"),
		r.pressStep("MCP initialize"),
		r.pressStep("MCP tools/list"),
		r.pressStep("MCP tools/call"),
		r.fillStep("Method name (e.g. tools/list)", "ping"),
		r.fillStep("JSON-RPC ID", "7"),
		r.fillStep("JSON-RPC params", `{"rpa":true}`),
		r.pressStep("Send"),
		r.seeStep("200 OK"),
		r.seeContainsStep("jsonrpc"),
		r.pressRoleStep("checkBox", "Notification (no ID)"),
		r.pressRoleStep("checkBox", "Notification (no ID)"),
		r.pressAnyStep("Batch"),
		r.fillStep("Batch", `[{"method":"ping","params":"{}","id":"1"},{"method":"status","params":"{}","id":"2"}]`),
		r.pressStep("Send"),
		r.seeStep("200 OK"),
		r.pressAnyStep("Single"),

		// gRPC: live Server Reflection + Services tab + select Echo + Metadata + live Unary Send!
		r.pressAnyStep("gRPC"),
		r.fillStep("gRPC target", grpcAddr),
		r.pressStep("Reflect"),
		r.pressAnyStep("Services"),
		r.seeStep("demo.v1.EchoService"),
		r.pressAnyStep("/demo.v1.EchoService/Echo"),
		r.pressAnyStep("Metadata"),
		r.fillStep("Header", "x-client"),
		r.fillStep("Value", "rpa"),
		r.pressStep("Add"),
		r.pressAnyStep("Message"),
		r.fillStep("Message", `{"message":"hello-rpa"}`),
		r.pressStep("Send"),
		r.seeContainsStep("echo:hello-rpa"),

		// WS / SSE: live WebSocket Connect + Send + Echo + Ping + Pause/Resume + Filter + Clear + Disconnect!
		r.pressAnyStep("WS / SSE"),
		r.pressAnyStep("WebSocket"),
		r.fillStep("Request URL", wsURL),
		r.pressStep("Connect"),
		r.seeStep("Connected"),
		r.fillStep("Message to send over WebSocket…", "hello-ws"),
		r.pressStep("Send"),
		r.seeContainsStep("echo:hello-ws"),
		r.pressStep("Ping"),
		r.pressStep("Pause"),
		r.pressStep("Pause"),
		r.fillStep("Filter messages…", "echo"),
		r.fillStep("Filter messages…", ""),
		r.pressStep("Clear"),
		r.pressStep("Disconnect"),

		// SSE: live Connect + receive event + Disconnect!
		r.pressAnyStep("SSE"),
		r.fillStep("Request URL", baseHTTP+"/sse"),
		r.pressStep("Connect"),
		r.seeContainsStep("rpa-sse-event"),
		r.pressStep("Disconnect"),

		// Restore REST + No Env cleanly.
		r.pressAnyStep("REST"),
		r.pressAnyStep("No Env"),
	)
}
