<div align="center">
  <h1>Blob (Binary Large Object)</h1>
  <p>Simple, fast HTTP &amp; S3-compatible object storage service for storing and retrieving binary files with metadata.</p>

  <p>
    <a href="https://github.com/sebastianjnuwu/blob/actions/workflows/ci.yml">
      <img src="https://github.com/sebastianjnuwu/blob/actions/workflows/ci.yml/badge.svg" alt="CI/CD" />
    </a>
    <a href="https://github.com/sebastianjnuwu/blob/actions/workflows/typos.yml">
      <img src="https://github.com/sebastianjnuwu/blob/actions/workflows/typos.yml/badge.svg" alt="Typos" />
    </a>
    <a href="https://github.com/sebastianjnuwu/blob/pkgs/container/blob">
      <img src="https://img.shields.io/badge/GHCR-ghcr.io%2Fsebastianjnuwu%2Fblob-0ea5e9?logo=docker&logoColor=white" alt="GHCR" />
    </a>
    <img src="https://img.shields.io/badge/Go-1.27.5-00ADD8?logo=go&logoColor=white" alt="Go 1.27.5" />
    <img src="https://img.shields.io/github/license/sebastianjnuwu/blob?color=22d3ee" alt="License" />
  </p>

  <img src="./assets/banner.jpg" alt="Blob — Binary Large Object Storage" width="100%" />
</div>

## Table of Contents

