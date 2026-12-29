"""Minimalist API Client workbench screens for Toolsusy v0.13.0:
REST, GraphQL (+ Schema Explorer), JSON-RPC 2.0, gRPC (+ Reflection/.proto), WebSocket / SSE, and Environments + Import.
"""

from ds import (
	I,
	M,
	Node,
	R,
	T,
	button,
	button_width,
	checkbox,
	chips,
	field,
	hr,
	iconbtn,
	panel,
	segmented,
	switch,
	tag,
	tag_width,
	tw,
	vr,
)
from shell import View, base, header, scrim

PROTOCOLS = ["REST", "GraphQL", "JSON-RPC", "gRPC", "WS / SSE"]

COLLECTIONS = [
	(
		"Billing API",
		[
			("POST", "ok", "Create invoice"),
			("GET", "acc", "List customers"),
			("GQL", "acc", "Customer + orders"),
		],
	),
	(
		"Toolsusy Local",
		[
			("RPC", "warn", "MCP tools/list"),
			("SSE", "ok", "Conversion events"),
		],
	),
	(
		"gRPC Orders",
		[
			("gRPC", "acc", "OrderService/ListOrders"),
			("WS", "ok", "Live telemetry socket"),
		],
	),
]


def code_lines(x: float, y: float, w: float, h: float, lines: list[str], highlight_var: bool = False) -> list[Node]:
	out: list[Node] = []
	ly = y + 10
	for i, line in enumerate(lines, 1):
		if ly + 20 > y + h - 6:
			break
		out.append(M(x + 12, ly + 8, str(i).rjust(2), 12, "dim", 0, mono=True))
		stripped = line.lstrip(" ")
		indent = (len(line) - len(stripped)) * tw("0", 12, 0, True)
		color = "acc" if highlight_var and "{{" in stripped else "text"
		out.append(M(x + 42 + indent, ly + 8, stripped, 12, color, 0, w - 54 - indent, mono=True))
		ly += 20
	return out


def apiclient_chrome(
	v: View,
	proto_idx: int,
	active_item: str,
	env_label: str = "Staging · 6 vars",
) -> tuple[list[Node], float, float, float, float]:
	"""Returns (nodes, work_x, work_y, work_w, work_h) with the collapsible left collections drawer."""
	out = base(v, "apiclient", queue=1)
	out += header(
		v,
		"API Client",
		"Local-first REST, GraphQL, JSON-RPC 2.0, gRPC, WebSocket & SSE. Zero cloud lock-in; secrets sealed at rest.",
		actions=250,
	)
	out += button(v.right - 36 - 8 - 118, 32, "Copy cURL", "copy", "secondary", 36, 13, 118)
	out += button(v.right - 36 - 8 - 118 - 8 - 112, 32, "Envs & Import", "sliders-horizontal", "secondary", 36, 13, 112)

	y = 108
	h = v.bottom - y
	lw = 248 if v.compact else 276
	out.append(panel(v.x, y, lw, h))

	# Environment selector + edit button
	out += field(v.x + 12, y + 12, lw - 62, None, env_label, "globe", 34, 12, select=True)
	out += iconbtn(v.x + lw - 44, y + 12, "settings", 34, "muted", "bg", "line")

	# Collections / History toggle
	out += segmented(v.x + 12, y + 56, ["Collections", "History"], 0, lw - 24, 30, 12)

	# Quick import + new request row
	half = (lw - 32) / 2
	out += button(v.x + 12, y + 96, "New", "plus", "secondary", 30, 12, half)
	out += button(v.x + 20 + half, y + 96, "Import", "upload", "secondary", 30, 12, half)

	out.append(hr(v.x + 12, y + 136, lw - 24))
	cy = y + 148
	for folder, items in COLLECTIONS:
		if cy + 28 > y + h - 42:
			break
		out += [
			I(v.x + 14, cy + 3, "folder", 14, "dim"),
			T(v.x + 34, cy + 2, folder, 12, "dim", 1, lw - 48),
		]
		cy += 26
		for method, tone, label in items:
			if cy + 32 > y + h - 42:
				break
			on = label == active_item
			if on:
				out += [
					R(v.x + 8, cy, lw - 16, 30, "soft", 6, name="active req"),
					R(v.x, cy + 6, 3, 18, "acc", 1.5),
				]
			out.append(M(v.x + 16, cy + 15, method, 12, tone, 1, 40, mono=True))
			out.append(M(v.x + 60, cy + 15, label, 12, "text" if on else "muted", 1 if on else 0, lw - 72))
			cy += 32
		cy += 8

	# Local-first footer badge
	out += [
		hr(v.x + 12, y + h - 38, lw - 24),
		I(v.x + 14, y + h - 26, "lock", 14, "ok"),
		M(v.x + 34, y + h - 19, "Local SQLite · secrets encrypted", 12, "dim", 0, lw - 48),
	]

	wx = v.x + lw + 16
	ww = v.right - wx

	# Protocol switcher strip
	out += segmented(wx, y, PROTOCOLS, proto_idx, min(ww - 190, 520), 34, 13)
	out += tag(v.right - tag_width("Env: Staging", 12, "lock"), y + 6, "Env: Staging", "ok", "lock")
	return out, wx, y + 46, ww, h - 46


