import type { WorkspaceTier } from "@apiplat/web-shared";

const modules = [
  "总览（余额 / 客户等级 / 节点池状态）",
  "API Keys（创建 / 轮换 / 吊销 / 掩码展示）",
  "用量与调用明细（按接口 / 通道 / 节点筛选与导出）",
  "充值中心（微信支付 / 支付宝 / 对公入账指引）",
  "发票工单（抬头管理 / 开票申请 / 进度查询）",
  "团队管理（Owner / Admin / Developer / Billing）",
  "快速接入（一键测试 GET /v1/endpoints 与代码模板）"
];

export function App() {
  const tier: WorkspaceTier = "standard";
  return (
    <main style={{ fontFamily: "system-ui, sans-serif", maxWidth: 880, margin: "40px auto", padding: "0 20px" }}>
      <h1>开发者控制台（M1 骨架）</h1>
      <p>当前示例工作区等级：<strong>{tier}</strong>（M1 接入 auth-service 与 dispatch-api）</p>
      <ul>
        {modules.map((item) => (
          <li key={item} style={{ marginBottom: 8 }}>{item}</li>
        ))}
      </ul>
    </main>
  );
}
