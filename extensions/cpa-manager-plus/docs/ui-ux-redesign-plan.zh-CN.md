# CPAMP（CPA Manager Plus）后台管理面板 UI/UX 全量审查与现代化重构计划

> **范围**：`extensions/cpa-manager-plus/apps/web/` 全部页面（管理员面板 + 租户自服务面板 + 登录/初始化向导 + 全局基础组件与样式系统）  
> **目标**：修复全部 UI 错位、层级遮挡、CSS 变量失效与暗色模式缺陷；围绕**现代极简、零门槛、一眼看懂**的小白友好设计语言重构导航、文案、按钮语义与交互流程。

---

## 一、设计原则（现代化简约小白风格）

参考 Linear、Vercel、Stripe Dashboard 等现代 SaaS 后台与渐进式披露（Progressive Disclosure）实践，本次改造统一遵循以下 5 条原则：

1. **一眼看懂（Zero-Guesswork UI）**
   - 所有主操作与高频按钮必须「图标 + 明确动词标签」同时展示，禁止把核心动作藏在无文字图标（如仅一个 `✓`、`01`、星星图标）或彩蛋手势（连点 7 次）里。
   - 彻底消灭面向用户的内部实现术语和黑话（如 `auth_index`、`deadLetters`、`usage` 队列、`EWMA Alpha`、`Sticky Escape`、`智商测试`、`上一步/下一步` 分页），统一改为直白人话 + 一句话场景说明。
2. **渐进式披露（Progressive Disclosure）**
   - 默认只展示 80% 新手日常最需要的字段与状态；高级参数（如限流细项、粘性逃逸参数、采集器底层统计、原始 JSON）默认收纳在「高级设置」折叠区或详情抽屉中。
3. **单一明确主操作（One Primary CTA）**
   - 每个页面、弹窗、工具栏只保留 1 个高对比度主按钮（Primary），其余归类为次按钮（Secondary / Ghost）或收纳进「更多操作」菜单；危险操作（删除、批量覆盖、重置）采用弱触发 + 强确认，避免紧贴高频安全按钮。
4. **空间与层级严格正确（Strict Layering & Alignment）**
   - 建立全站统一的 Z-Index 阶梯与阴影/输入/表面 CSS Token，杜绝弹窗被顶栏/侧栏遮挡、Toast 挡住右上角按钮、按钮与文字重叠、横屏表格强行溢出。
5. **任务导向导航（Task-Oriented IA）**
   - 侧边栏按「概览监控 → 上游资源 → 对外访问与路由 → 系统维护」分组并显示清晰的小分组标题，让第一次打开面板的新手能按顺序完成「接上游 → 建分组/Key → 看监控」闭环。

---

## 二、全量审查问题清单（按模块归类）

### 1. 全局基础层：层级错位、CSS 变量缺失与通用组件缺陷（影响全站）

| 编号 | 位置 | 现状问题 | 影响 |
| :--- | :--- | :--- | :--- |
| **G-01** | `styles/layout.scss` (`z-index: 10000` / `3005`)<br>`styles/components.scss` (`$z-modal: 2000`)<br>`components/ui/Drawer.module.scss` (`$z-modal: 2000`)<br>`components/ui/Select.tsx` (`2010`) | **全站 Z-Index 严重倒挂**：顶部导航栏 `.main-header` 为 `10000`，侧边栏 `.sidebar` 为 `3005`，但所有 Modal 遮罩（`2000`）、Drawer 抽屉（`2000`）、Select 下拉菜单（`2010`）都在侧栏和顶栏**之下**！抽屉和较高弹窗顶部 50px 会被顶栏直接压住，左侧遮罩压不住侧栏。 | **P0 严重错位** |
| **G-02** | `styles/components.scss` (`.notification-container`) | **Toast 通知遮挡页面主按钮**：固定在 `top: calc(var(--header-height) + 12px); right: 24px;`，恰好盖住每个页面右上角的主操作按钮（如“新建分组”“创建 Key”“开始巡检”），且与顶栏下拉菜单同为 `z-index: 10050`。 | **P0 严重遮挡** |
| **G-03** | `styles/themes.scss` + 多处模块 SCSS | **大量未定义 CSS 变量导致背景透明/字体回退/阴影丢失**：<br>- `--input-bg`（`ClientAccessPage.module.scss:179,446,482`）：`<select>` 和卡片背景透明，暗色模式文字几乎不可读<br>- `--surface-primary`（`CodexReauthDialog.module.scss:63,91`）：弹窗内容区背景缺失<br>- `--info-bg` / `--info-border` / `--info-text`（`AuthFilesPage.module.scss:1113-1149`）：信息徽章失效<br>- `--color-text-muted`（`MonitoringCenterPage.module.scss:2066`）<br>- `--font-family-mono` / `--font-mono`（18 处引用未在 `:root` 定义）：等宽代码与密钥回退为普通字体<br>- `--shadow-sm` / `--shadow-md` 未定义，且 `themes.scss` 把 `--shadow`、`--shadow-lg` 覆写为 `none`，导致浮层/弹窗/悬浮操作栏无边界层次感 | **P0 视觉错位** |
| **G-04** | `ClientGroupsPage`, `ClientKeysPage`, `GroupResourceAssignmentsModal`, `AdaptiveRoutingPage`, `UsageAnalyticsPage`, `LogsPage`, `AccountActionCandidatesPage` | **分页按钮文案错误且全站不统一**：7 处列表分页复用了 `common.previous`（“上一步”）和 `common.next`（“下一步”），用户容易误以为是表单向导；而 `AuthFilesPage`、`AiProvidersPage`、`TenantUsagePage` 各自实现不同分页样式。 | **P1 交互不友好** |
| **G-05** | `components/ui/Modal.tsx` & `styles/components.scss` | **弹窗关闭动画过慢且略显违和**：关闭时以右上角关闭按钮为原点做 350ms `scale(0)` 坍缩动画；现代后台推荐简洁的 150~180ms 淡出微缩动画，响应更干脆。 | **P3 体验打磨** |

