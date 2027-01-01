import { BlobClient } from "./client.js";
import type { BlobClientOptions } from "./types.js";

export { BlobClient } from "./client.js";
export { BlobApiError } from "./errors.js";

export function createBlobClient(options: BlobClientOptions): BlobClient {
	return new BlobClient(options);
}
export type {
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
