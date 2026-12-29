import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { test } from "node:test";
import { samples, type SampleRequest } from "./code-samples.ts";

const post: SampleRequest = {
	method: "POST",
	url: "http://localhost:3000/api/v1/tools/pdf-crop",
	query: [],
	body: { upload_id: "01JQ8Z5X0K7M3N9P2R4T6V8W0Y", note: 'it\'s "quoted"', ok: true, none: null, list: [1, 2] },
	json: true,
};
const get: SampleRequest = {
	method: "GET",
	url: "http://localhost:3000/api/v1/conversions/CONVERSION_ID/result",
	query: [{ name: "download", value: "1" }],
	json: false,
};
const anonymous: SampleRequest = {
	method: "GET",
	url: "http://localhost:3000/api/v1/tools",
	query: [],
	json: true,
	anonymous: true,
};

test("every authenticated sample sends the bearer secret from the environment", () => {
	for (const request of [post, get]) {
		const list = samples(request);
		assert.deepEqual(
			list.map((s) => s.label),
			["curl", "Python", "JavaScript", "Go", "PHP", "Java", "C#", "Ruby"],
		);
		for (const s of list) {
			assert.match(s.code, /Bearer/, `${s.label} has no bearer header`);
			assert.match(s.code, /TOOLSUSY_API_KEY/, `${s.label} does not read the secret from the environment`);
			assert.ok(s.code.includes(request.url), `${s.label} lacks the url`);
		}
	}
});

test("an anonymous sample omits the authorization header and secret variable", () => {
	for (const s of samples(anonymous)) {
		assert.doesNotMatch(s.code, /Authorization|TOOLSUSY_API_KEY/, `${s.label} should not send auth`);
	}
});

test("a body goes out as JSON with its content type, and a request without one sends none", () => {
	for (const s of samples(post)) if (s.label !== "Python") assert.match(s.code, /application\/json/, s.label);
	for (const s of samples(get)) assert.doesNotMatch(s.code, /Content-Type/, s.label);
});

function run(command: string, args: string[]): { status: number | null; found: boolean } {
	const r = spawnSync(command, args, { encoding: "utf8" });
	return { status: r.status, found: !r.error };
}

function findPython(): string | undefined {
	for (const cmd of ["python3", "python"]) {
		const probe = run(cmd, ["--version"]);
		if (probe.found && probe.status === 0) return cmd;
	}
	return undefined;
}

test("the JavaScript samples are valid modules", () => {
	const dir = fs.mkdtempSync(path.join(os.tmpdir(), "samples-"));
	try {
		for (const [i, request] of [post, get, anonymous].entries()) {
			const file = path.join(dir, `s${i}.mjs`);
			fs.writeFileSync(file, samples(request)[2].code);
			assert.equal(run(process.execPath, ["--check", file]).status, 0);
		}
	} finally {
		fs.rmSync(dir, { recursive: true, force: true });
	}
});

test("the Python and Go samples parse when the tools are installed", (t) => {
	const dir = fs.mkdtempSync(path.join(os.tmpdir(), "samples-"));
	const pythonCmd = findPython();
	try {
		for (const [i, request] of [post, get, anonymous].entries()) {
			const [, py, , go] = samples(request);
			const pyFile = path.join(dir, `s${i}.py`);
			fs.writeFileSync(pyFile, py.code);
			if (pythonCmd) assert.equal(run(pythonCmd, ["-m", "py_compile", pyFile]).status, 0, "python");
			else t.diagnostic("python is not installed");

			const goFile = path.join(dir, `s${i}.go`);
			fs.writeFileSync(goFile, go.code);
			const gofmt = run("gofmt", ["-e", goFile]);
			if (gofmt.found && gofmt.status !== 9009) assert.equal(gofmt.status, 0, "go");
			else t.diagnostic("gofmt is not installed");
		}
	} finally {
		fs.rmSync(dir, { recursive: true, force: true });
	}
});