---

### 2. 顶部栏与侧边栏导航（`MainLayout.tsx` + `layout.scss`）

| 编号 | 位置 | 现状问题 | 优化方向 |
| :--- | :--- | :--- | :--- |
| **N-01** | `MainLayout.tsx` (navSections) | **侧边栏分组混乱且无分组标题**：多达 14+ 个菜单平铺，其中第 3 组硬塞了 8 个毫不相干的菜单（认证文件、OAuth 登录、配额管理、客户端分组、客户端 Key、租户管理、自适应调度、Codex 账号巡检），新人完全不知道先点哪个、彼此是什么关系。 | 重组为 4~5 个清晰任务分组并展示轻量分组标题（`概览与监控` / `上游账号与渠道` / `分发与权限` / `系统与维护`），折叠侧栏时隐藏标题仅留短分割线。 |
| **N-02** | `MainLayout.tsx` (sidebarIcons) | **图标重复**：`客户端分组` 与 `租户管理` 共用完全相同的 `IconModelCluster` 图标，侧栏折叠后无法区分。 | 为 `租户管理`（用户群组图标）、`客户端分组`（文件夹/资源池图标）分配各自专属图标；折叠态提供清晰的悬停 Tooltip。 |
| **N-03** | `MainLayout.tsx` (navbar-right) | **顶栏右侧 6 个纯图标按钮语义模糊且弹层风格割裂**：<br>- 「刷新全部」与页面内「刷新」重复且语义不清<br>- 「视觉效果（星星/仪表盘图标）」新手完全看不懂是什么功能<br>- 三个弹出菜单风格完全不同：语言是纯文字、主题是 `46px` 纯图标（没有“跟随系统/浅色/深色”文字）、视觉效果是图标+文字 | 精简顶栏：保留「刷新」+「外观与语言」整合菜单（或统一为带图标+文字的标准下拉项）+「退出登录（带文字或高辨识度按钮）」；把低频的「视觉效果/减少动画」和「GitHub 链接」收纳进外观设置或系统页，不再占顶栏黄金位置。 |
| **N-04** | `MainLayout.tsx` (app-breadcrumb) | **面包屑无层级路径**：进入二级子页（如 `/monitoring/account-actions`、`/model-prices`、`/auth-files/oauth-model-alias`）时，顶栏只显示当前页或回退到首项名称，用户不知道自己在哪一层、怎么返回。 | 补齐真实可点击面包屑（如 `请求监控 / 认证异常处理`、`AI 提供商 / 编辑 Claude`）。 |

---

### 3. 登录与初始化向导（`LoginPage.tsx` + `TenantLoginPage.tsx`）

| 编号 | 位置 | 现状问题 | 优化方向 |
| :--- | :--- | :--- | :--- |
| **L-01** | `LoginPage.tsx` | **初始化向导拆成 6 个过碎步骤**（管理员密钥 → CPA 连接 → CPA 密钥 → 请求监控 → 采集间隔 → 确认提交），且每步仅 1 个输入框，来回点 5 次下一步；同时“读取间隔（毫秒）”默认 `500` 对新手过于底层。 | 合并为清晰的 **3 步引导**：① 验证管理员身份 → ② 连接 CPA 服务（地址 + Key 同屏并支持一键「测试连接」）→ ③ 开启监控与确认（默认推荐配置，采集间隔折叠为“高级选项”）。 |
| **L-02** | `LoginPage.tsx` | **“管理员密钥”与“CPA Management Key”易混淆**：虽然有小字 hint，但缺乏可视化对比或获取指引（例如首次启动日志查看提示）。 | 用简短的信息卡片标明「在哪找这个密钥」和「用途区别」。 |
| **L-03** | `TenantLoginPage.tsx` | **租户登录页简陋且缺功能**：无密码显示/隐藏切换按钮、无深浅主题和语言切换、使用原生未美化 `<input type="checkbox">`、文案写死中文。 | 统一使用 `SelectionCheckbox`、补齐密码显隐切换与主题/语言工具栏，并接入 i18n。 |

---

### 4. 仪表盘（`DashboardPage.tsx` 及 5 个子卡片）

