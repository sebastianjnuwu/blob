import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { BlobClient } from "../dist/index.mjs";

describe("System routes (health, version, metrics)", () => {
	it("calls GET /health, GET /version, and GET /metrics", async () => {
		const calls = [];
		const client = new BlobClient({
			baseUrl: "https://blob.example.com",
			apiKey: "k",
			fetch: async (url, init) => {
				calls.push({ url, method: init.method });
				return new Response(JSON.stringify({ ok: true }), {
					status: 200,
					headers: { "content-type": "application/json" },
				});
			},
		});

		await client.health();
		await client.version();
		await client.metrics();

		assert.deepEqual(calls, [
			{ url: "https://blob.example.com/health", method: "GET" },
			{ url: "https://blob.example.com/version", method: "GET" },
			{ url: "https://blob.example.com/metrics", method: "GET" },
		]);
	});
});
