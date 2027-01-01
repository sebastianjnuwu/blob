import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { BlobClient } from "../dist/index.mjs";

describe("Objects module (upload, list, get, download, update, sign, delete)", () => {
	it("exercises all object routes and URL helpers", async () => {
		const calls = [];
		const client = new BlobClient({
			baseUrl: "https://blob.example.com",
			apiKey: "tenant-key",
			fetch: async (url, init) => {
				calls.push({ url, method: init.method });
				return new Response(JSON.stringify({ id: "obj-1", download_url: "https://dl" }), {
					status: 200,
					headers: { "content-type": "application/json" },
				});
			},
		});

		await client.upload("hello", { key: "a/hello.txt", bucket: "public" });
		await client.list({ prefix: "a/", bucket: "public", page: 1, limit: 10 });
		await client.get("obj-1");
		await client.download("obj-1", { grant_id: "g-1", expires: 123, signature: "sig" });
		await client.update("obj-1", { key: "a/renamed.txt" });
		await client.sign("obj-1", { expires_hours: 24, max_downloads: 3, grant_id: "g-1" });
		await client.delete("obj-1");

		assert.equal(client.getUrl("obj-1"), "https://blob.example.com/blob/obj-1");
		assert.equal(
			client.getDownloadUrl("obj-1", { grant_id: "g-1" }),
			"https://blob.example.com/blob/obj-1/download?grant_id=g-1",
		);
		assert.equal(client.getViewUrl("obj-1"), "https://blob.example.com/blob/obj-1/view");

		assert.deepEqual(
			calls.map((c) => `${c.method} ${c.url}`),
			[
				"PUT https://blob.example.com/blob",
				"GET https://blob.example.com/blob?prefix=a%2F&bucket=public&page=1&limit=10",
				"GET https://blob.example.com/blob/obj-1",
				"GET https://blob.example.com/blob/obj-1/download?grant_id=g-1&expires=123&signature=sig",
				"POST https://blob.example.com/blob/obj-1",
				"POST https://blob.example.com/blob/obj-1/sign",
				"DELETE https://blob.example.com/blob/obj-1",
			],
		);
	});
});