| 编号 | 位置 | 现状问题 | 优化方向 |
| :--- | :--- | :--- | :--- |
| **D-01** | `DashboardPage.module.scss` (`.bentoCard` / `.bentoArrow`) | **文字与按钮重叠 + 悬停无反馈**：快捷统计卡片里的 `管理 →` 使用 `position: absolute; bottom: 16px; right: 18px;`，当副标题（如 `Gemini: 2 / Codex: 3...`）换行时直接文字重叠；且 `:hover` 显式写死 `transform: none; box-shadow: none; opacity: 0.5;`，卡片看起来不可点击。 | 改为 Flex 布局（`margin-top: auto`）将箭头置于底部右侧独立一行，补齐 hover 高亮边框、轻微位移与箭头右移动画。 |
| **D-02** | `DashboardPage.module.scss` (`.statusValue`) | **连接状态文字颜色写死绿色**：`color: #10b981;` 导致即使处于“连接中”或“未连接/断开”，文字仍然显示健康绿。 | 按 `connected / connecting / disconnected` 绑定对应状态色。 |
| **D-03** | `DashboardPage.tsx` (clock) | **时钟显示秒数但每 60 秒才刷新一次**：页面显示 `17:51:16`，但秒数会卡住整整一分钟不动，让用户误以为页面卡死。 | 去掉秒数仅显示 `HH:mm`（简洁不干扰）或改为正常刷新；建议去除页面顶部冗余大时钟，释放首屏空间。 |
| **D-04** | `DashboardPage.tsx` + `VersionCard.tsx` + `CollectorStatusCard.tsx` | **信息重复且首屏堆砌过多运维内部术语**：<br>- `API Base` 与 `CPA Base` 连续两行重复展示<br>- 顶栏已有刷新，仪表盘 Header 又放一个刷新按钮<br>- 首页直接展示内部名词：`队列状态: usage`、`采集器模式: auto`、`死信数 (deadLetters)`、`已跳过`、`最近消费时间`<br>- **隐藏彩蛋反人类**：`VersionCard` 竟然需要**连点 7 次版本号**才能打开「请求日志开关」弹窗！普通用户永远找不到这个入口 | - 首页聚焦「系统健康概览 + 今日核心指标 + 流量趋势 + 异常告警 + 快速入口」<br>- 新增**新手引导卡片**（当未配置上游提供商/认证文件或未建客户端 Key 时，展示「1. 添加上游渠道 → 2. 创建客户端 Key → 3. 复制接口地址开始调用」3 步进度条，完成后可一键收起）<br>- 快捷入口修正跳转目标（`API 密钥` 跳 `/client-keys` 而非 `/config`）<br>- 将采集器底层明细移至“系统信息”或可展开详情，首页仅展示「正常 / 异常」人话状态<br>- 移除 7 连击彩蛋，将「请求日志开关」放回配置面板正常可见位置 |
| **D-05** | `DashboardPage.module.scss` (`.dataRow`) | **1280px 常见屏幕下 4 列网格过挤**：4 列 `minmax(260px/230px/260px/240px)` 总最小宽度达 `1026px`，在 1280px + 210px 侧栏下极易挤压溢出。 | 调整断点：`< 1440px` 自动切换 2×2 网格，确保每张卡片内容舒展不截断。 |
| **D-06** | `TrafficOverviewCard.tsx` | **暗色模式下 ECharts 图表提示框与网格线发白**：Tooltip 背景写死 `rgba(255,255,255,0.96)`、边框 `#dbe3ef`、坐标轴与网格线均为浅色硬编码，切换深色主题后刺眼难看。 | 读取 `resolvedTheme`，复用与 `UsageAnalyticsPage` 统一的浅/暗色 ECharts 主题 Token。 |

---

### 5. 配置面板（`ConfigPage.tsx` + `VisualConfigEditor.tsx` + `ManagerConfigPanel.tsx`）

| 编号 | 位置 | 现状问题 | 优化方向 |
| :--- | :--- | :--- | :--- |
| **C-01** | `ConfigPage.tsx` (`.floatingActionList`) | **保存按钮极度隐蔽（严重小白杀手）**：整页唯一的「保存」操作是悬浮在底部的 **40×40 纯图标圆钮（仅一个 `✓`）**，没有任何“保存”文字，旁边的重载也仅有一个 `↻` 图标！而且由于 `--shadow-lg: none`，悬浮胶囊与下方表单融为一体，新手改完配置根本找不到在哪保存。 | 改为高辨识度底部吸底操作栏（有修改时高亮弹出）：左侧显示「有未保存的更改」，右侧提供带清晰文字的 **`撤销/重新加载`** 次按钮 + **`预览并保存`** 主按钮（Primary 实心蓝），并恢复清晰投影与边框区分度。 |
| **C-02** | `ConfigPage.module.scss` (`.error`) | **错误状态徽章颜色写错**：`.error` 样式错误使用了 `--warning-text` / `--warning-bg`（黄色警告色），与“已修改未保存”颜色完全一致，用户看不出是报错了。 | 修正为 `--failure-badge-text` / `--failure-badge-bg` / `--failure-badge-border`（红色）。 |
| **C-03** | `ConfigPage.tsx` | **状态徽章上下重复**：顶部 `.pageMeta` 显示一次状态徽章，底部悬浮条又显示一次完全相同的状态徽章。 | 顶部仅保留 Tab 切换与简洁状态，未保存/保存中反馈集中在底部操作栏，避免重复噪音。 |
| **C-04** | `VisualConfigEditor.tsx` | **9 大配置分区全部平铺展开，小白难以抓重点**：基础设置与 TLS、Payload 规则、流式保活秒数等高阶参数同等权重展示，首屏滚动极长。 | 标注「常用基础配置」与「进阶配置」分组，侧边锚点增加一句话分组摘要，输入项增加默认值/推荐值提示与快速重置。 |

---

### 6. AI 提供商（`AiProvidersPage.tsx` + `ProviderToolbar` + `ProviderTable` + Drawers）