# ---------------------------------------------------------------- 60: REST ----


def apiclient_rest(v: View) -> list[Node]:
	out, x, y, w, h = apiclient_chrome(v, 0, "Create invoice")

	# Top Request Composer panel
	rh = round(h * 0.48)
	out.append(panel(x, y, w, rh))

	# Method + URL + Send
	out += field(x + 14, y + 14, 108, None, "POST", None, 38, 13, select=True, mono=True)
	send_w = 104
	save_w = 82
	url_w = w - 14 - 108 - 10 - 10 - send_w - 8 - save_w - 14
	out += field(x + 132, y + 14, url_w, None, "{{base_url}}/v1/invoices?expand=lines", "link", 38, 13, mono=True)
	out += button(x + w - 14 - send_w - 8 - save_w, y + 14, "Save", "save", "secondary", 38, 13, save_w)
	out += button(x + w - 14 - send_w, y + 14, "Send", "play", "primary", 38, 14, send_w)

	# Sub-tabs + {{var}} resolution hint
	ty = y + 64
	out += segmented(x + 14, ty, ["Params (1)", "Headers (3)", "Auth · Bearer", "Body · JSON"], 3, 456, 30, 12)
	out += tag(x + w - 14 - tag_width("{{base_url}} resolved", 12, "circle-check"), ty + 4, "{{base_url}} resolved", "ok", "circle-check")

	# Request body editor
	ey = ty + 40
	eh = rh - (ey - y) - 14
	out.append(R(x + 14, ey, w - 28, eh, "bg", 8, "line", name="req body"))
	req_json = [
		"{",
		'  "customer_id": "{{customer_id}}",',
		'  "currency": "BRL",',
		'  "items": [',
		'    { "sku": "pro-seat", "qty": 3, "unit_cents": 4900 }',
		"  ],",
		'  "idempotency_key": "inv_2026_12_29_001"',
		"}",
	]
	out += code_lines(x + 14, ey, w - 28, eh, req_json, highlight_var=True)

	# Bottom Response Inspector panel
	by = y + rh + 14
	bh = h - rh - 14
	out.append(panel(x, by, w, bh))

	out += tag(x + 14, by + 14, "200 OK", "ok", "circle-check", 12, 24)
	out.append(M(x + 114, by + 26, "142 ms  ·  DNS 8ms  TCP 14ms  TLS 22ms  TTFB 98ms  ·  4.2 KB  ·  HTTP/2", 12, "muted", 0, w - 410, mono=True))
	out += button(x + w - 14 - 84, by + 10, "Save", "download", "secondary", 30, 12, 84)
	out += button(x + w - 14 - 84 - 8 - 84, by + 10, "Copy", "copy", "secondary", 30, 12, 84)

	out += segmented(x + 14, by + 48, ["Pretty", "Raw", "Headers (9)", "Timings"], 0, 340, 30, 12)
	out += tag(x + w - 14 - tag_width("16 KB preview cap", 12), by + 52, "16 KB preview cap", "muted")

	rey = by + 88
	reh = bh - (rey - by) - 14
	out.append(R(x + 14, rey, w - 28, reh, "bg", 8, "line", name="resp body"))
	resp_json = [
		"{",
		'  "id": "inv_01JGQ9M8K2",',
		'  "status": "open",',
		'  "customer_id": "cus_8842",',
		'  "total_cents": 14700,',
		'  "currency": "BRL",',
		'  "hosted_url": "https://pay.acme.dev/inv_01JGQ9M8K2",',
		'  "created_at": "2026-12-29T15:28:14Z"',
		"}",
	]
	out += code_lines(x + 14, rey, w - 28, reh, resp_json)
	return out


