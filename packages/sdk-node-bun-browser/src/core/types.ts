export interface BlobClientOptions {
	/** Base URL of the Blob server (e.g. https://blob.example.com) */
	baseUrl: string;
	/** Tenant Bearer API key for /blob/* operations */
	apiKey?: string;
	/** Privileged master token for /admin/users/* operations */
	masterToken?: string;
	/** Custom fetch implementation (defaults to globalThis.fetch) */
	fetch?: typeof fetch;
	/** Optional default request headers */
	headers?: Record<string, string>;
}

export interface BlobObject {
	id: string;
	key?: string;
	bucket?: string;
	size?: number;
	content_type?: string;
	etag?: string;
	url?: string;
	created_at?: string;
	[key: string]: unknown;
}

export interface UploadOptions {
	key?: string;
	bucket?: string;
	contentType?: string;
	fileName?: string;
}

export interface ListBlobsOptions {
	prefix?: string;
	bucket?: string;
	page?: number;
	limit?: number;
	pageSize?: number;
	meta?: Record<string, string>;
}

export interface TenantUser {
	id: string;
	name: string;
	email: string;
	status: "active" | "blocked" | string;
	quota_bytes: number;
	used_bytes?: number;
	created_at?: string;
	[key: string]: unknown;
}

export interface CreateTenantInput {
	name: string;
	email: string;
	quota_bytes: number;
	create_keys?: boolean;
}

export interface UpdateTenantInput {
	name?: string;
	email?: string;
	status?: "active" | "blocked";
}

export interface TenantUsage {
	used_bytes: number;
	quota_bytes: number;
	object_count: number;
	utilization_percent: number;
}

export interface IssueKeyInput {
	type: "bearer" | "s3";
	name?: string;
}