| 编号 | 位置 | 现状问题 | 优化方向 |
| :--- | :--- | :--- | :--- |
| **P-01** | `ProviderToolbar.tsx` & `ProviderTable.tsx` & `zh-CN.json` | **按钮文案与图标完全无法一眼理解**：<br>- 工具栏与行内出现 **`智商测试`** 按钮，图标是 `01` 二进制（`IconBinary`），在表格行内甚至是纯 `01` 图标！新手完全不知道它是“模型生成能力/回答质量对比测试”，甚至以为是玩笑或编码转换工具。<br>- 表格操作列并排 4 个纯图标小按钮（`01` / 铅笔 / 垃圾桶 / 眼睛），缺乏明确主次区分。 | - 将「智商测试」更名为 **`模型对比测试`**（或 **`对话质量测试`**），图标换为更直观的对话/实验图标（如 `IconFlask` / `IconSparkles` / `IconMessageSquare`）<br>- 行内操作保留高频项（`编辑`、`详情`），将 `模型测试`、`删除` 收纳到「更多 `⋯`」带文字菜单中，或采用清晰的文字按钮+图标提示 |
| **P-02** | `ProviderTable.tsx` (`PriorityControl`) | **行内优先级编辑无视觉暗示**：优先级数字直接显示为纯文本，没有任何编辑边框或铅笔图标，用户根本不知道可以直接点击修改。 | 悬停时显示虚线框 + 微型编辑图标，并附带清晰提示「数值越大越优先调度」。 |
| **P-03** | `ProviderTable.module.scss` | **表格在常规桌面宽屏与窄屏之间容易拥挤**：8 列布局包含 `ProviderStatusBar`，操作列塞 4 个按钮，1280px 下 URL 与标识列被严重截断。 | 精简操作列宽度（主按钮 + `⋯` 菜单），给名称/地址留足可读空间；空状态页直接给出主按钮「添加第一个 AI 提供商」。 |
| **P-04** | `ProviderEditDrawer/*` & `ProviderDetailDrawer/*` | **抽屉被顶栏压住 + 专业术语缺少小白解释**：抽屉 `z-index: 2000` 被 `10000` 顶栏遮挡头部（G-01）；表单内「请求伪装（Cloak）」「禁用冷却调度」「NVIDIA NIM 兼容」「强制服务档位」等高级开关与必填基础项（API Key / Base URL）混排。 | 修复抽屉层级至 `> 10000`；所有编辑抽屉统一拆分为「基础必填（名称/Key/地址/模型）」+ 折叠的「高级选项（优先级、限流、错误处理、伪装、兼容开关）」。 |

---

### 7. 客户端分组 & 客户端 Key（`ClientGroupsPage.tsx`, `ClientKeysPage.tsx`, `GroupResourceAssignmentsModal.tsx`）

| 编号 | 位置 | 现状问题 | 优化方向 |
| :--- | :--- | :--- | :--- |
| **CA-01** | `ClientAccessPage.module.scss` | **未定义变量 `--input-bg` 导致样式损坏**：3 处引用不存在的 `var(--input-bg)`，原生 `<select>` 与勾选卡片无背景色；且原生 `<select>` 与自定义 `<Input>` 高度/圆角/边框不一致。 | 统一替换为设计系统的 `Select` 组件与 `var(--app-input-bg)` / `SelectionCheckbox`。 |
| **CA-02** | `ClientGroupsPage.tsx` & `ClientKeysPage.tsx` | **表格细节粗糙且严重横向溢出**：<br>- `ClientKeysPage` 表格 `min-width: 1420px`，10 列里硬塞了 4 行请求额度 + 4 行 Token 额度 + 完整 Key + 4 个按钮，在 1440px 笔记本屏幕下必然出现横向滚动条。<br>- 两张表操作列表头为空 `<th />`；分组无描述时显示孤零零的 `-`。<br>- `ClientKeysPage` 编辑有效期时，`localDateTime()` 用 `toISOString().slice(0, 16)` 转成了 **UTC 时间** 而非本地时间（时区偏移 Bug！每次打开编辑保存都会偏移 8 小时）。<br>- 分页按钮显示“上一步 / 下一步”。 | - `ClientKeysPage` 表格精简为 6~7 个高可读列（名称与 Key 掩码+复制、状态、授权分组、速率/并发、额度摘要胶囊、有效期、操作），详细 5h/1d/7d 额度与重置操作收纳进展开行或「额度详情」抽屉<br>- 补齐「操作」表头；无描述时不渲染 `-`<br>- 修复 `datetime-local` 本地时区转换 Bug<br>- 统一替换为标准 `Pagination` 组件（上一页/下一页） |
| **CA-03** | `ClientKeysPage.tsx` (创建/编辑弹窗) | **弹窗一口气铺开 17+ 个输入框，新人直接懵掉**：并发、RPM、请求总额/5h/1d/7d、Token 总额/5h/1d/7d 全平铺，且“允许所有分组”与“允许未分组凭证”的关系没有图解或人话说明。 | 弹窗分三段式布局：**基础信息**（名称、过期时间、自定义 Key）→ **访问权限**（用单选卡片清晰选择：「全部资源」/「指定分组」/「包含未分组」）→ **额度与限流**（默认折叠“不限制”，开启后再展开配置 RPM/并发/窗口额度）。 |
| **CA-04** | `ClientGroupsPage.tsx` & `GroupResourceAssignmentsModal.tsx` | **资源分配弹窗过于复杂且存在误操作风险**：<br>- 顶部「批量分配凭证」与行内「分配资源」名称相近，新手分不清区别。<br>- 弹窗内堆叠 5 个区块 + 3 种互相互斥的勾选机制（全选全部/选订阅等级/选 AI 提供商/逐个勾选），卡片还展示原始 16 位十六进制 `authIndex`。<br>- 批量模式下保存会**覆盖**凭证原有全部所属分组，若未勾选分组会清空绑定，缺乏醒目风险提示。 | - 明确文案与主次：行内按钮改称「管理池内凭证」，顶部按钮改称「批量调整分组」并配说明。<br>- 弹窗采用「顶部筛选 + 清晰分栏（AI 提供商 / 认证文件 Tab 或两栏）+ 底部已选汇总条」结构，隐藏原始 `authIndex` 到 tooltip，批量覆盖前给出清晰影响摘要（“将为 X 个凭证设置为以下 Y 个分组”）。 |

---