# ---------------------------------------------------------------- 61: GraphQL -


def apiclient_graphql(v: View) -> list[Node]:
	out, x, y, w, h = apiclient_chrome(v, 1, "Customer + orders")

	schema_w = 320 if v.compact else 360
	main_w = w - schema_w - 14

	# Top Request panel (left)
	rh = round(h * 0.52)
	out.append(panel(x, y, main_w, rh))
	out += field(x + 14, y + 14, main_w - 140, None, "{{base_url}}/graphql", "link", 38, 13, mono=True)
	out += button(x + main_w - 116, y + 14, "Run", "play", "primary", 38, 14, 102)

	out += segmented(x + 14, y + 62, ["Query", "Variables", "Headers (2)", "Auth"], 0, 340, 30, 12)
	out.append(M(x + main_w - 190, y + 77, "Op: GetCustomerOrders", 12, "dim", 0, 176, "right", mono=True))

	# Split query + variables cleanly
	qh = round((rh - 112) * 0.65)
	out.append(R(x + 14, y + 102, main_w - 28, qh, "bg", 8, "line", name="gql query"))
	gql_query = [
		"query GetCustomerOrders($id: ID!, $limit: Int = 5) {",
		"  customer(id: $id) {",
		"    id",
		"    name",
		"    orders(first: $limit) {",
		"      id",
		"      totalCents",
		"      status",
		"    }",
		"  }",
		"}",
	]
	out += code_lines(x + 14, y + 102, main_w - 28, qh, gql_query)

	vy = y + 102 + qh + 10
	vh = rh - (vy - y) - 12
	out.append(R(x + 14, vy, main_w - 28, vh, "bg", 8, "line", name="gql vars"))
	out.append(T(x + 24, vy + 8, "VARIABLES (JSON)", 12, "dim", 1))
	out.append(T(x + 24, vy + 30, '{ "id": "cus_8842", "limit": 5 }', 12, "text", 0, main_w - 52, mono=True))

	# Bottom Response panel (left)
	by = y + rh + 14
	bh = h - rh - 14
	out.append(panel(x, by, main_w, bh))
	out += tag(x + 14, by + 14, "200 OK · 0 errors", "ok", "circle-check", 12, 24)
	out.append(M(x + 168, by + 26, "89 ms · 1.8 KB", 12, "muted", 0, 180, mono=True))
	out += button(x + main_w - 94, by + 10, "Copy", "copy", "secondary", 30, 12, 80)

	rey = by + 50
	reh = bh - 64
	out.append(R(x + 14, rey, main_w - 28, reh, "bg", 8, "line", name="gql resp"))
	gql_resp = [
		"{",
		'  "data": {',
		'    "customer": {',
		'      "id": "cus_8842",',
		'      "name": "Acme Labs",',
		'      "orders": [',
		'        { "id": "ord_901", "totalCents": 14700, "status": "PAID" },',
		'        { "id": "ord_887", "totalCents": 4900, "status": "PAID" }',
		"      ]",
		"    }",
		"  }",
		"}",
	]
	out += code_lines(x + 14, rey, main_w - 28, reh, gql_resp)

	# Right Schema Explorer panel (Apollo Sandbox style)
	sx = x + main_w + 14
	out.append(panel(sx, y, schema_w, h))
	out += [
		I(sx + 16, y + 17, "book-open", 16, "acc"),
		T(sx + 40, y + 16, "Schema Explorer", 15, "text", 1),
	]
	out += iconbtn(sx + schema_w - 44, y + 10, "refresh-cw", 30, "muted", "bg", "line")
	out += tag(sx + 16, y + 48, "Introspected · 14Q · 9M", "ok", "circle-check")
	out += field(sx + 16, y + 80, schema_w - 32, None, "Filter types & fields", "search", 32, 12, placeholder=True)
	out += segmented(sx + 16, y + 120, ["Query", "Mutation", "Types"], 0, schema_w - 32, 30, 12)

	sy = y + 164
	schema_fields = [
		("customer(id: ID!)", "Customer", "Fetch a customer record with billing history.", True),
		("invoice(id: ID!)", "Invoice", "Retrieve a single invoice by ID.", False),
		("invoices(status: Status)", "[Invoice!]!", "Paginated list of workspace invoices.", False),
		("usage(from: Date!)", "UsageStats", "Aggregated API usage metrics.", False),
		("health", "HealthCheck!", "Service liveness and version.", False),
	]
	for sig, ret, desc, selected in schema_fields:
		if sy + 68 > y + h - 16:
			break
		out.append(R(sx + 14, sy, schema_w - 28, 60, "soft" if selected else "bg", 8, "acc" if selected else "line"))
		out.append(T(sx + 24, sy + 9, sig, 12, "acc" if selected else "text", 1, schema_w - 120, mono=True))
		out.append(T(sx + 24, sy + 9, ret, 12, "muted", 0, schema_w - 48, "right", mono=True))
		out.append(T(sx + 24, sy + 32, desc, 12, "muted", 0, schema_w - 48))
		sy += 68
	return out


