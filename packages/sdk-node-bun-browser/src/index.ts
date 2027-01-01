import { BlobClient } from "./core/client.js";
import type { BlobClientOptions } from "./core/types.js";

export { BlobClient } from "./core/client.js";
export { BlobApiError } from "./core/errors.js";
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
} from "./core/types.js";

export function createBlobClient(options: BlobClientOptions): BlobClient {
	return new BlobClient(options);
}
