import { FormEvent, useEffect, useMemo, useState, type CSSProperties } from "react";
import type { PoolType, WorkspaceTier } from "@apiplat/web-shared";

const API_BASE = import.meta.env.VITE_ADMIN_API_BASE ?? "http://127.0.0.1:8087";

type Tab = "pools" | "nodes" | "workspaces";

interface Envelope<T> {
  code: number;
  message: string;
  data: T;
  requestId: string;
}

interface IPPool {
  id: number;
  code: string;
  name: string;
  poolType: PoolType;
  region: string;
  defaultTtlSec: number;
  enabled: boolean;
  nodeCount: number;
  healthyNodes: number;
}

interface IPNode {
  id: number;
  nodeId: string;
  poolId: number;
  poolCode: string;
  poolType: PoolType;
  ip: string;
  port: number;
  region: string;
  weight: number;
  healthStatus: string;
  certStatus: string;
  enabled: boolean;
}

interface WorkspaceRow {
  id: number;
  name: string;
  workspaceType: string;
  tier: WorkspaceTier;
  discountBps: number;
  status: string;
  dedicatedPoolId?: number;
  dedicatedPoolCode?: string;
  balanceFen: number;
}

async function api<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(`${API_BASE}${path}`, {
    ...init,
    headers: {
      "Content-Type": "application/json",
      ...(init?.headers ?? {})
    }
  });
  const body = (await res.json()) as Envelope<T>;
  if (!res.ok || body.code !== 0) {
    throw new Error(body.message || `HTTP ${res.status}`);
  }
  return body.data;
}

export function App() {
  const [tab, setTab] = useState<Tab>("pools");
  const [error, setError] = useState("");
  const [pools, setPools] = useState<IPPool[]>([]);
  const [nodes, setNodes] = useState<IPNode[]>([]);
  const [workspaces, setWorkspaces] = useState<WorkspaceRow[]>([]);

  const dedicatedPools = useMemo(
    () => pools.filter((p) => p.poolType === "dedicated"),
    [pools]
  );

  async function refresh() {
    setError("");
    try {
      const [poolData, nodeData, wsData] = await Promise.all([
        api<{ items: IPPool[] }>("/v1/admin/ip-pools"),
        api<{ items: IPNode[] }>("/v1/admin/ip-nodes"),
        api<{ items: WorkspaceRow[] }>("/v1/admin/workspaces")
      ]);
      setPools(poolData.items ?? []);
      setNodes(nodeData.items ?? []);
      setWorkspaces(wsData.items ?? []);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    }
  }

  useEffect(() => {
    void refresh();
  }, []);

  return (
    <main style={styles.page}>
      <header style={styles.header}>
        <div>
          <h1 style={{ margin: 0 }}>平台管理后台</h1>
          <p style={{ margin: "8px 0 0", color: "#555" }}>
            推荐首批模块：IP 池 / 节点管理 · 大客户等级开通与专属池绑定
          </p>
        </div>
        <button style={styles.button} onClick={() => void refresh()}>刷新</button>
      </header>

      <nav style={styles.nav}>
        {([
          ["pools", "IP 池"],
          ["nodes", "IP 节点"],
          ["workspaces", "大客户开通"]
        ] as const).map(([key, label]) => (
          <button
            key={key}
            style={tab === key ? styles.tabActive : styles.tab}
            onClick={() => setTab(key)}
          >
            {label}
          </button>
        ))}
      </nav>

      {error ? <div style={styles.error}>错误：{error}</div> : null}

      {tab === "pools" ? <PoolsPanel pools={pools} onCreated={() => void refresh()} onError={setError} /> : null}
      {tab === "nodes" ? <NodesPanel pools={pools} nodes={nodes} onChanged={() => void refresh()} onError={setError} /> : null}
      {tab === "workspaces" ? (
        <WorkspacesPanel
          workspaces={workspaces}
          dedicatedPools={dedicatedPools}
          onChanged={() => void refresh()}
          onError={setError}
        />
      ) : null}
    </main>
  );
}

