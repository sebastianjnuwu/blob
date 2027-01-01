import { BlobApiError } from "./errors.js";
import type {
	BlobClientOptions,
	BlobObject,
	CreateTenantInput,
	IssueKeyInput,
	ListBlobsOptions,
	TenantUsage,
	TenantUser,
	UpdateTenantInput,
	UploadOptions,
} from "./types.js";

export class BlobClient {
	private readonly baseUrl: string;
	private readonly apiKey?: string;
	private readonly masterToken?: string;
	private readonly fetchFn: typeof fetch;
	private readonly defaultHeaders: Record<string, string>;

	constructor(options: BlobClientOptions) {
		this.baseUrl = options.baseUrl.replace(/\/+$/, "");
		this.apiKey = options.apiKey;
		this.masterToken = options.masterToken;
		this.fetchFn = options.fetch ?? globalThis.fetch;
		this.defaultHeaders = options.headers ?? {};
	}

	private async request<T>(
		path: string,
		init: RequestInit & { auth?: "bearer" | "master" | "none" } = {},
	): Promise<T> {
		const { auth = "bearer", headers: initHeaders, ...rest } = init;
		const headers = new Headers(this.defaultHeaders);

		if (initHeaders) {
			new Headers(initHeaders).forEach((v, k) => {
				headers.set(k, v);
			});
		}

		if (auth === "bearer" && this.apiKey) {
			headers.set("Authorization", `Bearer ${this.apiKey}`);
		} else if (auth === "master" && this.masterToken) {
			headers.set("Authorization", `Bearer ${this.masterToken}`);
		}

		const res = await this.fetchFn(`${this.baseUrl}${path}`, {
			...rest,
			headers,
		});

		const contentType = res.headers.get("content-type") ?? "";
		const isJson = contentType.includes("application/json");
		const payload = isJson
			? await res.json().catch(() => null)
			: await res.text().catch(() => null);

		if (!res.ok) {
			const msg =
				(payload &&
					typeof payload === "object" &&
					"error" in payload &&
					String(payload.error)) ||
				(payload &&
					typeof payload === "object" &&
					"message" in payload &&
					String(payload.message)) ||
				`Blob API request failed with status ${res.status}`;
			const code =
				payload && typeof payload === "object" && "code" in payload
					? String(payload.code)
					: undefined;
			throw new BlobApiError(msg, res.status, code, payload);
		}

		return payload as T;
	}

	/** Check server health */
	async health(): Promise<unknown> {
		return this.request("/health", { method: "GET", auth: "none" });
	}

	/** Get build version and commit metadata */
	async version(): Promise<unknown> {
		return this.request("/version", { method: "GET", auth: "none" });
	}

	/** Get storage and traffic metrics */
	async metrics(): Promise<unknown> {
		return this.request("/metrics", { method: "GET" });
	}

	/** List stored blobs */
	async list(
		options: ListBlobsOptions = {},
	): Promise<{ items?: BlobObject[]; [key: string]: unknown }> {
		const params = new URLSearchParams();
		if (options.prefix) params.set("prefix", options.prefix);
		if (options.bucket) params.set("bucket", options.bucket);
		if (options.page !== undefined) params.set("page", String(options.page));
		if (options.limit !== undefined) params.set("limit", String(options.limit));
		const qs = params.toString();
		return this.request(`/blob${qs ? `?${qs}` : ""}`, { method: "GET" });
	}

	/** Upload a file/buffer/string to Blob */
	async upload(
		data: Blob | Uint8Array | ArrayBuffer | string,
		options: UploadOptions = {},
	): Promise<BlobObject> {
		const form = new FormData();
		const blob =
			data instanceof Blob
				? data
				: typeof data === "string"
					? new Blob([data], { type: options.contentType ?? "text/plain" })
					: new Blob([data as BlobPart], {
							type: options.contentType ?? "application/octet-stream",
						});

		form.append("file", blob, options.fileName ?? options.key ?? "file");
		if (options.key) form.append("key", options.key);
		if (options.bucket) form.append("bucket", options.bucket);

		return this.request<BlobObject>("/blob", {
			method: "POST",
			body: form,
		});
	}

