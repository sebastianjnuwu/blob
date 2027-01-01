import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { BlobApiError, BlobClient } from "../dist/index.mjs";

describe("BlobClient", () => {
	it("builds direct blob URLs", () => {
		const client = new BlobClient({ baseUrl: "https://blob.example.com/" });
		assert.equal(
			client.getUrl("abc-123"),
			"https://blob.example.com/blob/abc-123",
		);
	});

	it("sends bearer token on list and masterToken on admin.listUsers", async () => {
		const calls = [];
		const mockFetch = async (url, init) => {
			calls.push({
				url,
				headers: Object.fromEntries(init.headers.entries()),
				method: init.method,
			});
			return new Response(JSON.stringify({ items: [] }), {
				status: 200,
				headers: { "content-type": "application/json" },
			});
		};

		const client = new BlobClient({
			baseUrl: "https://blob.example.com",
			apiKey: "tenant-key",
			masterToken: "master-key",
			fetch: mockFetch,
		});

		await client.list({ prefix: "avatars/", limit: 10 });
		await client.admin.listUsers({ status: "active" });

		assert.equal(
			calls[0].url,
			"https://blob.example.com/blob?prefix=avatars%2F&limit=10",
		);
		assert.equal(calls[0].headers.authorization, "Bearer tenant-key");
		assert.equal(
			calls[1].url,
			"https://blob.example.com/admin/users?status=active",
		);
		assert.equal(calls[1].headers.authorization, "Bearer master-key");
	});

	it("throws BlobApiError on non-2xx JSON response", async () => {
		const mockFetch = async () =>
			new Response(
				JSON.stringify({ error: "Quota exceeded", code: "QUOTA_EXCEEDED" }),
				{
					status: 413,
					headers: { "content-type": "application/json" },
				},
			);

		const client = new BlobClient({
			baseUrl: "https://blob.example.com",
			apiKey: "tenant-key",
			fetch: mockFetch,
		});

		await assert.rejects(
			() => client.upload("hello", { key: "hello.txt" }),
			(err) =>
				err instanceof BlobApiError &&
				err.status === 413 &&
				err.code === "QUOTA_EXCEEDED" &&
				err.message === "Quota exceeded",
		);
	});
});