# ---------------------------------------------------------------- 62: JSON-RPC


def apiclient_jsonrpc(v: View) -> list[Node]:
	out, x, y, w, h = apiclient_chrome(v, 2, "MCP tools/list", "Local · 3 vars")

	rh = round(h * 0.50)
	out.append(panel(x, y, w, rh))
	out += field(x + 14, y + 14, w - 252, None, "http://127.0.0.1:8080/mcp", "link", 38, 13, mono=True)
	out += segmented(x + w - 228, y + 16, ["Single", "Batch"], 0, 114, 34, 12)
	out += button(x + w - 104, y + 14, "Call", "play", "primary", 38, 14, 90)

	# MCP presets + method bar
	py = y + 62
	out.append(M(x + 14, py + 15, "MCP Presets:", 12, "dim", 1))
	out += chips(x + 102, py, ["initialize", "tools/list", "tools/call", "resources/list"], 1, 28, 12, 8, limit=x + w - 230)
	out += checkbox(x + w - 210, py + 6, False, 16)
	out.append(M(x + w - 186, py + 14, "Notification (no id)", 12, "muted"))

	ey = py + 40
	eh = rh - (ey - y) - 14
	out.append(R(x + 14, ey, w - 28, eh, "bg", 8, "line", name="rpc req"))
	rpc_req = [
		"{",
		'  "jsonrpc": "2.0",',
		'  "id": 4,',
		'  "method": "tools/list",',
		'  "params": {',
		'    "cursor": null',
		"  }",
		"}",
	]
	out += code_lines(x + 14, ey, w - 28, eh, rpc_req)

	by = y + rh + 14
	bh = h - rh - 14
	out.append(panel(x, by, w, bh))
	out += tag(x + 14, by + 14, "200 OK · JSON-RPC result", "ok", "circle-check", 12, 24)
	out.append(M(x + 218, by + 26, "id: 4 · 11 ms · 2.1 KB · 0 protocol errors", 12, "muted", 0, 320, mono=True))
	out += button(x + w - 94, by + 10, "Copy", "copy", "secondary", 30, 12, 80)

	rey = by + 50
	reh = bh - 64
	out.append(R(x + 14, rey, w - 28, reh, "bg", 8, "line", name="rpc resp"))
	rpc_resp = [
		"{",
		'  "jsonrpc": "2.0",',
		'  "id": 4,',
		'  "result": {',
		'    "tools": [',
		'      { "name": "image_convert", "description": "Convert PNG, JPEG, WebP, AVIF" },',
		'      { "name": "image_vectorize", "description": "Trace raster images to SVG via vtracer" },',
		'      { "name": "pdf_merge", "description": "Merge multiple PDF documents locally" }',
		"    ]",
		"  }",
		"}",
	]
	out += code_lines(x + 14, rey, w - 28, reh, rpc_resp)
	return out


# ---------------------------------------------------------------- 63: gRPC ----


