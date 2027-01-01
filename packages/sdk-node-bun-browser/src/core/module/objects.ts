import { BlobApiError } from "../errors.js";
import type { BlobHttpClient } from "../http.js";
import type { BlobObject, ListBlobsOptions, UploadOptions } from "../types.js";

export function createObjectsModule(http: BlobHttpClient) {
	const getUrl = (id: string) =>
		`${http.baseUrl}/blob/${encodeURIComponent(id)}`;

	const getDownloadUrl = (
		id: string,
		params?: { grant_id?: string; expires?: number; signature?: string },
	) => {
		const qs = new URLSearchParams();
		if (params?.grant_id) qs.set("grant_id", params.grant_id);
		if (params?.expires !== undefined)
			qs.set("expires", String(params.expires));
		if (params?.signature) qs.set("signature", params.signature);
		const q = qs.toString();
		return `${http.baseUrl}/blob/${encodeURIComponent(id)}/download${q ? `?${q}` : ""}`;
	};

	const getViewUrl = (id: string) =>
		`${http.baseUrl}/blob/${encodeURIComponent(id)}/view`;

	return {
		getUrl,
		getDownloadUrl,
		getViewUrl,

		list(options: ListBlobsOptions = {}) {
			const params = new URLSearchParams();
			if (options.prefix) params.set("prefix", options.prefix);
			if (options.bucket) params.set("bucket", options.bucket);
			if (options.page !== undefined) params.set("page", String(options.page));
			if (options.limit !== undefined)
				params.set("limit", String(options.limit));
			if (options.pageSize !== undefined)
				params.set("page_size", String(options.pageSize));
			if (options.meta) {
				for (const [k, v] of Object.entries(options.meta)) {
					if (k && v) params.set(`meta.${k}`, v);
				}
			}
			const qs = params.toString();
			return http.request<{ items?: BlobObject[]; [key: string]: unknown }>(
				`/blob${qs ? `?${qs}` : ""}`,
				{ method: "GET" },
			);
		},

		upload(
			data: Blob | Uint8Array | ArrayBuffer | string,
			options: UploadOptions = {},
		) {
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

			return http.request<BlobObject>("/blob", { method: "PUT", body: form });
		},

		async get(id: string): Promise<Response> {
			const headers = new Headers(http.defaultHeaders);
			if (http.apiKey) headers.set("Authorization", `Bearer ${http.apiKey}`);
			const res = await http.fetchFn(getUrl(id), { method: "GET", headers });
			if (!res.ok) {
				throw new BlobApiError(
					`Failed to fetch blob ${id} (${res.status})`,
					res.status,
				);
			}
			return res;
		},

		async download(
			id: string,
			params?: { grant_id?: string; expires?: number; signature?: string },
		): Promise<Response> {
			const headers = new Headers(http.defaultHeaders);
			if (http.apiKey) headers.set("Authorization", `Bearer ${http.apiKey}`);
			const res = await http.fetchFn(getDownloadUrl(id, params), {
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
		},

		update(id: string, input: Record<string, unknown>) {
			return http.request<BlobObject>(`/blob/${encodeURIComponent(id)}`, {
				method: "POST",
				headers: { "Content-Type": "application/json" },
				body: JSON.stringify(input),
			});
		},

		delete(id: string) {
			return http.request(`/blob/${encodeURIComponent(id)}`, {
				method: "DELETE",
			});
		},

		sign(
			id: string,
			input: {
				expires_hours: number;
				max_downloads?: number;
				grant_id?: string;
			},
		) {
			return http.request<{
				download_url?: string;
				view_url?: string;
				[key: string]: unknown;
			}>(`/blob/${encodeURIComponent(id)}/sign`, {
				method: "POST",
				headers: { "Content-Type": "application/json" },
				body: JSON.stringify(input),
			});
		},
	};
}
