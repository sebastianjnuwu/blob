<div align="center">
  <h1>@sebastianjnuwu/blob-sdk</h1>
  <p>Official, zero-dependency TypeScript SDK for <strong>Blob Object Storage</strong> — built for Node.js, Bun, and Browsers.</p>

  <p>
    <a href="https://github.com/sebastianjnuwu/blob">
      <img src="https://img.shields.io/badge/Blob-Object%20Storage-0ea5e9?logo=files&logoColor=white" alt="Blob Storage" />
    </a>
    <img src="https://img.shields.io/badge/TypeScript-Strict-3178C6?logo=typescript&logoColor=white" alt="TypeScript" />
    <img src="https://img.shields.io/badge/Runtime-Node.js%20%7C%20Bun%20%7C%20Browser-22d3ee" alt="Runtimes" />
    <img src="https://img.shields.io/badge/Dependencies-0-10b981" alt="Zero Dependencies" />
    <img src="https://img.shields.io/github/license/sebastianjnuwu/blob?color=22d3ee" alt="License" />
  </p>
</div>

## Table of Contents

- [Overview & Architecture](#overview--architecture)
- [Installation](#installation)
- [Quick Start](#quick-start)
- [Configuration (`BlobClientOptions`)](#configuration-blobclientoptions)
- [Object Operations (`/blob`)](#object-operations-blob)
  - [Upload (`upload`)](#upload-upload)
  - [List (`list`)](#list-list)
  - [Download (`get` & `getUrl`)](#download-get--geturl)
  - [Delete (`delete`)](#delete-delete)
  - [Folder Operations (`renameFolder` & `deleteFolder`)](#folder-operations-renamefolder--deletefolder)
- [Multi-Tenant Administration (`client.admin`)](#multi-tenant-administration-clientadmin)
- [Error Handling (`BlobApiError`)](#error-handling-blobapierror)
- [Health Check](#health-check)
- [Development & Testing](#development--testing)

## Overview & Architecture

`@sebastianjnuwu/blob-sdk` wraps the entire **Blob HTTP API** using standard `fetch`, `FormData`, and `Blob` primitives — meaning the exact same code runs in **Node.js 20+**, **Bun**, and **modern Browsers** with **zero runtime dependencies**.

```mermaid
flowchart LR
    App[Node.js / Bun / Browser App] -->|BlobClient| Auth{Auth Mode}
    Auth -->|apiKey| Objects["/blob/* (Upload, List, Get, Delete, Folders)"]
    Auth -->|masterToken| Admin["/admin/users/* (Tenants, Quotas, Keys)"]
    Objects --> Server[Blob Server]
    Admin --> Server
```

## Installation

```bash
# npm
npm install @sebastianjnuwu/blob-sdk

# bun
bun add @sebastianjnuwu/blob-sdk

# pnpm
pnpm add @sebastianjnuwu/blob-sdk
```

## Quick Start

```ts
import { BlobClient, BlobApiError } from "@sebastianjnuwu/blob-sdk";

const blob = new BlobClient({
  baseUrl: "https://your-blob-host",
  apiKey: process.env.BLOB_API_KEY,
  masterToken: process.env.BLOB_MASTER_TOKEN, // optional, only for /admin/users/*
});

// 1. Upload a file
const uploaded = await blob.upload("Hello, Blob!", {
  key: "notes/hello.txt",
  contentType: "text/plain",
});

// 2. Get direct URL
console.log(blob.getUrl(uploaded.id));

// 3. List objects
const { items } = await blob.list({ prefix: "notes/", limit: 20 });
console.log(items);
```

## Configuration (`BlobClientOptions`)

| Option | Type | Required | Description |
| :--- | :--- | :---: | :--- |
| `baseUrl` | `string` | Yes | Base URL of your Blob server (trailing slashes are trimmed automatically) |
| `apiKey` | `string` | No | Tenant Bearer API key used for `/blob/*` endpoints |
| `masterToken` | `string` | No | Privileged `BLOB_MASTER_TOKEN` used exclusively for `/admin/users/*` |
| `fetch` | `typeof fetch` | No | Custom `fetch` implementation (defaults to `globalThis.fetch`) |
| `headers` | `Record<string, string>` | No | Default headers merged into every request |

## Object Operations (`/blob`)

All object operations authenticate with `apiKey` (`Authorization: Bearer <apiKey>`).

### Upload (`upload`)

Accepts `Blob`, `File`, `Uint8Array`, `ArrayBuffer`, or `string`:

```ts
// From string
await blob.upload('{"hello":"world"}', {
  key: "data/config.json",
  contentType: "application/json",
});

// From Uint8Array / Buffer (Node.js & Bun)
const bytes = new Uint8Array([137, 80, 78, 71]);
await blob.upload(bytes, {
  key: "avatars/user-1.png",
  bucket: "public",
  contentType: "image/png",
  fileName: "user-1.png",
});

// From Browser <input type="file">
await blob.upload(fileInput.files[0], {
  key: `uploads/${fileInput.files[0].name}`,
});
```

### List (`list`)

```ts
const page1 = await blob.list({
  prefix: "avatars/",
  bucket: "public",
  page: 1,
  limit: 50,
});
```

### Download (`get` & `getUrl`)

```ts
// Direct URL
const url = blob.getUrl("obj-uuid-123");

// Fetch raw Response (with Authorization header)
const res = await blob.get("obj-uuid-123");
const buffer = await res.arrayBuffer();
```

### Update (`update`)

```ts
await blob.update("obj-uuid-123", {
  key: "avatars/renamed.png",
  bucket: "public",
});
```

### Delete (`delete`)

```ts
await blob.delete("obj-uuid-123");
```

### Folder Operations (`renameFolder` & `deleteFolder`)

```ts
// Move/rename a folder prefix without breaking /blob/{id} URLs
await blob.renameFolder("avatars/", "images/avatars/");

// Recursively delete all objects under a folder prefix and reclaim tenant quota
await blob.deleteFolder("temp/");
```

### Signed URLs & Grants (`sign`, `download`, `getDownloadUrl`, `getViewUrl`)

```ts
// Generate a signed URL with max 3 downloads and 48h expiry
const signed = await blob.sign("obj-uuid-123", {
  expires_hours: 48,
  max_downloads: 3,
  grant_id: "bb715d1b-a806-4e22-bd1f-6dd256f227ba",
});

// Download using grant params
const fileRes = await blob.download("obj-uuid-123", {
  grant_id: "bb715d1b-a806-4e22-bd1f-6dd256f227ba",
});

// Direct download/view URLs
const dlUrl = blob.getDownloadUrl("obj-uuid-123");
const viewUrl = blob.getViewUrl("obj-uuid-123");
```

### Multipart Upload (`initiateMultipart`, `uploadChunk`, `completeMultipart`, `getMultipartStatus`)

```ts
const { id } = await blob.initiateMultipart({
  filename: "backup.tar.gz",
  mime: "application/gzip",
  size: 100 * 1024 * 1024,
});

await blob.uploadChunk(id, chunk1Bytes, 0);
await blob.uploadChunk(id, chunk2Bytes, 1);

const status = await blob.getMultipartStatus(id);
const completed = await blob.completeMultipart(id);
```

## Multi-Tenant Administration (`client.admin`)

All `client.admin.*` methods authenticate with `masterToken` (`BLOB_MASTER_TOKEN`).

| Method | Endpoint | Description |
| :--- | :--- | :--- |
| `admin.createUser(input)` | `POST /admin/users` | Create a tenant (`name`, `email`, `quota_bytes`, `create_keys?`) |
| `admin.listUsers(params?)` | `GET /admin/users` | List tenants (`page`, `limit`, `status`, `q`) |
| `admin.getUser(id)` | `GET /admin/users/{id}` | Get tenant details and active key metadata |
| `admin.updateUser(id, input)` | `PATCH /admin/users/{id}` | Update `name`, `email`, or `status` (`"active"` \| `"blocked"`) |
| `admin.updateQuota(id, quotaBytes)` | `PATCH /admin/users/{id}/quota` | Update tenant storage quota in bytes |
| `admin.getUsage(id)` | `GET /admin/users/{id}/usage` | Get `used_bytes`, `quota_bytes`, `object_count`, `utilization_percent` |
| `admin.deleteUser(id)` | `DELETE /admin/users/{id}` | Delete tenant, revoke all keys, and remove stored objects |
| `admin.issueKey(id, input)` | `POST /admin/users/{id}/keys` | Issue a tenant-scoped `"bearer"` or `"s3"` credential |
| `admin.revokeKey(id, keyId)` | `DELETE /admin/users/{id}/keys/{keyId}` | Revoke a specific tenant credential |

### Admin Example

```ts
// Create a tenant with 10 GB quota and initial Bearer + S3 keys
const created = await blob.admin.createUser({
  name: "Alice",
  email: "alice@example.com",
  quota_bytes: 10 * 1024 * 1024 * 1024,
  create_keys: true,
});
// created contains the tenant's new Bearer API key and S3 accessKeyId / secretAccessKey

// Check storage usage
const usage = await blob.admin.getUsage(created.user!.id);
console.log(`${usage.utilization_percent}% used (${usage.object_count} objects)`);

// Issue an additional Bearer or S3 credential for that tenant
const bearerKey = await blob.admin.issueKey(created.user!.id, { type: "bearer", name: "app-backend" });
const s3Key = await blob.admin.issueKey(created.user!.id, { type: "s3", name: "ci-backup" });

// Use the tenant's Bearer key with BlobClient:
const tenantBlob = new BlobClient({
  baseUrl: "https://your-blob-host",
  apiKey: String((bearerKey as { token?: string }).token),
});
```

## Error Handling (`BlobApiError`)

Non-2xx responses throw `BlobApiError` with `status`, `code`, and `details`:

```ts
try {
  await blob.upload("data", { key: "test.txt" });
} catch (err) {
  if (err instanceof BlobApiError) {
    console.error(err.status, err.code, err.message);
  }
}
```

## Health Check

```ts
const status = await blob.health();
```

## Development & Testing

```bash
npm install
npm run check   # Biome lint + format
npm run build   # Bundle ESM, CJS, and .d.ts via tsdown
npm test        # Build and run Node.js test suite
```