def apiclient_grpc(v: View) -> list[Node]:
	out, x, y, w, h = apiclient_chrome(v, 3, "OrderService/ListOrders")

	rh = round(h * 0.50)
	out.append(panel(x, y, w, rh))

	# Target + TLS toggle + Reflect / .proto + Invoke
	out += field(x + 14, y + 14, w - 456, None, "{{grpc_host}}:50051", "terminal", 38, 13, mono=True)
	out += segmented(x + w - 432, y + 16, ["Plaintext", "TLS"], 0, 138, 34, 12)
	out += button(x + w - 284, y + 14, "Reflect", "refresh-cw", "secondary", 38, 13, 96)
	out += button(x + w - 180, y + 14, ".proto", "file-text", "secondary", 38, 13, 76)
	out += button(x + w - 96, y + 14, "Invoke", "play", "primary", 38, 14, 82)

	# Service + Method dropdowns + Reflection status
	sy = y + 62
	half_s = (w - 28 - 12 - 178) / 2
	out += field(x + 14, sy, half_s, None, "orders.v1.OrderService", None, 34, 12, select=True, mono=True)
	out += field(x + 14 + half_s + 12, sy, half_s, None, "ListOrders (Server Stream)", None, 34, 12, select=True, mono=True)
	out += tag(x + w - 14 - tag_width("Reflected · 3 services", 12, "circle-check"), sy + 6, "Reflected · 3 services", "ok", "circle-check")

	out += segmented(x + 14, sy + 44, ["Message (JSON)", "Metadata (2)", "Deadline: 15s"], 0, 380, 30, 12)
	out += button(x + w - 14 - 166, sy + 44, "Generate skeleton", "wand-sparkles", "quiet", 30, 12, 166)

	ey = sy + 82
	eh = rh - (ey - y) - 14
	out.append(R(x + 14, ey, w - 28, eh, "bg", 8, "line", name="grpc msg"))
	grpc_req = [
		"{",
		'  "customerId": "cus_8842",',
		'  "pageSize": 3,',
		'  "includeCancelled": false',
		"}",
	]
	out += code_lines(x + 14, ey, w - 28, eh, grpc_req)

	# Bottom Response Inspector with Messages + Trailers side-by-side
	by = y + rh + 14
	bh = h - rh - 14
	out.append(panel(x, by, w, bh))
	out += tag(x + 14, by + 14, "gRPC OK (0)", "ok", "circle-check", 12, 24)
	out.append(M(x + 132, by + 26, "3 streamed messages · 64 ms · reflection v1", 12, "muted", 0, 340, mono=True))
	out += segmented(x + w - 14 - 280, by + 11, ["Messages (3)", "Headers", "Trailers (2)"], 0, 280, 30, 12)

	rey = by + 50
	reh = bh - 64
	tr_w = 270
	msg_w = w - 28 - tr_w - 12
	out.append(R(x + 14, rey, msg_w, reh, "bg", 8, "line", name="grpc stream"))
	grpc_resp = [
		'// Message #1 (+18 ms)',
		'{ "orderId": "ord_901", "status": "PAID", "totalCents": 14700 }',
		'// Message #2 (+39 ms)',
		'{ "orderId": "ord_887", "status": "PAID", "totalCents": 4900 }',
		'// Message #3 (+61 ms)',
		'{ "orderId": "ord_854", "status": "SHIPPED", "totalCents": 9800 }',
	]
	out += code_lines(x + 14, rey, msg_w, reh, grpc_resp)

	# Trailers mini-card
	tx = x + 14 + msg_w + 12
	out.append(R(tx, rey, tr_w, reh, "bg", 8, "line", name="trailers"))
	out.append(T(tx + 12, rey + 10, "RESPONSE TRAILERS", 12, "dim", 1))
	for i, (k, val) in enumerate([("grpc-status", "0 (OK)"), ("x-trace-id", "trc_994f1c2e"), ("x-node", "orders-eu-1")]):
		ty = rey + 36 + i * 32
		if ty + 24 > rey + reh - 8:
			break
		out += [
			T(tx + 12, ty, k, 12, "acc", 1, tr_w - 24, mono=True),
			T(tx + 12, ty + 14, val, 12, "muted", 0, tr_w - 24, mono=True),
		]
	return out


# ---------------------------------------------------------------- 64: WS / SSE


