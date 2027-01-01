import { BlobApiError } from "./errors.js";
import type { BlobClientOptions } from "./types.js";

export type AuthMode = "bearer" | "master" | "none";

export class BlobHttpClient {
	readonly baseUrl: string;
	readonly apiKey?: string;
	readonly masterToken?: string;
	readonly fetchFn: typeof fetch;
	readonly defaultHeaders: Record<string, string>;

	constructor(options: BlobClientOptions) {
		let end = options.baseUrl.length;
		while (end > 0 && options.baseUrl.charCodeAt(end - 1) === 47) {
			end--;
		}
		this.baseUrl = options.baseUrl.slice(0, end);
		this.apiKey = options.apiKey;
		this.masterToken = options.masterToken;
		this.fetchFn = options.fetch ?? globalThis.fetch;
		this.defaultHeaders = options.headers ?? {};
	}

	async request<T>(
		path: string,
		init: RequestInit & { auth?: AuthMode } = {},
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
}
