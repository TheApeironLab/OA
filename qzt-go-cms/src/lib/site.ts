/** 站点级常量, 供 SEO 与导航使用。 */

export const SITE = {
  name: process.env.NEXT_PUBLIC_SITE_NAME ?? "行简官网",
  url: (process.env.NEXT_PUBLIC_SITE_URL ?? "http://localhost:3000").replace(/\/$/, ""),
  description:
    "免费开源的一体化企业管理系统: CRM 客户管理 / HRM 人事 / OA 办公 / CMS 企业官网 / 进销存 / 财务 / 审批流等 13 个模块, MIT 协议零授权费, 支持私有化部署与 AI 集成; 另承接软件定制开发(外包)",
};

export const NAV = [
  { href: "/", label: "首页" },
  { href: "/products", label: "产品" },
  { href: "/faq", label: "常见问题" },
  { href: "/partners", label: "合作伙伴" },
  { href: "/team", label: "团队" },
  { href: "/news", label: "新闻动态" },
  { href: "/contact", label: "联系我们" },
] as const;