def apiclient_ws_sse(v: View) -> list[Node]:
	out, x, y, w, h = apiclient_chrome(v, 4, "Live telemetry socket")

	# Connection & Outbound panel
	rh = 186
	out.append(panel(x, y, w, rh))
	out += segmented(x + 14, y + 14, ["WebSocket", "SSE"], 0, 174, 38, 12)
	out += field(x + 198, y + 14, w - 344, None, "wss://stream.toolsusy.local/v1/events", "link", 38, 13, mono=True)
	out += button(x + w - 136, y + 14, "Disconnect", "square", "danger", 38, 13, 122)

	# Live status bar
	out += tag(x + 14, y + 64, "Connected · 02:14", "ok", "circle-check")
	out.append(M(x + 168, y + 75, "48 messages (45 in · 3 out) · ring buffer 48 / 2,000", 12, "muted", 0, 420, mono=True))
	out += button(x + w - 14 - 84, y + 60, "Ping", "zap", "secondary", 30, 12, 84)

	# Outbound message composer
	out += field(
		x + 14,
		y + 106,
		w - 130,
		"Send message (JSON / text)",
		'{"type":"subscribe","channel":"jobs.progress"}',
		None,
		36,
		12,
		mono=True,
	)
	out += button(x + w - 106, y + 128, "Send", "arrow-up", "primary", 36, 13, 92)

	# Live Stream Inspector
	by = y + rh + 14
	bh = h - rh - 14
	out.append(panel(x, by, w, bh))
	out += [
		T(x + 14, by + 16, "Live stream", 15, "text", 1),
		*field(x + 126, by + 10, 260, None, "Filter by event or text", "search", 32, 12, placeholder=True),
	]
	out += button(x + w - 14 - 118, by + 10, "Export JSONL", "download", "secondary", 32, 12, 118)
	out += button(x + w - 14 - 118 - 8 - 82, by + 10, "Clear", "trash-2", "quiet", 32, 12, 82)
	out += button(x + w - 14 - 118 - 8 - 82 - 8 - 88, by + 10, "Pause", "pause", "secondary", 32, 12, 88)

	ly = by + 54
	events = [
		("15:28:14.201", "IN", "ok", "event: progress", '{"job_id":"job_81a","percent":62,"eta_s":20}'),
		("15:28:13.840", "IN", "ok", "event: progress", '{"job_id":"job_81a","percent":55,"eta_s":24}'),
		("15:28:12.104", "OUT", "acc", "ws: text", '{"type":"subscribe","channel":"jobs.progress"}'),
		("15:28:11.990", "IN", "ok", "ws: pong", "latency 4.2 ms"),
		("15:28:11.985", "OUT", "acc", "ws: ping", "keepalive"),
		("15:28:10.412", "IN", "ok", "event: ready", '{"server":"toolsusy-v0.13.0","protocol":"ws"}'),
		("15:28:09.100", "IN", "warn", "event: retry", "retry: 3000 ms · id: evt_0041"),
	]
	for ts, direction, tone, kind, payload in events:
		if ly + 40 > by + bh - 12:
			break
		out.append(hr(x + 14, ly, w - 28))
		out.append(M(x + 14, ly + 20, ts, 12, "dim", 0, 100, mono=True))
		out += tag(x + 120, ly + 9, direction, tone, "arrow-down" if direction == "IN" else "arrow-up", 12, 22)
		out.append(M(x + 190, ly + 20, kind, 12, "text", 1, 130, mono=True))
		out.append(M(x + 328, ly + 20, payload, 12, "muted", 0, w - 350, mono=True))
		ly += 40
	return out


# ---------------------------------------------------------------- 65: Envs ----


