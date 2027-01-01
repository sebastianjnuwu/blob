import type { BlobHttpClient } from "../http.js";
import type { BlobObject } from "../types.js";

export function createMultipartModule(http: BlobHttpClient) {
	return {
		initiateMultipart(input: {
			filename: string;
			mime?: string;
			size: number;
			bucket?: string;
		}) {
			return http.request<{ id: string; [key: string]: unknown }>(
				"/blob/initiate",
				{
					method: "POST",
					headers: { "Content-Type": "application/json" },
					body: JSON.stringify(input),
				},
			);
		},

		uploadChunk(
			id: string,
			chunk: Blob | Uint8Array | ArrayBuffer,
			index: number,
		) {
			return http.request(
				`/blob/${encodeURIComponent(id)}/chunk?index=${index}`,
				{
					method: "PUT",
					body: chunk instanceof Blob ? chunk : new Blob([chunk as BlobPart]),
				},
			);
		},

		completeMultipart(id: string) {
			return http.request<BlobObject>(
				`/blob/${encodeURIComponent(id)}/complete`,
				{
					method: "POST",
				},
			);
		},

		getMultipartStatus(id: string) {
			return http.request(`/blob/${encodeURIComponent(id)}/status`, {
				method: "GET",
			});
		},
	};
}