### 8. 认证文件、OAuth 登录与配额管理（`AuthFilesPage`, `OAuthPage`, `QuotaPage`）

| 编号 | 位置 | 现状问题 | 优化方向 |
| :--- | :--- | :--- | :--- |
| **AF-01** | `AuthFilesPage.tsx` & `AuthFileCard.tsx` | **顶部筛选区过于臃肿 + 卡片操作全是无字纯图标**：<br>- 工具栏单行挤满 5 个大按钮（含危险红色的“删除全部”紧挨着“上传文件”！极易误点），下方又有一大排筛选框（搜索、每页数量纯数字输入框、排序、Codex 状态、Codex 套餐）+ 4 个大开关卡片。<br>- 每张文件卡片底部有 6~7 个纯图标按钮（集群图标、01 图标、下载、刷新、齿轮、垃圾桶、开关），新人根本分不清哪个是“看模型”、哪个是“改前缀/代理”、哪个是“模型测试”。<br>- 选中后底部浮动批量栏塞满 12 个按钮，小屏极易换行拥挤。 | - 将危险操作“删除全部/删除筛选结果”收入「更多操作 ⋯」下拉菜单，远离「上传/粘贴」主按钮；Codex 专属筛选仅在筛选类型为 `all` 或 `codex` 时展示；「每页数量」改为标准下拉而非手打数字框。<br>- 卡片底部保留 2~3 个高频带文字/高辨识操作（`模型`、`设置`、开关），其余低频操作（测试、下载、重登、删除）收入卡片右上或右下「`⋯` 更多」菜单。<br>- 底部批量栏拆分为「选择范围」+「核心批量动作（启用/停用/更多/删除）」，保持单行清爽。 |
| **AF-02** | `AuthFilesPage.module.scss` | 使用了未定义的 `--info-bg` / `--info-border` / `--info-text`，导致冷却/提示信息标签样式失效。 | 补充全局 `--info-*` Token 定义并统一浅/暗色配色。 |
| **AF-03** | `OAuthPage.tsx` | **OAuth 授权流程缺乏步骤编号感**：点击登录后突然在卡片内展开长 URL + 回调 URL 输入框，新手不知道“什么时候需要填回调地址”（本地访问自动回调 vs 远程部署手动复制回调）。 | 用清晰的 1-2-3 步骤条引导：① 点击打开授权页 → ② 登录账号 → ③ 若浏览器跳转 `localhost` 失败，折叠/展开“远程部署手动粘贴回调链接”。 |
| **AF-04** | `QuotaPage.tsx` | 5 个提供商区块（Codex / Claude / Antigravity / Kimi / xAI）全部纵向堆叠，即使某提供商没有任何凭证或数据也要占满页面高度。 | 当某个提供商无凭证时自动折叠或沉底显示，顶部增加提供商快速锚点/Tab 切换，零空白滚动。 |

---

### 9. 请求监控、用量分析、模型价格与巡检（`features/monitoring/*` & `features/usage-analytics/*`）

| 编号 | 位置 | 现状问题 | 优化方向 |
| :--- | :--- | :--- | :--- |
| **M-01** | `MonitoringActionBar.tsx` | **主按钮语义反置**：顶栏把低频的「导出数据」「导入数据」做成了**两个实心蓝色主按钮（Primary）**，而真正高频的导航/筛选操作是弱按钮！视觉重心严重跑偏。 | 「导出/导入」改为次级按钮或收进「数据管理」下拉菜单，顶栏聚焦实时状态与核心子页面入口（模型价格、认证异常、运行日志）。 |
| **M-02** | `MonitoringFiltersPanel.tsx` | **筛选栏一次性铺开 2 整行 12+ 个控件**（6 个时间分段 + 搜索框 + 自动刷新 + 刷新 + 清空 + 6 个下拉框），在小屏/1280px 上占据半个屏幕高度，挤压真正的数据表。 | 保留 1 行核心条（时间范围 + 搜索 + 仅看失败 + 刷新 + 「筛选 (N)」展开钮），6 个维度下拉按需展开或以轻量筛选胶囊呈现。 |
| **M-03** | `UsageAnalyticsPage.tsx` | 同样存在多行筛选拥挤、分页用“上一步/下一步”、技术词较多（如 `当前桶: hour`、`异常桶`）的问题。 | 将 `当前桶: hour` 改为人性化的「按小时统计」，统一分页组件，优化空状态引导。 |
| **M-04** | `ModelPricesPage.tsx` | 表格操作列混用自定义原生 `<select>`（暗色模式下样式突兀）与页面内行内编辑器（无表单校验提示），删除模型价格无二次确认直接删除。 | 改用统一 `Select` 组件与标准编辑弹窗/抽屉，删除操作接入 `ConfirmationModal`。 |
| **M-05** | `CodexInspectionPage.tsx` | 大量样式引用未定义变量 `--font-family-mono`、`--shadow-sm`、`--shadow-md`，且页面上方配置概览区 + 6 张统计卡 + 两排筛选胶囊，首屏信息密度过高。 | 补齐 CSS Token，合并「处理状态」与「建议动作」筛选为单一清晰分段器，突出「需处理项」与一键执行引导。 |

---

### 10. 自适应调度（`AdaptiveRoutingPage.tsx`）