function PoolsPanel({
  pools,
  onCreated,
  onError
}: {
  pools: IPPool[];
  onCreated: () => void;
  onError: (msg: string) => void;
}) {
  async function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    try {
      await api("/v1/admin/ip-pools", {
        method: "POST",
        body: JSON.stringify({
          code: fd.get("code"),
          name: fd.get("name"),
          poolType: fd.get("poolType"),
          region: fd.get("region") || "cn-east",
          defaultTtlSec: Number(fd.get("defaultTtlSec") || 120)
        })
      });
      e.currentTarget.reset();
      onCreated();
    } catch (err) {
      onError(err instanceof Error ? err.message : String(err));
    }
  }

  return (
    <section style={styles.card}>
      <h2>IP 池列表</h2>
      <table style={styles.table}>
        <thead>
          <tr>
            <th>ID</th><th>Code</th><th>名称</th><th>类型</th><th>区域</th><th>TTL</th><th>节点</th><th>健康</th>
          </tr>
        </thead>
        <tbody>
          {pools.map((p) => (
            <tr key={p.id}>
              <td>{p.id}</td>
              <td>{p.code}</td>
              <td>{p.name}</td>
              <td>{p.poolType}</td>
              <td>{p.region}</td>
              <td>{p.defaultTtlSec}s</td>
              <td>{p.nodeCount}</td>
              <td>{p.healthyNodes}</td>
            </tr>
          ))}
        </tbody>
      </table>

      <h3>新建 IP 池</h3>
      <form style={styles.form} onSubmit={onSubmit}>
        <input name="code" placeholder="code" required style={styles.input} />
        <input name="name" placeholder="名称" required style={styles.input} />
        <select name="poolType" defaultValue="shared" style={styles.input}>
          <option value="shared">shared</option>
          <option value="enterprise_shared">enterprise_shared</option>
          <option value="dedicated">dedicated</option>
        </select>
        <input name="region" placeholder="region (cn-east)" style={styles.input} />
        <input name="defaultTtlSec" placeholder="TTL 60-300" defaultValue={120} style={styles.input} />
        <button style={styles.button} type="submit">创建</button>
      </form>
    </section>
  );
}