	/** Download a blob as a raw Response */
	async get(id: string): Promise<Response> {
		const headers = new Headers(this.defaultHeaders);
		if (this.apiKey) headers.set("Authorization", `Bearer ${this.apiKey}`);
		const res = await this.fetchFn(this.getUrl(id), { method: "GET", headers });
		if (!res.ok) {
			throw new BlobApiError(
				`Failed to fetch blob ${id} (${res.status})`,
				res.status,
			);
		}
		return res;
	}

	/** Build direct URL for a blob ID */
	getUrl(id: string): string {
		return `${this.baseUrl}/blob/${encodeURIComponent(id)}`;
	}

	/** Update blob metadata (key, bucket, expires_at, etc.) */
	async update(
		id: string,
		input: Record<string, unknown>,
	): Promise<BlobObject> {
		return this.request<BlobObject>(`/blob/${encodeURIComponent(id)}`, {
			method: "PATCH",
			headers: { "Content-Type": "application/json" },
			body: JSON.stringify(input),
		});
	}

	/** Download blob file (supports signed grant query params) */
	async download(
		id: string,
		params?: { grant_id?: string; expires?: number; signature?: string },
	): Promise<Response> {
		const headers = new Headers(this.defaultHeaders);
		if (this.apiKey) headers.set("Authorization", `Bearer ${this.apiKey}`);
		const res = await this.fetchFn(this.getDownloadUrl(id, params), {
			method: "GET",
			headers,
		});
		if (!res.ok) {
			throw new BlobApiError(
				`Failed to download blob ${id} (${res.status})`,
				res.status,
			);
		}
		return res;
	}

	/** Build download URL for a blob ID */
	getDownloadUrl(
		id: string,
		params?: { grant_id?: string; expires?: number; signature?: string },
	): string {
		const qs = new URLSearchParams();
		if (params?.grant_id) qs.set("grant_id", params.grant_id);
		if (params?.expires !== undefined)
			qs.set("expires", String(params.expires));
		if (params?.signature) qs.set("signature", params.signature);
		const q = qs.toString();
		return `${this.baseUrl}/blob/${encodeURIComponent(id)}/download${q ? `?${q}` : ""}`;
	}

	/** Build inline view URL for a blob ID */
	getViewUrl(id: string): string {
		return `${this.baseUrl}/blob/${encodeURIComponent(id)}/view`;
	}

	/** Generate signed download/view URLs or a download-limited grant */
	async sign(
		id: string,
		input: { expires_hours: number; max_downloads?: number; grant_id?: string },
	): Promise<{
		download_url?: string;
		view_url?: string;
		[key: string]: unknown;
	}> {
		return this.request(`/blob/${encodeURIComponent(id)}/sign`, {
			method: "POST",
			headers: { "Content-Type": "application/json" },
			body: JSON.stringify(input),
		});
	}

	/** Initiate a chunked multipart upload for large files */
	async initiateMultipart(input: {
		filename: string;
		mime?: string;
		size: number;
		bucket?: string;
	}): Promise<{ id: string; [key: string]: unknown }> {
		return this.request("/blob/initiate", {
			method: "POST",
			headers: { "Content-Type": "application/json" },
			body: JSON.stringify(input),
		});
	}

	/** Upload a single chunk of a multipart upload */
	async uploadChunk(
		id: string,
		chunk: Blob | Uint8Array | ArrayBuffer,
		index: number,
	): Promise<unknown> {
		return this.request(
			`/blob/${encodeURIComponent(id)}/chunk?index=${index}`,
			{
				method: "PUT",
				body: chunk instanceof Blob ? chunk : new Blob([chunk as BlobPart]),
			},
		);
	}

