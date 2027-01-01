import type { BlobHttpClient } from "../http.js";

export function createFoldersModule(http: BlobHttpClient) {
	return {
		renameFolder(from: string, to: string) {
			return http.request("/blob/folders/rename", {
				method: "POST",
				headers: { "Content-Type": "application/json" },
				body: JSON.stringify({ from, to }),
			});
		},

		deleteFolder(prefix: string) {
			const params = new URLSearchParams({ prefix });
			return http.request(`/blob/folders?${params.toString()}`, {
				method: "DELETE",
			});
		},
	};
}
