import type { BlobHttpClient } from "../http.js";
import type {
	CreateTenantInput,
	IssueKeyInput,
	TenantUsage,
	TenantUser,
	UpdateTenantInput,
} from "../types.js";

export function createAdminModule(http: BlobHttpClient) {
	return {
		createUser: (input: CreateTenantInput) =>
			http.request<{ user?: TenantUser; [key: string]: unknown }>(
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
			return http.request<{ users?: TenantUser[]; [key: string]: unknown }>(
				`/admin/users${q ? `?${q}` : ""}`,
				{ method: "GET", auth: "master" },
			);
		},

		getUser: (id: string) =>
			http.request<TenantUser>(`/admin/users/${encodeURIComponent(id)}`, {
				method: "GET",
				auth: "master",
			}),

		updateUser: (id: string, input: UpdateTenantInput) =>
			http.request<TenantUser>(`/admin/users/${encodeURIComponent(id)}`, {
				method: "PATCH",
				auth: "master",
				headers: { "Content-Type": "application/json" },
				body: JSON.stringify(input),
			}),

		updateQuota: (id: string, quotaBytes: number) =>
			http.request<TenantUser>(`/admin/users/${encodeURIComponent(id)}/quota`, {
				method: "PATCH",
				auth: "master",
				headers: { "Content-Type": "application/json" },
				body: JSON.stringify({ quota_bytes: quotaBytes }),
			}),

		getUsage: (id: string) =>
			http.request<TenantUsage>(
				`/admin/users/${encodeURIComponent(id)}/usage`,
				{
					method: "GET",
					auth: "master",
				},
			),

		deleteUser: (id: string) =>
			http.request(`/admin/users/${encodeURIComponent(id)}`, {
				method: "DELETE",
				auth: "master",
			}),

		issueKey: (id: string, input: IssueKeyInput) =>
			http.request(`/admin/users/${encodeURIComponent(id)}/keys`, {
				method: "POST",
				auth: "master",
				headers: { "Content-Type": "application/json" },
				body: JSON.stringify(input),
			}),

		revokeKey: (id: string, keyId: string) =>
			http.request(
				`/admin/users/${encodeURIComponent(id)}/keys/${encodeURIComponent(keyId)}`,
				{
					method: "DELETE",
					auth: "master",
				},
			),
	};
}
