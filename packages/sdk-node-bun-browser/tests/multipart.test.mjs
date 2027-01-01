import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { BlobClient } from "../dist/index.mjs";

describe("Multipart module (initiate, chunk, status, complete)", () => {
	it("runs full multipart upload flow", async () => {
		const calls = [];
		const client = new BlobClient({
			baseUrl: "https://blob.example.com",
			apiKey: "tenant-key",
			fetch: async (url, init) => {
				calls.push({ url, method: init.method });
				return new Response(JSON.stringify({ id: "mp-1" }), {
					status: 200,
					headers: { "content-type": "application/json" },
				});
			},
		});

		const { id } = await client.initiateMultipart({ filename: "big.bin", size: 1024 });
		await client.uploadChunk(id, new Uint8Array([1, 2, 3]), 0);
		await client.getMultipartStatus(id);
		await client.completeMultipart(id);

		assert.deepEqual(
			calls.map((c) => `${c.method} ${c.url}`),
			[
				"POST https://blob.example.com/blob/initiate",
				"PUT https://blob.example.com/blob/mp-1/chunk?index=0",
				"GET https://blob.example.com/blob/mp-1/status",
				"POST https://blob.example.com/blob/mp-1/complete",
			],
		);
	});
});