def apiclient_environments(v: View) -> list[Node]:
	out = apiclient_rest(v) + [scrim(v)]
	mw = min(v.w - 140, 1060)
	mh = min(v.h - 120, 680)
	mx = (v.w - mw) / 2
	my = (v.h - mh) / 2
	out.append(R(mx, my, mw, mh, "surface", 14, "line", name="env dialog"))
	out += [
		I(mx + 24, my + 24, "sliders-horizontal", 20, "acc"),
		T(mx + 54, my + 22, "Environments, Encrypted Secrets & Import", 18, "text", 2, mw - 120),
		T(
			mx + 54,
			my + 48,
			"Variables resolve {{name}} deterministically. Secret values are sealed via APP_KEY and masked on export.",
			12,
			"muted",
			0,
			mw - 120,
		),
	]
	out += iconbtn(mx + mw - 46, my + 16, "x", 32)
	out.append(hr(mx, my + 78, mw))

	# Left pane: Environments & variables table
	left_w = round(mw * 0.61)
	lx = mx + 24
	ly = my + 94
	out += chips(lx, ly, ["No Env", "Local", "Staging (Active)", "Production"], 2, 30, 12, 8, limit=mx + left_w - 12)
	out += button(mx + left_w - 110, ly, "+ Variable", "plus", "secondary", 30, 12, 96)

	ty = ly + 44
	tw_box = left_w - 38
	out.append(R(lx, ty, tw_box, 310, "bg", 8, "line", name="vars table"))
	out += [
		T(lx + 14, ty + 12, "VARIABLE", 12, "dim", 1),
		T(lx + 168, ty + 12, "VALUE", 12, "dim", 1),
		T(lx + tw_box - 126, ty + 12, "SECRET", 12, "dim", 1),
	]
	env_vars = [
		("base_url", "https://staging.acme.dev", False),
		("api_token", "••••••••••••••••••••9f2a", True),
		("customer_id", "cus_8842", False),
		("grpc_host", "staging-grpc.acme.dev", False),
		("webhook_secret", "••••••••••••••••••••c41b", True),
		("org_slug", "acme-labs", False),
	]
	ry = ty + 38
	for k, val, is_secret in env_vars:
		out.append(hr(lx, ry, tw_box))
		out.append(M(lx + 14, ry + 22, "{{" + k + "}}", 12, "acc", 1, 146, mono=True))
		out.append(M(lx + 168, ry + 22, val, 12, "muted" if is_secret else "text", 0, tw_box - 310, mono=True))
		if is_secret:
			out += tag(lx + tw_box - 134, ry + 11, "Sealed", "ok", "lock", 12, 22)
		else:
			out += tag(lx + tw_box - 134, ry + 11, "Plain", "muted", None, 12, 22)
		out += iconbtn(lx + tw_box - 42, ry + 7, "trash-2", 28)
		ry += 44

	# Safe export toggle
	ey = ty + 328
	out += switch(lx, ey, True)
	out.append(T(lx + 46, ey + 1, "Mask secret values when exporting Collection / Environment JSON", 13, "text", 0, tw_box - 50))
	out += button(lx, ey + 38, "Export Toolsusy JSON", "download", "secondary", 34, 12, 174)
	out += button(lx + 184, ey + 38, "Export Postman v2.1", "download", "secondary", 34, 12, 170)

	# Divider
	dx = mx + left_w
	out.append(vr(dx, my + 78, mh - 78))

	# Right pane: Import cURL / Postman / OpenAPI
	rx = dx + 20
	rw = mw - left_w - 44
	out += [
		T(rx, ly + 4, "Import into collection", 15, "text", 1),
		*segmented(rx, ly + 36, ["cURL", "Postman v2.1", "OpenAPI 3.x"], 0, rw, 32, 12),
	]
	out.append(R(rx, ly + 82, rw, 230, "bg", 8, "line", name="import box"))
	curl_sample = [
		"curl -X POST https://api.acme.dev/inv \\",
		'  -H "Authorization: Bearer $TOKEN" \\',
		'  -H "Content-Type: application/json" \\',
		'  -d \'{"customer_id":"cus_8842"}\'',
	]
	out += code_lines(rx, ly + 82, rw, 230, curl_sample)
	out += field(rx, ly + 326, rw, "Target collection", "Billing API", "folder", 36, 13, select=True)
	out += button(rx, ly + 402, "Import request", "upload", "primary", 38, 14, rw)
	out += [
		I(rx, ly + 454, "shield-check", 14, "ok"),
		T(rx + 22, ly + 453, "Parsed 100% locally. No external network calls.", 12, "dim", 0, rw - 24),
	]
	return out


SCREENS = [
	("60-api-client-rest", apiclient_rest),
	("61-api-client-graphql", apiclient_graphql),
	("62-api-client-jsonrpc", apiclient_jsonrpc),
	("63-api-client-grpc", apiclient_grpc),
	("64-api-client-ws-sse", apiclient_ws_sse),
	("65-api-client-environments", apiclient_environments),
]
