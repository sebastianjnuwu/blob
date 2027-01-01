import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { BlobClient } from "../dist/index.mjs";

describe("Folders module (renameFolder, deleteFolder)", () => {
	it("calls POST /blob/folders/rename and DELETE /blob/folders", async () => {
		const calls = [];
		const client = new BlobClient({
			baseUrl: "https://blob.example.com",
			apiKey: "tenant-key",
			fetch: async (url, init) => {
				calls.push({ url, method: init.method });
				return new Response(JSON.stringify({ ok: true }), {
					status: 200,
					headers: { "content-type": "application/json" },
				});
			},
		});

		await client.renameFolder("old/", "new/");
		await client.deleteFolder("new/");

		assert.deepEqual(
			calls.map((c) => `${c.method} ${c.url}`),
			[
				"POST https://blob.example.com/blob/folders/rename",
				"DELETE https://blob.example.com/blob/folders?prefix=new%2F",
			],
		);
	});
});