| 编号 | 位置 | 现状问题 | 优化方向 |
| :--- | :--- | :--- | :--- |
| **AR-01** | `AdaptiveRoutingPage.tsx` & `.module.scss` | **纯工程参数墙，新手完全看不懂**：<br>- 12 个算法参数（`加权 Top-K`、`EWMA 系数`、`TTFT 目标`、4 个权重、`粘性账号性能逃逸` 及 4 个逃逸阈值）平铺在 4 列网格中，**没有任何通俗说明**。<br>- `.toggle` 开关硬插在数字输入框网格中间，纵向基线严重错位。<br>- 缺少平板断点（769~1100px 下 4 列严重挤压）。<br>- 下方实时评分表写死 `auth_index`、`TTFT` 原生表头，筛选框输入后按回车无效，必须点叫「刷新」的按钮才能筛选。 | - 顶部改为醒目的**模式卡片**（开/关自适应调度 + 一句话解释“开启后会自动优先把请求发给更快、更稳、更空闲的账号”），并提供 **预设模板**（如「均衡推荐 / 速度优先 / 稳定优先 / 自定义」）。<br>- 将 12 个参数按逻辑分为 3 组卡片（① 调度权重、② 响应平滑参数、③ 故障自动切换/粘性逃逸），独立开关行不再混入数字网格，每项配一句人话解释与合理范围。<br>- 实时评分表支持回车筛选 + 明确「筛选」按钮，隐藏原始 `auth_id` 到副文案/Tooltip，分页统一为“上一页/下一页”。 |

---

### 11. 租户管理（管理员端）与租户自服务面板（`TenantManagementPage.tsx` + `features/tenant/*`）

| 编号 | 位置 | 现状问题 | 优化方向 |
| :--- | :--- | :--- | :--- |
| **T-01** | `TenantManagementPage.tsx` | - **硬编码全中文**，完全未接入 i18n。<br>- 复用了 `ClientAccessPage.module.scss` 的 `.groupsTable`（为 5 列设计的 `nth-child(4) { width: 42% }` 错位套用到了 4 列操作栏），且提供商查看弹窗里用 `min-width: 1420px` 表格塞进 `1080px` 弹窗必出滚动条。<br>- 创建租户后只展示密码，**没有展示租户登录地址**和「一键复制登录信息（地址+密码）」，管理员还要自己拼链接发给用户。 | - 全面接入 i18n（至少补齐 `zh-CN` / `en` 等现有 locale）。<br>- 独立规整表格列宽与表头（补齐“操作”列标题），修复弹窗内表格溢出。<br>- 密码展示弹窗提供「租户登录入口链接 + 一键复制全部登录信息」按钮。 |
| **T-02** | `features/tenant/TenantDashboardPage.tsx` & `TenantMonitoringPage.tsx` | **直接把原始 API JSON 甩给终端用户看！**<br>- `TenantDashboardPage` 渲染 `<pre>{JSON.stringify({ timeline, model_share }, null, 2)}</pre>`，指标卡标签直接显示原始下划线字段名（`total requests` / `input tokens`）。<br>- `TenantMonitoringPage` 同样渲染 `<pre>{JSON.stringify(data, null, 2)}</pre>`。 | **彻底移除原始 JSON 裸渲染**：用简洁的可视化指标卡（中文/多语言可读名称）+ 轻量柱状/趋势图 + 模型分布进度条替换，让租户打开就像正规 SaaS 用户后台。 |
| **T-03** | `features/tenant/TenantLayout.tsx` & `.module.scss` | **移动端无法退出登录！** `@include mobile` 中 `.account { display: none; }` 直接把退出登录按钮隐藏掉了；且租户布局缺少主题切换和图标。 | 为租户侧栏补齐导航图标与顶部状态条，在移动端保留「退出登录」入口与品牌标识。 |

---

### 12. 日志、插件与系统信息（`LogsPage`, `PluginsPage`, `SystemPage`）

| 编号 | 位置 | 现状问题 | 优化方向 |
| :--- | :--- | :--- | :--- |
| **O-01** | `LogsPage.tsx` | 下载单条请求日志需要**长按日志行**（`startLongPress`），桌面端用户完全不可能发现这个交互！且分页同样用了“上一步/下一步”。 | 在悬停日志行时于行尾显示直观的「复制」「下载请求详情」微按钮；统一分页文案。 |
| **O-02** | `SystemPage.tsx` | “可用模型”列表直接堆叠所有模型胶囊，模型数量上百时页面极长且无法搜索/一键复制模型 ID（新手接客户端最常做的是复制模型名！）。 | 为模型列表增加搜索框 + 点击模型胶囊一键复制模型名称并提示「已复制」。 |
| **O-03** | `PluginsPage.tsx` | 列表卡片中引用了未定义的 `--shadow-sm`；操作区信息密度较高，新手不清楚插件「已注册 / 已配置 / 已启用」三者区别。 | 合并为单一清晰状态徽章（如「运行中」「待配置」「已停用」），hover 详情说明原因。 |

---

## 三、分阶段实施路线图

为保证每次迭代可独立验证、零回归且不影响现有业务功能与单测，建议分 **4 个阶段** 推进：

### Phase 1：基础设施与 P0 错位修复（预计 1~2 天，收益最高）
**目标**：彻底解决全站层级遮挡、CSS Token 失效、Toast 挡按钮、分页文案错误等硬伤。
1. **统一 Z-Index 体系**（`styles/variables.scss`, `styles/layout.scss`, `styles/components.scss`, `Drawer.module.scss`, `Select.tsx`, `DropdownMenu.module.scss`）：
   - 确立清晰阶梯：
     - 页面粘性元素：`10 ~ 50`
     - 侧边栏 `.sidebar`：`100`（移动端抽屉 `1050`）
     - 顶部栏 `.main-header`：`200`（顶栏弹层 `300`）
     - 底部悬浮操作栏：`500`
     - Modal / Drawer 遮罩与本体：`2000`
     - Modal/Drawer 内浮层（Select / Dropdown / Popover / Tooltip）：`2100`
     - ConfirmationModal：`2200`
     - Toast 通知容器：移至 **顶部居中** 或 **右下角（避开悬浮栏）**，层级 `3000`，彻底不再遮挡页面右上角按钮。