	/** Complete a multipart upload */
	async completeMultipart(id: string): Promise<BlobObject> {
		return this.request<BlobObject>(
			`/blob/${encodeURIComponent(id)}/complete`,
			{
				method: "POST",
			},
		);
	}

	/** Check multipart upload status */
	async getMultipartStatus(id: string): Promise<unknown> {
		return this.request(`/blob/${encodeURIComponent(id)}/status`, {
			method: "GET",
		});
	}

	/** Delete a single blob by ID */
	async delete(id: string): Promise<unknown> {
		return this.request(`/blob/${encodeURIComponent(id)}`, {
			method: "DELETE",
		});
	}

	/** Rename/move a folder prefix without breaking /blob/{id} URLs */
	async renameFolder(from: string, to: string): Promise<unknown> {
		return this.request("/blob/folders/rename", {
			method: "POST",
			headers: { "Content-Type": "application/json" },
			body: JSON.stringify({ from, to }),
		});
	}

	/** Recursively delete all objects under a folder prefix */
	async deleteFolder(prefix: string): Promise<unknown> {
		const params = new URLSearchParams({ prefix });
		return this.request(`/blob/folders?${params.toString()}`, {
			method: "DELETE",
		});
	}

	/** Multi-tenant administration endpoints (requires masterToken) */
	readonly admin = {
		createUser: (input: CreateTenantInput) =>
			this.request<{ user?: TenantUser; [key: string]: unknown }>(
				"/admin/users",
				{
					method: "POST",
					auth: "master",
					headers: { "Content-Type": "application/json" },
					body: JSON.stringify(input),
				},
			),

		listUsers: (params?: {
			page?: number;
			limit?: number;
			status?: string;
			q?: string;
		}) => {
			const qs = new URLSearchParams();
			if (params?.page !== undefined) qs.set("page", String(params.page));
			if (params?.limit !== undefined) qs.set("limit", String(params.limit));
			if (params?.status) qs.set("status", params.status);
			if (params?.q) qs.set("q", params.q);
			const q = qs.toString();
			return this.request<{ users?: TenantUser[]; [key: string]: unknown }>(
				`/admin/users${q ? `?${q}` : ""}`,
				{ method: "GET", auth: "master" },
			);
		},

		getUser: (id: string) =>
			this.request<TenantUser>(`/admin/users/${encodeURIComponent(id)}`, {
				method: "GET",
				auth: "master",
			}),

		updateUser: (id: string, input: UpdateTenantInput) =>
			this.request<TenantUser>(`/admin/users/${encodeURIComponent(id)}`, {
				method: "PATCH",
				auth: "master",
				headers: { "Content-Type": "application/json" },
				body: JSON.stringify(input),
			}),

		updateQuota: (id: string, quotaBytes: number) =>
			this.request<TenantUser>(`/admin/users/${encodeURIComponent(id)}/quota`, {
				method: "PATCH",
				auth: "master",
				headers: { "Content-Type": "application/json" },
				body: JSON.stringify({ quota_bytes: quotaBytes }),
			}),

		getUsage: (id: string) =>
			this.request<TenantUsage>(
				`/admin/users/${encodeURIComponent(id)}/usage`,
				{
					method: "GET",
					auth: "master",
				},
			),

		deleteUser: (id: string) =>
			this.request(`/admin/users/${encodeURIComponent(id)}`, {
				method: "DELETE",
				auth: "master",
			}),

		issueKey: (id: string, input: IssueKeyInput) =>
			this.request(`/admin/users/${encodeURIComponent(id)}/keys`, {
				method: "POST",
				auth: "master",
				headers: { "Content-Type": "application/json" },
				body: JSON.stringify(input),
			}),

		revokeKey: (id: string, keyId: string) =>
			this.request(
				`/admin/users/${encodeURIComponent(id)}/keys/${encodeURIComponent(keyId)}`,
				{
					method: "DELETE",
					auth: "master",
				},
			),
	};
}