function NodesPanel({
  pools,
  nodes,
  onChanged,
  onError
}: {
  pools: IPPool[];
  nodes: IPNode[];
  onChanged: () => void;
  onError: (msg: string) => void;
}) {
  async function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    try {
      await api("/v1/admin/ip-nodes", {
        method: "POST",
        body: JSON.stringify({
          nodeId: fd.get("nodeId"),
          poolId: Number(fd.get("poolId")),
          ip: fd.get("ip"),
          port: Number(fd.get("port") || 443),
          region: fd.get("region") || "cn-east",
          weight: Number(fd.get("weight") || 100),
          healthStatus: fd.get("healthStatus") || "healthy",
          certStatus: fd.get("certStatus") || "valid",
          enabled: fd.get("enabled") === "true"
        })
      });
      e.currentTarget.reset();
      onChanged();
    } catch (err) {
      onError(err instanceof Error ? err.message : String(err));
    }
  }

  async function toggleEnabled(node: IPNode) {
    try {
      await api(`/v1/admin/ip-nodes/${node.id}`, {
        method: "PATCH",
        body: JSON.stringify({ enabled: !node.enabled })
      });
      onChanged();
    } catch (err) {
      onError(err instanceof Error ? err.message : String(err));
    }
  }

  return (
    <section style={styles.card}>
      <h2>IP 节点</h2>
      <p style={{ color: "#666" }}>上架门禁：仅 `certStatus=valid|expiring` 的节点可启用调度。</p>
      <table style={styles.table}>
        <thead>
          <tr>
            <th>Node</th><th>池</th><th>IP:Port</th><th>健康</th><th>证书</th><th>权重</th><th>启用</th><th>操作</th>
          </tr>
        </thead>
        <tbody>
          {nodes.map((n) => (
            <tr key={n.id}>
              <td>{n.nodeId}</td>
              <td>{n.poolCode}<br /><small>{n.poolType}</small></td>
              <td>{n.ip}:{n.port}</td>
              <td>{n.healthStatus}</td>
              <td>{n.certStatus}</td>
              <td>{n.weight}</td>
              <td>{n.enabled ? "是" : "否"}</td>
              <td>
                <button style={styles.buttonSmall} onClick={() => void toggleEnabled(n)}>
                  {n.enabled ? "下架" : "上架"}
                </button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>

      <h3>新增节点</h3>
      <form style={styles.form} onSubmit={onSubmit}>
        <input name="nodeId" placeholder="nodeId" required style={styles.input} />
        <select name="poolId" required style={styles.input} defaultValue={pools[0]?.id}>
          {pools.map((p) => (
            <option key={p.id} value={p.id}>{p.code} ({p.poolType})</option>
          ))}
        </select>
        <input name="ip" placeholder="IP" required style={styles.input} />
        <input name="port" placeholder="port" defaultValue={443} style={styles.input} />
        <input name="weight" placeholder="weight" defaultValue={100} style={styles.input} />
        <select name="certStatus" defaultValue="valid" style={styles.input}>
          <option value="valid">valid</option>
          <option value="expiring">expiring</option>
          <option value="pending">pending</option>
          <option value="invalid">invalid</option>
        </select>
        <select name="enabled" defaultValue="false" style={styles.input}>
          <option value="false">暂不上架</option>
          <option value="true">直接上架</option>
        </select>
        <button style={styles.button} type="submit">创建节点</button>
      </form>
    </section>
  );
}

function WorkspacesPanel({
  workspaces,
  dedicatedPools,
  onChanged,
  onError
}: {
  workspaces: WorkspaceRow[];
  dedicatedPools: IPPool[];
  onChanged: () => void;
  onError: (msg: string) => void;
}) {
  const [selectedId, setSelectedId] = useState<number | null>(workspaces[0]?.id ?? null);
  const selected = workspaces.find((w) => w.id === selectedId) ?? workspaces[0];

  useEffect(() => {
    if (!selectedId && workspaces[0]) setSelectedId(workspaces[0].id);
  }, [workspaces, selectedId]);

  async function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (!selected) return;
    const fd = new FormData(e.currentTarget);
    const dedicatedRaw = String(fd.get("dedicatedPoolId") || "");
    try {
      await api(`/v1/admin/workspaces/${selected.id}/tier`, {
        method: "PUT",
        body: JSON.stringify({
          tier: fd.get("tier"),
          discountBps: Number(fd.get("discountBps") || 10000),
          expiresAt: fd.get("expiresAt") || null,
          dedicatedPoolId: dedicatedRaw ? Number(dedicatedRaw) : null
        })
      });
      onChanged();
    } catch (err) {
      onError(err instanceof Error ? err.message : String(err));
    }
  }

  return (
    <section style={styles.card}>
      <h2>工作区等级 / 大客户开通</h2>
      <table style={styles.table}>
        <thead>
          <tr>
            <th>ID</th><th>名称</th><th>等级</th><th>折扣(bps)</th><th>专属池</th><th>余额(分)</th><th>操作</th>
          </tr>
        </thead>
        <tbody>
          {workspaces.map((w) => (
            <tr key={w.id} style={selected?.id === w.id ? { background: "#f3f7ff" } : undefined}>
              <td>{w.id}</td>
              <td>{w.name}</td>
              <td>{w.tier}</td>
              <td>{w.discountBps}</td>
              <td>{w.dedicatedPoolCode || "-"}</td>
              <td>{w.balanceFen}</td>
              <td>
                <button style={styles.buttonSmall} onClick={() => setSelectedId(w.id)}>编辑</button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>

      {selected ? (
        <>
          <h3>调整：{selected.name}（#{selected.id}）</h3>
          <form style={styles.form} onSubmit={onSubmit}>
            <select name="tier" defaultValue={selected.tier} style={styles.input}>
              <option value="standard">standard（一般用户）</option>
              <option value="enterprise">enterprise（大客户）</option>
            </select>
            <input
              name="discountBps"
              type="number"
              min={1}
              max={10000}
              defaultValue={selected.discountBps}
              style={styles.input}
              placeholder="折扣 bps，10000=原价，8000=8折"
            />
            <input name="expiresAt" placeholder="有效期 RFC3339（可选）" style={styles.input} />
            <select name="dedicatedPoolId" defaultValue={selected.dedicatedPoolId ?? ""} style={styles.input}>
              <option value="">不绑定专属池</option>
              {dedicatedPools.map((p) => (
                <option key={p.id} value={p.id}>{p.code}</option>
              ))}
            </select>
            <button style={styles.button} type="submit">保存等级与专属池</button>
          </form>
        </>
      ) : null}
    </section>
  );
}

const styles: Record<string, CSSProperties> = {
  page: { fontFamily: "ui-sans-serif, system-ui, sans-serif", maxWidth: 1100, margin: "24px auto", padding: "0 16px 48px" },
  header: { display: "flex", justifyContent: "space-between", alignItems: "flex-start", gap: 16 },
  nav: { display: "flex", gap: 8, margin: "20px 0" },
  tab: { padding: "8px 14px", border: "1px solid #ccc", background: "#fff", cursor: "pointer", borderRadius: 6 },
  tabActive: { padding: "8px 14px", border: "1px solid #1d4ed8", background: "#dbeafe", cursor: "pointer", borderRadius: 6 },
  card: { border: "1px solid #e5e7eb", borderRadius: 10, padding: 16, background: "#fff" },
  table: { width: "100%", borderCollapse: "collapse", fontSize: 14 },
  form: { display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(160px, 1fr))", gap: 8, marginTop: 12 },
  input: { padding: "8px 10px", border: "1px solid #cbd5e1", borderRadius: 6 },
  button: { padding: "8px 14px", border: "none", borderRadius: 6, background: "#1d4ed8", color: "#fff", cursor: "pointer" },
  buttonSmall: { padding: "4px 8px", border: "1px solid #94a3b8", borderRadius: 4, background: "#f8fafc", cursor: "pointer" },
  error: { background: "#fef2f2", color: "#b91c1c", padding: 12, borderRadius: 8, marginBottom: 12 }
};

// fix table header cells spacing via global-ish approach in JSX above