2. **补齐全局 CSS Token**（`styles/themes.scss`）：
   - 补定义 `--input-bg`（映射到 `--app-input-bg`）、`--surface-primary`、`--info-bg/border/text`、`--color-text-muted`、`--font-mono` / `--font-family-mono`、`--shadow-sm/md/lg`（给浅/暗色浮层恢复克制柔和的现代投影，如 `0 8px 24px rgba(15, 23, 42, 0.08)`）。
3. **新增统一共享 `<Pagination />` 组件**（`components/ui/Pagination.tsx`）：
   - 统一使用 `common.page_prev`（“上一页”）和 `common.page_next`（“下一页”），替换全站 7 处误用 `common.previous/next` 的列表分页。
4. **修复明确的交互/显示 Bug**：
   - `DashboardPage` 连接状态色绑定 + `.bentoCard` 箭头不重叠 + hover 动效 + 时钟去掉卡顿秒数
   - `TrafficOverviewCard` ECharts 暗色主题适配
   - `ConfigPage` `.error` 状态红底红字修复
   - `ClientKeysPage` `datetime-local` 本地时区转换修复
   - `TenantLayout` 移动端退出登录按钮补齐

---

### Phase 2：导航重组与“小白一眼看懂”核心交互改造（预计 2~3 天）
**目标**：让第一次使用 CPAMP 的用户，无需看文档也能顺畅完成「登录 → 配渠道 → 建分组/Key → 保存配置」。
1. **侧边栏与顶栏重构**（`MainLayout.tsx` + `layout.scss`）：
   - 侧边栏按任务分成 4 组并展示小标题：
     - **总览与监控**：仪表盘、请求监控、用量分析
     - **上游资源**：AI 提供商、认证文件、OAuth 登录、配额管理、Codex 账号巡检
     - **分发与路由**：客户端分组、客户端 Key、自适应调度、租户管理
     - **系统管理**：配置面板、插件管理、日志查看、系统信息
   - 为「租户管理」「客户端分组」区分专属图标。
   - 顶栏右侧统一弹出菜单视觉风格（全部带图标 + 文字），精简冗余图标，面包屑支持二级路径返回。
2. **配置面板保存栏重构**（`ConfigPage.tsx` + `ConfigPage.module.scss`）：
   - 底部悬浮栏升级为带明确文字标签的「**重置**」+「**保存配置**」按钮，未修改时弱化/收起，有修改时清晰高亮；移除底部重复的状态徽章；将 7 连击彩蛋的“请求日志开关”迁入配置面板正常可见位置。
3. **登录与初始化向导简化**（`LoginPage.tsx` + `TenantLoginPage.tsx`）：
   - 6 步合并为 3 步，默认折叠采集间隔等高阶项；统一租户登录页组件与 i18n。
4. **仪表盘小白化升级**（`DashboardPage.tsx` + `VersionCard.tsx` + `CollectorStatusCard.tsx`）：
   - 新增可收起的「3 步快速开始」引导卡（按当前是否已配置渠道/Key 自动打勾）。
   - 修正快捷卡片跳转（API Key → `/client-keys`）；将底层队列/死信统计收纳至可展开明细或系统页，首页只留人类一眼看懂的健康状态。
   - 优化 `.dataRow` 响应式断点（`< 1440px` 改为 2 列）。

---

### Phase 3：高频业务页面精简与减负（预计 3~4 天）
**目标**：消除密集表单墙、纯图标谜语按钮和横向溢出，实现渐进式披露。
1. **AI 提供商**（`AiProvidersPage`, `ProviderToolbar`, `ProviderTable`, `ProviderEditDrawer/*`）：
   - 「智商测试」更名为「模型对比测试」并更换语义化图标。
   - 行内操作精简为主按钮 + `⋯` 带文字菜单；优先级数字增加悬停可编辑提示。
   - 编辑抽屉区分「基础必填」与折叠的「高级设置」。
2. **客户端分组 & 客户端 Key**（`ClientGroupsPage`, `ClientKeysPage`, `GroupResourceAssignmentsModal`）：
   - `ClientKeysPage` 表格精简列宽，消除 1440px 屏幕横向滚动条；4 周期额度收纳进详情抽屉/展开区。
   - 创建/编辑 Key 弹窗改为三段式（基础 / 权限单选卡 / 可选限流折叠区），补充“允许未分组”通俗说明。
   - `GroupResourceAssignmentsModal` 替换原生 `<select>` 与 checkbox，隐藏原始 `authIndex` 到 tooltip，批量覆盖前展示清晰变更摘要。
3. **认证文件 & OAuth & 配额**（`AuthFilesPage`, `AuthFileCard`, `OAuthPage`, `QuotaPage`）：
   - 危险的「删除全部」移入「更多 ⋯」菜单；按需显示 Codex 专属筛选；卡片操作改为高辨识主按钮 + `⋯` 菜单。
   - `OAuthPage` 增加 1-2-3 步骤提示与远程回调折叠区。
   - `QuotaPage` 自动折叠空提供商区块，顶部提供快速切换锚点。
4. **自适应调度**（`AdaptiveRoutingPage`）：
   - 顶部增加模式开关卡 + 一键推荐预设（均衡/速度/稳定/自定义）。
   - 12 个参数按功能拆成 3 个卡片分组，每项增加通俗副标题说明，修复开关对齐与平板断点，实时评分表支持回车筛选。

---

