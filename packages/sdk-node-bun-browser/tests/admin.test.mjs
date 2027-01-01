import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { BlobClient } from "../dist/index.mjs";

describe("Admin module (/admin/users/*)", () => {
	it("exercises all 9 admin tenant and key routes", async () => {
		const calls = [];
		const client = new BlobClient({
			baseUrl: "https://blob.example.com",
			masterToken: "master-key",
			fetch: async (url, init) => {
				calls.push({ url, method: init.method });
				return new Response(JSON.stringify({ id: "u-1" }), {
					status: 200,
					headers: { "content-type": "application/json" },
				});
			},
		});

		await client.admin.createUser({ name: "Alice", email: "a@b.com", quota_bytes: 1024 });
		await client.admin.listUsers({ status: "active", page: 1, limit: 10 });
		await client.admin.getUser("u-1");
		await client.admin.updateUser("u-1", { status: "blocked" });
		await client.admin.updateQuota("u-1", 2048);
		await client.admin.getUsage("u-1");
		await client.admin.issueKey("u-1", { type: "s3", name: "backup" });
		await client.admin.revokeKey("u-1", "k-1");
		await client.admin.deleteUser("u-1");

		assert.deepEqual(
			calls.map((c) => `${c.method} ${c.url}`),
			[
				"POST https://blob.example.com/admin/users",
				"GET https://blob.example.com/admin/users?page=1&limit=10&status=active",
				"GET https://blob.example.com/admin/users/u-1",
				"PATCH https://blob.example.com/admin/users/u-1",
				"PATCH https://blob.example.com/admin/users/u-1/quota",
				"GET https://blob.example.com/admin/users/u-1/usage",
				"POST https://blob.example.com/admin/users/u-1/keys",
				"DELETE https://blob.example.com/admin/users/u-1/keys/k-1",
				"DELETE https://blob.example.com/admin/users/u-1",
			],
		);
	});
});
