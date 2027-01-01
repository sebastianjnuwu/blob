import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { BlobClient } from "../dist/index.mjs";

const baseUrl = process.env.BLOB_E2E_URL;
const masterToken = process.env.BLOB_MASTER_TOKEN;

describe("BlobClient E2E", { skip: !baseUrl || !masterToken }, () => {
	it("exercises health, version, admin, objects, sign, and folders", async () => {
		const adminClient = new BlobClient({ baseUrl, masterToken });

		const h = await adminClient.health();
		assert.ok(h);
		const v = await adminClient.version();
		assert.ok(v);

		const email = `e2e-${Date.now()}@example.com`;
		const created = await adminClient.admin.createUser({
			name: "E2E User",
			email,
			quota_bytes: 1024 * 1024 * 10,
			create_keys: true,
		});
		const userId = created.user?.id ?? created.id;
		assert.ok(userId, "expected tenant user id");

		const users = await adminClient.admin.listUsers({ q: email });
		assert.ok(users);

		const fetchedUser = await adminClient.admin.getUser(userId);
		assert.ok(fetchedUser);

		await adminClient.admin.updateUser(userId, { name: "E2E User Updated" });
		await adminClient.admin.updateQuota(userId, 20 * 1024 * 1024);
		const usage = await adminClient.admin.getUsage(userId);
		assert.ok(usage);

		const issued = await adminClient.admin.issueKey(userId, {
			type: "bearer",
			label: "e2e-key",
			scopes: "read,write,delete,all",
		});
		const apiKey =
			issued.key?.token ??
			issued.token ??
			created.keys?.bearer?.token;
		assert.ok(apiKey, "expected issued bearer token");

		const tenantClient = new BlobClient({ baseUrl, apiKey });
		await tenantClient.metrics();

		const pngBytes = Buffer.from(
			"iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=",
			"base64",
		);
		const uploaded = await tenantClient.upload(pngBytes, {
			key: "e2e/pixel.png",
			bucket: "e2e",
			contentType: "image/png",
			fileName: "pixel.png",
		});
		const blobId = uploaded.id;
		assert.ok(blobId, "expected uploaded blob id");

		const listed = await tenantClient.list({ prefix: "e2e/" });
		assert.ok(listed);

		const meta = await tenantClient.get(blobId);
		assert.equal(meta.status, 200);

		const dl = await tenantClient.download(blobId);
		const dlBuf = Buffer.from(await dl.arrayBuffer());
		assert.ok(dlBuf.equals(pngBytes));

		await tenantClient.update(blobId, { key: "e2e/hello-updated.txt" });

		const signed = await tenantClient.sign(blobId, { expires_hours: 1 });
		assert.ok(signed && typeof signed === "object");

		await tenantClient.renameFolder("e2e", "e2e-moved");
		await tenantClient.delete(blobId);
		await tenantClient.deleteFolder("e2e-moved");

		if (issued.key?.id) {
			await adminClient.admin.revokeKey(userId, issued.key.id);
		}
		await adminClient.admin.deleteUser(userId);
	});
});