### Phase 4：监控分析、租户面板与细节收尾（预计 2~3 天）
**目标**：消除租户页裸 JSON、统一监控筛选体验、补齐所有细节与多语言一致性。
1. **租户管理 & 租户自服务面板**（`TenantManagementPage.tsx` + `features/tenant/*`）：
   - 全面接入 i18n（补齐 `zh-CN.json` / `en.json` 等）。
   - 管理员创建/重置密码弹窗增加「租户登录链接 + 一键复制全部信息」。
   - **重构 `TenantDashboardPage` & `TenantMonitoringPage`**：移除 `<pre>{JSON.stringify(...)}</pre>`，替换为中文/多语言指标卡 + 轻量可视化趋势与模型占比条。
2. **请求监控 & 用量分析 & 模型价格 & 巡检**：
   - `MonitoringActionBar` 调整按钮主次权重（导出/导入降为次级按钮）。
   - `MonitoringFiltersPanel` 收起次级下拉到可展开筛选条，释放首屏表格空间。
   - `ModelPricesPage` 统一 `Select` 组件与删除二次确认。
   - `CodexInspectionPage` 合并双排筛选胶囊、优化视觉层级。
3. **日志与系统信息**：
   - `LogsPage` 日志行悬停显示明确「复制 / 下载请求详情」按钮，取代隐蔽长按交互。
   - `SystemPage` 模型列表增加搜索与点击模型名一键复制。

---

## 四、关键涉及文件清单

| 模块 | 核心文件路径（位于 `extensions/cpa-manager-plus/apps/web/src/` 下） |
| :--- | :--- |
| 全局样式与 Token | `styles/variables.scss`, `styles/themes.scss`, `styles/components.scss`, `styles/layout.scss` |
| 通用 UI 组件 | `components/ui/Modal.tsx`, `components/ui/Drawer.module.scss`, `components/ui/Select.tsx`, `components/ui/Pagination.tsx`（新增）, `components/common/NotificationContainer.tsx` |
| 壳层与导航 | `components/layout/MainLayout.tsx`, `features/tenant/TenantLayout.tsx`, `features/tenant/TenantLayout.module.scss` |
| 登录与仪表盘 | `features/login/LoginPage.tsx`, `features/tenant/TenantLoginPage.tsx`, `features/dashboard/DashboardPage.tsx`, `features/dashboard/DashboardPage.module.scss`, `features/dashboard/components/*` |
| 配置与提供商 | `features/config/ConfigPage.tsx`, `features/config/ConfigPage.module.scss`, `components/config/VisualConfigEditor.tsx`, `features/aiProviders/AiProvidersPage.tsx`, `components/providers/ProviderToolbar/*`, `components/providers/ProviderTable/*`, `components/providers/ProviderEditDrawer/*` |
| 认证、OAuth 与配额 | `features/authFiles/AuthFilesPage.tsx`, `features/authFiles/AuthFilesPage.module.scss`, `features/authFiles/components/AuthFileCard.tsx`, `features/oauth/OAuthPage.tsx`, `features/oauth/CodexReauthDialog.module.scss`, `features/quota/QuotaPage.tsx` |
| 客户端访问与调度 | `features/clientAccess/ClientGroupsPage.tsx`, `features/clientAccess/ClientKeysPage.tsx`, `features/clientAccess/GroupResourceAssignmentsModal.tsx`, `features/clientAccess/ClientAccessPage.module.scss`, `features/adaptiveRouting/AdaptiveRoutingPage.tsx`, `features/adaptiveRouting/AdaptiveRoutingPage.module.scss` |
| 监控、巡检与价格 | `features/monitoring/MonitoringCenterPage.tsx`, `features/monitoring/components/MonitoringActionBar.tsx`, `features/monitoring/components/MonitoringFiltersPanel.tsx`, `features/monitoring/ModelPricesPage.tsx`, `features/monitoring/CodexInspectionPage.tsx`, `features/usage-analytics/UsageAnalyticsPage.tsx` |
| 租户、日志与系统 | `pages/TenantManagementPage.tsx`, `features/tenant/TenantDashboardPage.tsx`, `features/tenant/TenantMonitoringPage.tsx`, `features/logs/LogsPage.tsx`, `features/system/SystemPage.tsx` |
| 多语言文案 | `i18n/locales/zh-CN.json`, `i18n/locales/en.json`, `i18n/locales/zh-TW.json`, `i18n/locales/ru.json` |

---

## 五、验收标准与验证方式

每完成一个 Phase 需全部通过以下检查：

1. **视觉与布局走查（浅色 + 暗色主题 × 3 种分辨率：`1440×900`、`1280×800`、`390×844` 移动端）**：
   - 打开任意 Modal / Drawer / Select 时，均完整浮于侧栏与顶栏之上，无任何裁切或遮挡。
   - 触发成功/失败 Toast 通知时，不遮挡页面右上角主按钮与下拉菜单。
   - 所有主列表页在 `1440px` 与 `1280px` 下无非预期横向滚动条，无文字重叠或未定义 CSS 变量导致的透明背景。
2. **小白可用性自检（5 秒理解测试）**：
   - 每个页面所有主按钮与高频操作按钮看一眼即懂，无未解释黑话或纯神秘图标。
   - 修改配置、创建 Key、分配分组、开启自适应调度均有明确主操作按钮与人话提示。
   - 全站分页统一为“上一页 / 下一页”，危险操作均有二次确认。
3. **自动化构建与测试**：
   - 在 `extensions/cpa-manager-plus/` 下执行前端测试、架构边界测试及生产构建（`npm test`、`npm run build`），确保零报错与零类型错误。
   - 使用无头浏览器（Playwright）对关键页面截屏回归对比，确认无新增错位。
