export type WorkspaceTier = "standard" | "enterprise";

export type PoolType = "shared" | "enterprise_shared" | "dedicated";

export type BillingMode = "on_success" | "on_request";

export interface ApiEnvelope<T> {
  code: number;
  message: string;
  data: T;
  requestId: string;
  recordTime: string;
}

export interface EndpointItem {
  nodeId: string;
  ip: string;
  port: number;
  protocol: "https";
  baseUrl: string;
  weight: number;
  region: string;
  poolType: PoolType;
}

export interface DiscoveryData {
  tier: WorkspaceTier;
  ttlSeconds: number;
  refreshAfter: number;
  routeToken: string;
  endpoints: EndpointItem[];
}