- [Overview & Architecture](#overview--architecture)
- [Docker Image](#docker-image)
- [Authentication](#authentication)
- [Multi-Tenant Administration (`/admin/users`)](#multi-tenant-administration-adminusers)
- [Database Schema](#database-schema)
- [API Endpoints](#api-endpoints)
- [Official SDKs](#official-sdks)
- [S3 Compatibility](#s3-compatibility)

## Overview & Architecture

Blob is a lightweight, self-hosted **HTTP & S3-compatible object storage service** built in **Go 1.27.5**. It provides multi-tenant isolation, server-enforced storage quotas, signed URLs with download grants, L1 in-memory + L2 Redis metadata caching, and `os.Root`-confined filesystem storage.

```mermaid
flowchart LR
    Admin[Admin Client] -->|BLOB_MASTER_TOKEN| AdminAPI[/admin/users/*/]
    Client[Tenant App / S3 SDK] -->|Bearer or SigV4| DataAPI[/blob/* & S3 API/]

    AdminAPI --> PG[(PostgreSQL)]
    DataAPI --> Cache[L1 Memory + Redis L2]
    Cache --> PG
    DataAPI --> FS[(Filesystem · os.Root<br/>users/&lt;tenant_id&gt;/&lt;bucket&gt;)]
```

## Docker Image

This project automatically builds and publishes a Docker image to **GitHub Container Registry (GHCR)** on every push to the `production` branch.

### Pull the latest image

```bash
docker pull ghcr.io/sebastianjnuwu/blob:latest
```

### Run the container

```bash
docker run -d \
-p 3000:3000 \
--env-file .env \
-v ./storage:/storage \
--name blob \
ghcr.io/sebastianjnuwu/blob:latest
```

### What these options do

* `-d`
  Runs the container in the background.

* `-p 3000:3000`
  Maps port **3000 of the container** to **port 3000 on the host**.

* `--env-file .env`
  Loads environment variables from the `.env` file.

* `-v ./storage:/storage`
  Mounts a persistent storage directory so uploaded files are not lost.

* `--name blob`
  Gives the container an easy name for management.

## Authentication

Tenant accounts and API keys are administered via the privileged **`BLOB_MASTER_TOKEN`** environment variable on `/admin/users/*` endpoints. Keys are shown only once at creation; bearer tokens are stored as SHA-256 hashes. `BLOB_MASTER_TOKEN` is strictly restricted to `/admin/*` routes and rejected on upload, download, and S3 endpoints.

```bash
curl -X POST http://localhost:3000/admin/users \
  -H "Authorization: Bearer $BLOB_MASTER_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"name":"Alice","email":"alice@example.com","quota_bytes":10737418240,"create_keys":true}'
```

Private routes accept either a bearer token or an AWS SigV4 signature:

```bash
curl -H "Authorization: Bearer <api-key>" http://localhost:3000/blob
```

The server is S3-compatible, supporting standard AWS SDKs with SigV4 authentication
(header or presigned query string) and the operations below on `/{bucket}/{key}`,
as well as `ListBuckets` and `ListObjectsV2`.

See [`examples/s3/`](examples/s3/) for a working demo using `@aws-sdk/client-s3`.

## Multi-Tenant Administration (`/admin/users`)

Blob supports isolated multi-tenant accounts managed via a privileged `BLOB_MASTER_TOKEN` (environment variable only; explicitly rejected on upload, download, and S3 routes). Existing unscoped API keys (`tenant_id IS NULL`) remain 100% backward-compatible.

### Admin Endpoints (require `Authorization: Bearer $BLOB_MASTER_TOKEN`)

| Method | Endpoint | Description |
| :--- | :--- | :--- |
| `POST` | `/admin/users` | Create a tenant (`name`, `email`, `quota_bytes`, optional `create_keys: true`) |
| `GET` | `/admin/users` | List tenants (`?page=&limit=&status=&q=`) |
| `GET` | `/admin/users/{id}` | Get tenant details and active key metadata |
| `PATCH` | `/admin/users/{id}` | Update `name`, `email`, or `status` (`active` \| `blocked`) |
| `PATCH` | `/admin/users/{id}/quota` | Update `quota_bytes` |
| `GET` | `/admin/users/{id}/usage` | Get `used_bytes`, `quota_bytes`, `object_count`, and `utilization_percent` |
| `DELETE` | `/admin/users/{id}` | Delete tenant, revoke all keys, and remove stored objects |
| `POST` | `/admin/users/{id}/keys` | Issue a tenant-scoped `bearer` or `s3` credential |
| `DELETE` | `/admin/users/{id}/keys/{keyId}` | Revoke a specific tenant credential |

### Folder Operations (tenant-scoped)

| Method | Endpoint | Description |
| :--- | :--- | :--- |
| `POST` | `/blob/folders/rename` | Move/rename a folder prefix (`{"from":"old","to":"new"}`) without breaking `/blob/{id}` URLs |
| `DELETE` | `/blob/folders?prefix=...` | Recursively delete all objects under a folder prefix and reclaim tenant quota |

### Quickstart Tutorials (API)

#### 1. Create a tenant with initial Bearer + S3 credentials
```bash
curl -X POST https://your-blob-host/admin/users \
  -H "Authorization: Bearer $BLOB_MASTER_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"name":"Alice","email":"alice@example.com","quota_bytes":10737418240,"create_keys":true}'
```

#### 2. Update quota or block a tenant
```bash
curl -X PATCH https://your-blob-host/admin/users/<tenant-uuid>/quota \
  -H "Authorization: Bearer $BLOB_MASTER_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"quota_bytes":53687091200}'

curl -X PATCH https://your-blob-host/admin/users/<tenant-uuid> \
  -H "Authorization: Bearer $BLOB_MASTER_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"status":"blocked"}'
```

#### 3. Check usage or migrate legacy buckets into a tenant
```bash
curl https://your-blob-host/admin/users/<tenant-uuid>/usage \
  -H "Authorization: Bearer $BLOB_MASTER_TOKEN"

curl -X POST https://your-blob-host/admin/users/<tenant-uuid>/migrate-legacy \
  -H "Authorization: Bearer $BLOB_MASTER_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"dry_run":false}'
```

#### 4. Rename or delete a folder (as a tenant)
```bash
curl -X POST https://your-blob-host/blob/folders/rename \
  -H "Authorization: Bearer $TENANT_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"from":"banners","to":"promos/2026"}'

curl -X DELETE "https://your-blob-host/blob/folders?prefix=promos/2026" \
  -H "Authorization: Bearer $TENANT_TOKEN"
```

## Routes

| Method | Route                          | Auth | Description                          |
| ------ | ------------------------------ | ---- | ------------------------------------ |
| GET    | `/`                            | Public / S3 | Service info (or S3 `ListBuckets` when authenticated) |
| GET    | `/health`                      | Public | Health check (Postgres, Redis, storage) |
| GET    | `/version`                     | Public | Build version and commit metadata |
| GET    | `/metrics`                     | Bearer / S3 (`read`) | Storage and traffic metrics |
| POST   | `/admin/users`                 | Master Token | Create a tenant account (and optional Bearer + S3 keys) |
| GET    | `/admin/users`                 | Master Token | List tenants (`status`, `q`, `page`, `limit`) |
| GET    | `/admin/users/:id`             | Master Token | Get tenant details and keys |
| PATCH  | `/admin/users/:id`             | Master Token | Update tenant name, email, or status (`active` / `blocked`) |
| PATCH  | `/admin/users/:id/quota`       | Master Token | Update tenant storage quota (`quota_bytes`) |
| GET    | `/admin/users/:id/usage`       | Master Token | Recalculate and return tenant storage usage |
| POST   | `/admin/users/:id/keys`        | Master Token | Issue a new Bearer or S3 key for a tenant |
| DELETE | `/admin/users/:id/keys/:keyId` | Master Token | Revoke a specific tenant key |
| DELETE | `/admin/users/:id`             | Master Token | Mark tenant `deleting`, revoke keys immediately, and clean up blobs asynchronously (`202 Accepted`) |
| PUT    | `/blob`                        | Bearer / S3 (`write`) | Upload a blob                        |
| GET    | `/blob`                        | Bearer / S3 (`read`) | List blobs                           |
| POST   | `/blob/initiate`               | Bearer / S3 (`write`) | Initiate multipart upload (huge file) |
| PUT    | `/blob/:id/chunk`              | Bearer / S3 (`write`) | Upload a chunk (multipart)           |
| POST   | `/blob/:id/complete`           | Bearer / S3 (`write`) | Complete multipart upload            |
| GET    | `/blob/:id/status`             | Bearer / S3 (`read`) | Check multipart upload status        |
| POST   | `/blob/folders/rename`         | Bearer / S3 (`write`) | Rename/move a folder prefix (preserves `/blob/:id` URLs) |
| DELETE | `/blob/folders`                | Bearer / S3 (`delete`) | Recursively delete a folder prefix (`?prefix=...`) |
| GET    | `/blob/:id`                    | Bearer / S3 (`read`) | Get blob metadata                    |
| POST   | `/blob/:id`                    | Bearer / S3 (`write`) | Edit blob fields                     |
| POST   | `/blob/:id/sign`               | Bearer / S3 (`read`) | Generate signed download/view URLs or a download-limited grant |
| GET    | `/blob/:id/download`           | Public / Signed / Bearer | Download blob file (supports Range)  |
| GET    | `/blob/:id/view`               | Public / Signed / Bearer | View blob inline (opens in browser)  |
| DELETE | `/blob/:id`                    | Bearer / S3 (`delete`) | Delete blob                          |
| PUT    | `/{bucket}/`                   | Bearer / S3 (`write`) | S3 CreateBucket (implicit, no-op)    |
| HEAD   | `/{bucket}/`                   | Bearer / S3 (`read`) | S3 HeadBucket                        |
| DELETE | `/{bucket}/`                   | Bearer / S3 (`delete`) | S3 DeleteBucket (must be empty)      |
| GET    | `/{bucket}?list-type=2`        | Bearer / S3 (`read`) | S3 ListObjectsV2 (tenant-isolated)   |
| PUT    | `/{bucket}/{key}`              | Bearer / S3 (`write`) | S3 PutObject (`X-Amz-Copy-Source` = Copy, `X-Amz-Acl: public-read`, `X-Blob-Expires-At` RFC3339) |
| GET    | `/{bucket}/{key}`              | Public* / Bearer / S3 | S3 GetObject (supports Range; *anonymous when public) |
| HEAD   | `/{bucket}/{key}`              | Public* / Bearer / S3 | S3 HeadObject (*anonymous when public) |
| DELETE | `/{bucket}/{key}`              | Bearer / S3 (`delete`) | S3 DeleteObject                      |
| POST   | `/{bucket}/{key}?uploads`      | Bearer / S3 (`write`) | S3 CreateMultipartUpload             |
| PUT    | `/{bucket}/{key}?partNumber=N&uploadId=U` | Bearer / S3 (`write`) | S3 UploadPart (server-hashed, min `BLOB_MIN_CHUNK_SIZE`) |
| POST   | `/{bucket}/{key}?uploadId=U`   | Bearer / S3 (`write`) | S3 CompleteMultipartUpload           |
| DELETE | `/{bucket}/{key}?uploadId=U`   | Bearer / S3 (`write`) | S3 AbortMultipartUpload              |
| GET    | `/{bucket}/{key}?uploadId=U`   | Bearer / S3 (`read`) | S3 ListParts (no ETags: no cross-process resume) |
| GET    | `/{bucket}?uploads`            | Bearer / S3 (`read`) | S3 ListMultipartUploads              |

### Per-delivery signed download grants

`POST /blob/{id}/sign` requires a JSON body with an explicit expiry for each
signed URL:

```json
{
  "expires_hours": 48,
  "max_downloads": 3,
  "grant_id": "bb715d1b-a806-4e22-bd1f-6dd256f227ba"
}
```

The caller supplies and persists a stable `grant_id` (for example, the
purchase entitlement UUID). Reissuing a grant with the same ID and settings
returns the original expiry and never resets its download count. Reusing the ID
with different settings returns `409 Conflict`. Each authorized GET to the
download URL consumes one use; once expired or exhausted, the URL returns
`410 Gone`. Limited grants require a private blob and return no view URL.

Every signing request must provide an explicit `expires_hours`; Blob does not
apply a global default lifetime. An `expires_hours` value without
`max_downloads` creates an expiring but unlimited signed link. When setting
`max_downloads`, also provide a stable UUID `grant_id` so reissuing the same
grant cannot reset its download count.

### S3 compatibility

Besides Bearer tokens, every private route accepts AWS SigV4 signatures, so
standard AWS SDKs work without custom clients:

```js
import { S3Client, PutObjectCommand } from "@aws-sdk/client-s3";

const S3 = new S3Client({
  region: "us-east-1",
  endpoint: "http://localhost:3000",
  forcePathStyle: true, // path style: /bucket/key (not bucket.host/key)
  credentials: { accessKeyId: "<access-key>", secretAccessKey: "<secret>" },
});

await S3.send(new PutObjectCommand({ Bucket: "demo", Key: "hello.txt", Body: "hi" }));
```

## Official SDKs

Blob ships with official, zero-dependency SDKs covering all Tenant (`/blob/*`), System (`/health`, `/version`, `/metrics`), and Multi-Tenant Admin (`/admin/users/*`) routes:

| SDK | Package | Docs |
| :--- | :--- | :--- |
| **Node.js / Bun / Browser (TypeScript)** | `@sebastianjnuwu/blob-sdk` | [`packages/sdk-node-bun-browser/README.md`](packages/sdk-node-bun-browser/README.md) |
| **Go (1.24+)** | `github.com/sebastianjnuwu/blob/packages/sdk-golang` | [`packages/sdk-golang/README.md`](packages/sdk-golang/README.md) |

### Node.js / Bun / Browser (`@sebastianjnuwu/blob-sdk`)

```bash
npm install @sebastianjnuwu/blob-sdk
```

```ts
import { BlobClient } from "@sebastianjnuwu/blob-sdk";

const blob = new BlobClient({
  baseUrl: "http://localhost:3000",
  apiKey: process.env.BLOB_API_KEY,
  masterToken: process.env.BLOB_MASTER_TOKEN, // optional, only for /admin/users/*
});

const uploaded = await blob.upload("Hello, Blob!", {
  bucket: "images",
  fileName: "hello.txt",
});

console.log(blob.getViewUrl(uploaded.id));
```

### Go (`sdk-golang`)

```bash
go get github.com/sebastianjnuwu/blob/packages/sdk-golang@production
```

```go
package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	blobsdk "github.com/sebastianjnuwu/blob/packages/sdk-golang"
)

func main() {
	blob := blobsdk.NewClient(blobsdk.Options{
		BaseURL:     "http://localhost:3000",
		APIKey:      os.Getenv("BLOB_API_KEY"),
		MasterToken: os.Getenv("BLOB_MASTER_TOKEN"), // optional, only for /admin/users/*
	})

	ctx := context.Background()
	uploaded, err := blob.Upload(ctx, strings.NewReader("Hello, Blob!"), blobsdk.UploadOptions{
		Bucket:   "images",
		FileName: "hello.txt",
	})
	if err != nil {
		panic(err)
	}

	fmt.Println(blob.GetViewURL(uploaded.ID))
}
```

## Database Schema

| Column         | Type        | Nullable | Description                  |
| -------------- | ----------- | -------- | ---------------------------- |
| id             | UUID        | No       | Unique identifier            |
| tenant_id      | UUID        | Yes      | Owning tenant ID (indexed; `NULL` for legacy unscoped blobs) |
| bucket         | TEXT        | No       | Logical group of files       |
| filename       | TEXT        | No       | File name                    |
| mime           | TEXT        | No       | MIME type                    |
| size           | BIGINT      | No       | File size in bytes           |
| hash           | TEXT        | No       | SHA256 hash of the file      |
| path           | TEXT        | No       | Storage path                 |
| public         | BOOLEAN     | Yes      | Whether blob is public       |
| download_count | INT         | No       | Number of downloads          |
| view_count     | INT         | No       | Number of inline views       |
| metadata       | JSONB       | Yes      | Additional metadata (JSON)   |
| created_at     | TIMESTAMPTZ | No       | Creation timestamp           |
| updated_at     | TIMESTAMPTZ | No       | Last update timestamp        |
| expires_at     | TIMESTAMPTZ | Yes      | Optional expiration date     |
| deleted_at     | TIMESTAMPTZ | Yes      | Soft delete timestamp        |

## API keys (`api_keys` table)

| Column     | Type        | Nullable | Description                        |
| ---------- | ----------- | -------- | ---------------------------------- |
| id         | UUID        | No       | Unique identifier                  |
| tenant_id  | UUID        | Yes      | Owning tenant ID (`NULL` for legacy unscoped keys) |
| label      | TEXT        | No       | Human label (e.g. an admin email)  |
| token_hash | TEXT        | Yes      | SHA256 of bearer tokens (one side) |
| access_key_id | TEXT     | Yes      | S3 access key id (other side)  |
| secret     | TEXT        | Yes      | S3 secret, encrypted at rest with AES-256-GCM (`BLOB_ENCRYPTION_KEY`) |
| scopes     | TEXT        | No       | `read,write,delete,all,admin`      |
| active     | BOOLEAN     | No       | Revoke by setting false            |
| created_at | TIMESTAMPTZ | No       | Creation timestamp                 |
| updated_at | TIMESTAMPTZ | No       | Last update timestamp              |

## Tenants (`tenants` table)

| Column      | Type        | Nullable | Description                                         |
| ----------- | ----------- | -------- | --------------------------------------------------- |
| id          | UUID        | No       | Unique tenant identifier                            |
| name        | TEXT        | No       | Display name                                        |
| email       | TEXT        | No       | Unique email address                                |
| quota_bytes | BIGINT      | No       | Maximum storage quota in bytes (default `10 GiB`)   |
| used_bytes  | BIGINT      | No       | Transactional storage usage in bytes                |
| status      | TEXT        | No       | Account status (`active`, `blocked`, or `deleting`) |
| created_at  | TIMESTAMPTZ | No       | Creation timestamp                                  |
| updated_at  | TIMESTAMPTZ | No       | Last update timestamp                               |

Server-side secrets (e.g. the HMAC key for signed URLs) live in the
`settings` table (`key`/`value`) and are created automatically on first boot.

## Usage Examples

### S3-Compatible API

Blob supports S3-compatible clients through AWS Signature Version 4 (SigV4), allowing applications to interact with stored objects using standard AWS SDKs.

#### Configuration

Set the following environment variables:

```env
S3_ENDPOINT=http://localhost:3000
S3_ACCESS_KEY_ID=your-access-key
S3_SECRET_ACCESS_KEY=your-secret-key
S3_BUCKET=demo
```

Create S3 credentials for a tenant using the Admin API:

```bash
curl -X POST https://your-blob-host/admin/users/<tenant-uuid>/keys \
  -H "Authorization: Bearer $BLOB_MASTER_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"type":"s3","label":"demo","scopes":"read,write"}'
```

Install the AWS SDK:

```bash
npm install @aws-sdk/client-s3 @aws-sdk/s3-request-presigner
```

The examples below use Node.js with ES modules.

#### Initialize the Client

Create `examples/s3/s3.js`:

```javascript
import { S3Client } from "@aws-sdk/client-s3";

export const s3 = new S3Client({
  region: "us-east-1",
  endpoint: process.env.S3_ENDPOINT,
  forcePathStyle: true,
  credentials: {
    accessKeyId: process.env.S3_ACCESS_KEY_ID,
    secretAccessKey: process.env.S3_SECRET_ACCESS_KEY,
  },
});
```

Make sure the environment variables are loaded before running the examples.

#### List Buckets

Retrieve the buckets available through the S3 API:

```javascript
import { ListBucketsCommand } from "@aws-sdk/client-s3";
import { s3 } from "./s3.js";

const response = await s3.send(new ListBucketsCommand({}));

console.log(response.Buckets?.map((bucket) => bucket.Name));
```

#### Upload a Text Object

Upload a small text object without creating a local file:

```javascript
import { PutObjectCommand } from "@aws-sdk/client-s3";
import { s3 } from "./s3.js";

const response = await s3.send(
  new PutObjectCommand({
    Bucket: process.env.S3_BUCKET,
    Key: "hello.txt",
    Body: "Hello from Blob!",
    ContentType: "text/plain; charset=utf-8",
  })
);

console.log("Object uploaded successfully.");
console.log("ETag:", response.ETag);
```

#### Upload a File

Upload a local file using a readable stream:

```javascript
import { createReadStream, statSync } from "node:fs";
import { basename } from "node:path";
import { PutObjectCommand } from "@aws-sdk/client-s3";
import { s3 } from "./s3.js";

const filePath = "./files/document.pdf";
const fileName = basename(filePath);

const response = await s3.send(
  new PutObjectCommand({
    Bucket: process.env.S3_BUCKET,
    Key: fileName,
    Body: createReadStream(filePath),
    ContentLength: statSync(filePath).size,
    ContentType: "application/pdf",
  })
);

console.log("File uploaded successfully.");
console.log("Key:", fileName);
console.log("ETag:", response.ETag);
```

The object key can include directories, such as `documents/2026/document.pdf`. These are key prefixes, not necessarily real filesystem directories or independently created folders.

#### Download an Object

Download an object and save it to disk:

```javascript
import { createWriteStream } from "node:fs";
import { mkdir } from "node:fs/promises";
import { dirname } from "node:path";
import { pipeline } from "node:stream/promises";
import { GetObjectCommand } from "@aws-sdk/client-s3";
import { s3 } from "./s3.js";

const key = "document.pdf";
const destination = "./downloads/document.pdf";

const response = await s3.send(
  new GetObjectCommand({
    Bucket: process.env.S3_BUCKET,
    Key: key,
  })
);

if (!response.Body) {
  throw new Error("The object has no response body.");
}

await mkdir(dirname(destination), { recursive: true });
await pipeline(response.Body, createWriteStream(destination));

console.log("File downloaded successfully.");
console.log("Content-Type:", response.ContentType);
console.log("Content-Length:", response.ContentLength);
```

#### Read an Object as Text

Retrieve a text object directly into memory:

```javascript
import { GetObjectCommand } from "@aws-sdk/client-s3";
import { s3 } from "./s3.js";

const response = await s3.send(
  new GetObjectCommand({
    Bucket: process.env.S3_BUCKET,
    Key: "hello.txt",
  })
);

if (!response.Body) {
  throw new Error("The object has no response body.");
}

const content = await response.Body.transformToString();

console.log(content);
```

Use this approach for small text objects. For large files, prefer streaming the response to disk.

#### List Objects

List objects in a bucket:

```javascript
import { ListObjectsV2Command } from "@aws-sdk/client-s3";
import { s3 } from "./s3.js";

const response = await s3.send(
  new ListObjectsV2Command({
    Bucket: process.env.S3_BUCKET,
    Prefix: "",
    MaxKeys: 100,
  })
);

console.log(
  response.Contents?.map((object) => ({
    key: object.Key,
    size: object.Size,
    lastModified: object.LastModified,
    etag: object.ETag,
  }))
);

console.log("More objects:", response.IsTruncated);
```

Use `Prefix` to filter by key prefix:

```javascript
const response = await s3.send(
  new ListObjectsV2Command({
    Bucket: process.env.S3_BUCKET,
    Prefix: "documents/",
    MaxKeys: 100,
  })
);
```

#### List All Objects with Pagination

For buckets containing many objects, use the continuation token to retrieve subsequent pages:

```javascript
import { ListObjectsV2Command } from "@aws-sdk/client-s3";
import { s3 } from "./s3.js";

let continuationToken;

do {
  const response = await s3.send(
    new ListObjectsV2Command({
      Bucket: process.env.S3_BUCKET,
      MaxKeys: 1000,
      ContinuationToken: continuationToken,
    })
  );

  for (const object of response.Contents ?? []) {
    console.log({
      key: object.Key,
      size: object.Size,
      lastModified: object.LastModified,
    });
  }

  continuationToken = response.IsTruncated
    ? response.NextContinuationToken
    : undefined;
} while (continuationToken);
```

This example assumes the server implements standard `ListObjectsV2` continuation-token behavior.

#### Check Whether an Object Exists

Use `HeadObject` to check object availability without downloading its contents:

```javascript
import { HeadObjectCommand } from "@aws-sdk/client-s3";
import { s3 } from "./s3.js";

try {
  const response = await s3.send(
    new HeadObjectCommand({
      Bucket: process.env.S3_BUCKET,
      Key: "document.pdf",
    })
  );

  console.log("Object exists.");
  console.log("Size:", response.ContentLength);
  console.log("Content-Type:", response.ContentType);
} catch (error) {
  if (error.$metadata?.httpStatusCode === 404) {
    console.log("Object not found.");
  } else {
    throw error;
  }
}
```

#### Get Object Metadata

Retrieve metadata without downloading the object:

```javascript
import { HeadObjectCommand } from "@aws-sdk/client-s3";
import { s3 } from "./s3.js";

const response = await s3.send(
  new HeadObjectCommand({
    Bucket: process.env.S3_BUCKET,
    Key: "document.pdf",
  })
);

console.log({
  contentType: response.ContentType,
  contentLength: response.ContentLength,
  lastModified: response.LastModified,
  etag: response.ETag,
  metadata: response.Metadata,
});
```

#### Copy an Object

Copy an object to another key within the same bucket:

```javascript
import { CopyObjectCommand } from "@aws-sdk/client-s3";
import { s3 } from "./s3.js";

await s3.send(
  new CopyObjectCommand({
    Bucket: process.env.S3_BUCKET,
    Key: "documents/document-copy.pdf",
    CopySource: `${process.env.S3_BUCKET}/document.pdf`,
  })
);

console.log("Object copied successfully.");
```

This operation requires server-side `CopyObject` support. URL-encode the source key when it contains special characters.

#### Generate a Presigned Download URL

Generate a temporary URL that allows a client to download an object without receiving your S3 credentials:

```javascript
import { GetObjectCommand } from "@aws-sdk/client-s3";
import { getSignedUrl } from "@aws-sdk/s3-request-presigner";
import { s3 } from "./s3.js";

const url = await getSignedUrl(
  s3,
  new GetObjectCommand({
    Bucket: process.env.S3_BUCKET,
    Key: "document.pdf",
  }),
  { expiresIn: 900 }
);

console.log(url);
```

The URL is intended to remain valid for 15 minutes. This requires the server to support the corresponding presigned SigV4 requests.

#### Generate a Presigned Upload URL

Allow a client to upload a file directly without exposing your credentials:

```javascript
import { PutObjectCommand } from "@aws-sdk/client-s3";
import { getSignedUrl } from "@aws-sdk/s3-request-presigner";
import { s3 } from "./s3.js";

const url = await getSignedUrl(
  s3,
  new PutObjectCommand({
    Bucket: process.env.S3_BUCKET,
    Key: "uploads/image.png",
    ContentType: "image/png",
  }),
  { expiresIn: 900 }
);

console.log(url);
```

The client must send a `PUT` request to the generated URL. If `ContentType` is included when signing, the upload must use the corresponding content type. This requires support for presigned SigV4 requests.

#### Multipart Upload

Upload a large file in parts (each part must respect `BLOB_MIN_CHUNK_SIZE`):

```javascript
import {
  CreateMultipartUploadCommand,
  UploadPartCommand,
  CompleteMultipartUploadCommand,
} from "@aws-sdk/client-s3";
import { s3 } from "./s3.js";
import { readFileSync } from "node:fs";

const Bucket = process.env.S3_BUCKET;
const Key = "video.mp4";
const Body = readFileSync("./video.mp4");
const half = Math.ceil(Body.length / 2);

const { UploadId } = await s3.send(new CreateMultipartUploadCommand({ Bucket, Key }));
const parts = [];
for (const [i, chunk] of [Body.subarray(0, half), Body.subarray(half)].entries()) {
  const { ETag } = await s3.send(
    new UploadPartCommand({ Bucket, Key, UploadId, PartNumber: i + 1, Body: chunk })
  );
  parts.push({ ETag, PartNumber: i + 1 });
}
await s3.send(new CompleteMultipartUploadCommand({ Bucket, Key, UploadId, MultipartUpload: { Parts: parts } }));

console.log("Multipart upload completed.");
```

Abort with `AbortMultipartUploadCommand`; list parts/uploads with `ListPartsCommand` / `ListMultipartUploadsCommand`.

#### Delete an Object

Delete an object by its key:

```javascript
import { DeleteObjectCommand } from "@aws-sdk/client-s3";
import { s3 } from "./s3.js";

await s3.send(
  new DeleteObjectCommand({
    Bucket: process.env.S3_BUCKET,
    Key: "document.pdf",
  })
);

console.log("Delete request completed.");
```

S3-compatible delete operations may succeed even when the object does not exist. Check the server's behavior if you need to distinguish those cases.

#### Error Handling

Handle common errors when interacting with Blob:

```javascript
import { GetObjectCommand } from "@aws-sdk/client-s3";
import { s3 } from "./s3.js";

try {
  await s3.send(
    new GetObjectCommand({
      Bucket: process.env.S3_BUCKET,
      Key: "missing.txt",
    })
  );
} catch (error) {
  console.error("S3 request failed:", error.message);
  console.error("HTTP status:", error.$metadata?.httpStatusCode);
  console.error("Request ID:", error.$metadata?.requestId);
}
```

Use the HTTP status code and error details to distinguish missing objects, invalid credentials, insufficient permissions, and other failures.

### Compatibility Notes

- Private S3 operations use AWS Signature Version 4 (SigV4), via header or presigned query string.
- Use `forcePathStyle: true` when connecting to a custom endpoint.
- Buckets are implicit (a bucket exists once it holds an object); `CreateBucket` returns 200 as a no-op.
- ETags carry the content hash (opaque to clients, not MD5).
- Multipart uploads work through S3 (`CreateMultipartUpload`/`UploadPart`/`Complete`/`Abort`, `ListParts`/`ListMultipartUploads`); parts must respect `BLOB_MIN_CHUNK_SIZE`, and `ListParts` omits ETags (no cross-process resume).
- Copy with `X-Amz-Metadata-Directive: REPLACE` swaps metadata; default copies it.
- `X-Amz-Acl: public-read` makes objects world-readable (anonymous GET/HEAD); `X-Blob-Expires-At` (RFC3339) sets per-object expiry, enforced as `NoSuchKey`.
- Keep access keys and secret keys on the server. Do not expose them in frontend applications.

For additional service-specific endpoints, including health checks, metrics, and Blob's chunked upload workflow, see the corresponding API documentation.



