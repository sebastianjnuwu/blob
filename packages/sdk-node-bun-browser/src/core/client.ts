import { BlobHttpClient } from "./http.js";
import { createAdminModule } from "./module/admin.js";
import { createFoldersModule } from "./module/folders.js";
import { createMultipartModule } from "./module/multipart.js";
import { createObjectsModule } from "./module/objects.js";
import type { BlobClientOptions } from "./types.js";

export class BlobClient {
	private readonly http: BlobHttpClient;
	private readonly objects: ReturnType<typeof createObjectsModule>;
	private readonly multipart: ReturnType<typeof createMultipartModule>;
	private readonly folders: ReturnType<typeof createFoldersModule>;

	readonly admin: ReturnType<typeof createAdminModule>;

	constructor(options: BlobClientOptions) {
		this.http = new BlobHttpClient(options);
		this.objects = createObjectsModule(this.http);
		this.multipart = createMultipartModule(this.http);
		this.folders = createFoldersModule(this.http);
		this.admin = createAdminModule(this.http);
	}

	health = () => this.http.request("/health", { method: "GET", auth: "none" });
	version = () =>
		this.http.request("/version", { method: "GET", auth: "none" });
	metrics = () => this.http.request("/metrics", { method: "GET" });

	list = (
		...args: Parameters<ReturnType<typeof createObjectsModule>["list"]>
	) => this.objects.list(...args);
	upload = (
		...args: Parameters<ReturnType<typeof createObjectsModule>["upload"]>
	) => this.objects.upload(...args);
	get = (...args: Parameters<ReturnType<typeof createObjectsModule>["get"]>) =>
		this.objects.get(...args);
	getUrl = (
		...args: Parameters<ReturnType<typeof createObjectsModule>["getUrl"]>
	) => this.objects.getUrl(...args);
	download = (
		...args: Parameters<ReturnType<typeof createObjectsModule>["download"]>
	) => this.objects.download(...args);
	getDownloadUrl = (
		...args: Parameters<
			ReturnType<typeof createObjectsModule>["getDownloadUrl"]
		>
	) => this.objects.getDownloadUrl(...args);
	getViewUrl = (
		...args: Parameters<ReturnType<typeof createObjectsModule>["getViewUrl"]>
	) => this.objects.getViewUrl(...args);
	update = (
		...args: Parameters<ReturnType<typeof createObjectsModule>["update"]>
	) => this.objects.update(...args);
	delete = (
		...args: Parameters<ReturnType<typeof createObjectsModule>["delete"]>
	) => this.objects.delete(...args);
	sign = (
		...args: Parameters<ReturnType<typeof createObjectsModule>["sign"]>
	) => this.objects.sign(...args);

	initiateMultipart = (
		...args: Parameters<
			ReturnType<typeof createMultipartModule>["initiateMultipart"]
		>
	) => this.multipart.initiateMultipart(...args);
	uploadChunk = (
		...args: Parameters<ReturnType<typeof createMultipartModule>["uploadChunk"]>
	) => this.multipart.uploadChunk(...args);
	completeMultipart = (
		...args: Parameters<
			ReturnType<typeof createMultipartModule>["completeMultipart"]
		>
	) => this.multipart.completeMultipart(...args);
	getMultipartStatus = (
		...args: Parameters<
			ReturnType<typeof createMultipartModule>["getMultipartStatus"]
		>
	) => this.multipart.getMultipartStatus(...args);

	renameFolder = (
		...args: Parameters<ReturnType<typeof createFoldersModule>["renameFolder"]>
	) => this.folders.renameFolder(...args);
	deleteFolder = (
		...args: Parameters<ReturnType<typeof createFoldersModule>["deleteFolder"]>
	) => this.folders.deleteFolder(...args);
}
