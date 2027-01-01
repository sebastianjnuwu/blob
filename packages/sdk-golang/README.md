<div align="center">
  <h1>github.com/sebastianjnuwu/blob/packages/sdk-golang</h1>
  <p>Official, zero-dependency Go SDK for <strong>Blob Object Storage</strong> — built on Go's standard library.</p>

  <p>
    <a href="https://github.com/sebastianjnuwu/blob">
      <img src="https://img.shields.io/badge/Blob-Object%20Storage-0ea5e9?logo=files&logoColor=white" alt="Blob Storage" />
    </a>
    <img src="https://img.shields.io/badge/Go-1.24+-00ADD8?logo=go&logoColor=white" alt="Go 1.24+" />
    <img src="https://img.shields.io/badge/Dependencies-0-10b981" alt="Zero Dependencies" />
    <img src="https://img.shields.io/github/license/sebastianjnuwu/blob?color=22d3ee" alt="License" />
  </p>
</div>

## Table of Contents

- [Overview & Architecture](#overview--architecture)
- [Installation](#installation)
- [Quick Start](#quick-start)
- [Configuration (`Options`)](#configuration-options)
- [Object Operations (`/blob`)](#object-operations-blob)
  - [Upload (`Upload`)](#upload-upload)
  - [List (`List`)](#list-list)
  - [Download (`Get`, `Download` & `GetURL`)](#download-get-download--geturl)
  - [Update (`Update`)](#update-update)
  - [Signed URLs (`Sign`)](#signed-urls-sign)
  - [Delete (`Delete`)](#delete-delete)
  - [Multipart Uploads (`InitiateMultipart`, `UploadChunk`, `MultipartStatus`, `CompleteMultipart`)](#multipart-uploads)
  - [Folder Operations (`RenameFolder` & `DeleteFolder`)](#folder-operations-renamefolder--deletefolder)
- [Multi-Tenant Administration (`client.Admin`)](#multi-tenant-administration-clientadmin)
- [Error Handling (`APIError`)](#error-handling-apierror)
- [Health Check & System](#health-check--system)
- [Development & Testing](#development--testing)

## Overview & Architecture

`sdk-golang` wraps the entire **Blob HTTP API** using Go's standard `net/http`, `mime/multipart`, and `encoding/json` primitives with **zero external dependencies** and first-class `context.Context` support.

```mermaid
flowchart LR
    App[Go Service / CLI] -->|blobsdk.NewClient| Auth{Auth Mode}
    Auth -->|APIKey| Objects["/blob/* (Upload, List, Get, Delete, Multipart, Folders)"]
    Auth -->|MasterToken| Admin["/admin/users/* (Tenants, Quotas, Keys)"]
    Objects --> Server[Blob Server]
    Admin --> Server
```

## Installation

```bash
go get github.com/sebastianjnuwu/blob/packages/sdk-golang
```

## Quick Start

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
		BaseURL:     "https://your-blob-host",
		APIKey:      os.Getenv("BLOB_API_KEY"),
		MasterToken: os.Getenv("BLOB_MASTER_TOKEN"), // optional, only for /admin/users/*
	})

	ctx := context.Background()

	// 1. Upload a file
	uploaded, err := blob.Upload(ctx, strings.NewReader("Hello, Blob!"), blobsdk.UploadOptions{
		Bucket:   "notes",
		FileName: "hello.txt",
	})
	if err != nil {
		panic(err)
	}

	// 2. Get direct URL
	fmt.Println(blob.GetURL(uploaded.ID))

	// 3. List objects
	res, err := blob.List(ctx, &blobsdk.ListBlobsOptions{Bucket: "notes", Limit: 20})
	if err != nil {
		panic(err)
	}
	fmt.Println(res.Blobs)
}
```

## Configuration (`Options`)

| Option | Type | Required | Description |
| :--- | :--- | :---: | :--- |
| `BaseURL` | `string` | Yes | Base URL of your Blob server (trailing slashes are trimmed automatically) |
| `APIKey` | `string` | No | Tenant Bearer API key used for `/blob/*` and `/metrics` endpoints |
| `MasterToken` | `string` | No | Privileged `BLOB_MASTER_TOKEN` used exclusively for `/admin/users/*` |
| `HTTPClient` | `*http.Client` | No | Custom HTTP client (defaults to `http.DefaultClient`) |
| `Headers` | `map[string]string` | No | Default headers merged into every request |

## Object Operations (`/blob`)

All object operations authenticate with `APIKey` (`Authorization: Bearer <APIKey>`).

### Upload (`Upload`)

Accepts any `io.Reader` (`strings.NewReader`, `bytes.NewReader`, `*os.File`, etc.):

```go
pub := true
obj, err := blob.Upload(ctx, fileReader, blobsdk.UploadOptions{
	Bucket:    "images",
	FileName:  "avatar.png",
	Public:    &pub,
	Metadata:  map[string]any{"entity": "avatar", "userId": "u-1"},
	ExpiresAt: "2027-12-31T23:59:59Z", // optional RFC3339
})
```

### List (`List`)

```go
res, err := blob.List(ctx, &blobsdk.ListBlobsOptions{
	Bucket: "images",
	Prefix: "avatars/",
	Page:   1,
	Limit:  20,
})
```

### Download (`Get`, `Download` & `GetURL`)

```go
// Metadata
meta, err := blob.Get(ctx, obj.ID)

// Stream file bytes
res, err := blob.Download(ctx, obj.ID)
if err == nil {
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)
	_ = data
}

// Direct URL helpers
metaURL := blob.GetURL(obj.ID)
viewURL := blob.GetViewURL(obj.ID)
dlURL := blob.GetDownloadURL(obj.ID, &blobsdk.DownloadURLParams{
	GrantID:   "grant-uuid",
	Expires:   1799000000,
	Signature: "hmac-sig",
})
```

### Update (`Update`)

```go
updated, err := blob.Update(ctx, obj.ID, map[string]any{
	"filename": "renamed.png",
	"public":   false,
	"metadata": map[string]any{"tag": "v2"},
})
```

### Signed URLs (`Sign`)

```go
// Expiring unlimited link
signed, err := blob.Sign(ctx, obj.ID, blobsdk.SignOptions{
	ExpiresHours: 24,
})

// Download-limited grant (private blobs only)
grant, err := blob.Sign(ctx, obj.ID, blobsdk.SignOptions{
	ExpiresHours: 48,
	MaxDownloads: 3,
	GrantID:      "bb715d1b-a806-4e22-bd1f-6dd256f227ba",
})
```

### Delete (`Delete`)

```go
_, err := blob.Delete(ctx, obj.ID)
```

### Multipart Uploads

```go
initRes, err := blob.InitiateMultipart(ctx, blobsdk.InitiateMultipartInput{
	Bucket:      "videos",
	Filename:    "demo.mp4",
	ContentType: "video/mp4",
	Size:        104857600,
})
uploadID := initRes["id"].(string)

_, err = blob.UploadChunk(ctx, uploadID, 0, chunk0)
_, err = blob.UploadChunk(ctx, uploadID, 1, chunk1)
status, err := blob.MultipartStatus(ctx, uploadID)
finalObj, err := blob.CompleteMultipart(ctx, uploadID, nil)
```

### Folder Operations (`RenameFolder` & `DeleteFolder`)

```go
// Rename/move a folder prefix without breaking /blob/{id} URLs
_, err := blob.RenameFolder(ctx, "banners", "promos/2027")

// Recursively delete all objects under a folder prefix
_, err = blob.DeleteFolder(ctx, "promos/2027")
```

## Multi-Tenant Administration (`client.Admin`)

All admin methods authenticate with `MasterToken` (`Authorization: Bearer <MasterToken>`).

| Method | Route | Description |
| :--- | :--- | :--- |
| `Admin.CreateUser(ctx, input)` | `POST /admin/users` | Create a tenant (+ optional Bearer & S3 keys) |
| `Admin.ListUsers(ctx, opts)` | `GET /admin/users` | List/filter tenants (`Status`, `Q`, `Page`, `Limit`) |
| `Admin.GetUser(ctx, id)` | `GET /admin/users/{id}` | Get tenant details and active key metadata |
| `Admin.UpdateUser(ctx, id, input)` | `PATCH /admin/users/{id}` | Update `Name`, `Email`, or `Status` (`active` \| `blocked`) |
| `Admin.UpdateQuota(ctx, id, bytes)` | `PATCH /admin/users/{id}/quota` | Update `quota_bytes` |
| `Admin.GetUsage(ctx, id)` | `GET /admin/users/{id}/usage` | Get `used_bytes`, `quota_bytes`, `object_count`, `utilization_percent` |
| `Admin.IssueKey(ctx, id, input)` | `POST /admin/users/{id}/keys` | Issue a tenant-scoped `bearer` or `s3` key |
| `Admin.RevokeKey(ctx, id, keyID)` | `DELETE /admin/users/{id}/keys/{keyId}` | Revoke a specific tenant key |
| `Admin.DeleteUser(ctx, id)` | `DELETE /admin/users/{id}` | Delete tenant, revoke keys, clean up blobs (`202 Accepted`) |

```go
// Create tenant with initial keys
created, err := blob.Admin.CreateUser(ctx, blobsdk.CreateTenantInput{
	Name:       "Alice",
	Email:      "alice@example.com",
	QuotaBytes: 10 * 1024 * 1024 * 1024,
	CreateKeys: true,
})

// Update quota & check usage
_, err = blob.Admin.UpdateQuota(ctx, tenantID, 50*1024*1024*1024)
usage, err := blob.Admin.GetUsage(ctx, tenantID)

// Issue & revoke a key
key, err := blob.Admin.IssueKey(ctx, tenantID, blobsdk.IssueKeyInput{
	Type:   "bearer",
	Label:  "backend-prod",
	Scopes: "read,write,delete",
})
_, err = blob.Admin.RevokeKey(ctx, tenantID, keyID)
```

## Error Handling (`APIError`)

Non-2xx responses return `*blobsdk.APIError` with `Status`, `Code`, `Message`, and `Details`:

```go
var apiErr *blobsdk.APIError
if errors.As(err, &apiErr) {
	fmt.Printf("HTTP %d (%s): %s\n", apiErr.Status, apiErr.Code, apiErr.Message)
}
```

## Health Check & System

```go
health, err := blob.Health(ctx)   // GET /health (public)
version, err := blob.Version(ctx) // GET /version (public)
metrics, err := blob.Metrics(ctx) // GET /metrics (requires APIKey)
```

## Development & Testing

```bash
go test -v ./test/...
```
