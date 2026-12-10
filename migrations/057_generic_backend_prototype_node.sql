-- 057 通用后端交付 LOOP：在「方案设计」与「开发实现」之间插入「交互原型」节点。
-- LOOP 中间产物增加「在线可看、可交互」的原型：prototype 节点产出可交互的静态
-- 单页 `prototype/index.html`（text/html，required 产物契约），并随附可选截图
-- 契约 `prototype/screenshot.png`；运行产物栏对 text/html 原生提供沙箱 iframe 交互
-- 预览（不依赖运行存活期）。同时给本 LOOP 打开 browserVerification：无人 LOOP 运行
-- 只有在该标记开启时才注入共享 Chromium 浏览器（mcp__agentflow-browser__*），
-- 原型节点靠它打开/截图/共享原型（见 implementation.md 的实现期修正与证据）。
--
-- 参照 033/044 的守卫式手写迁移：仅当模板仍为「未编辑」原状时生效——
-- Workflow.nodes / Workflow.edges 与出厂原图逐元素一致（含顺序），且尚不存在
-- prototype 角色（幂等）。人工编辑过节点/边（哪怕只动了一个坐标）或已跑过本迁移
-- 的模板一律跳过；重复执行受「缺 prototype 角色」与「nodes 已非原图」双重拦截，
-- 无副作用。新装环境由 seed（001_public_catalog.sql 的 INSERT IGNORE）直接写入
-- 改造后 payload，本迁移对种子行同样 by-构造失效（nodes 已含 prototype）。
SET NAMES utf8mb4;

-- 改造前的出厂节点/边（__template__ 会被替换为 generic-backend-delivery）。
SET @lf_057_nodes = '[{"id": "clarify", "name": "需求定型", "type": "agent", "agentId": "__template__-clarify", "maxAttempts": 2, "position": {"x": 100, "y": 150}, "artifactOutputs": [{"name": "clarify", "path": "requirement.md", "mediaType": "text/markdown", "required": true}]}, {"id": "design", "name": "方案设计", "type": "agent", "agentId": "__template__-design", "maxAttempts": 2, "position": {"x": 345, "y": 150}, "artifactOutputs": [{"name": "design", "path": "design.md", "mediaType": "text/markdown", "required": true}]}, {"id": "implement", "name": "开发实现", "type": "agent", "agentId": "__template__-implement", "maxAttempts": 2, "position": {"x": 590, "y": 150}, "artifactOutputs": [{"name": "implement", "path": "implementation.md", "mediaType": "text/markdown", "required": true}]}, {"id": "review", "name": "独立评审", "type": "agent", "agentId": "__template__-review", "maxAttempts": 2, "position": {"x": 835, "y": 150}, "artifactOutputs": [{"name": "review", "path": "review.md", "mediaType": "text/markdown", "required": true}]}, {"id": "test", "name": "测试验证", "type": "agent", "agentId": "__template__-test", "maxAttempts": 2, "position": {"x": 1080, "y": 150}, "artifactOutputs": [{"name": "test", "path": "test-report.md", "mediaType": "text/markdown", "required": true}]}, {"id": "accept", "name": "人工验收", "type": "approval", "maxAttempts": 1, "rejectTo": "implement", "position": {"x": 1325, "y": 150}}, {"id": "deliver", "name": "交付汇总", "type": "agent", "agentId": "__template__-deliver", "maxAttempts": 2, "position": {"x": 1815, "y": 150}, "artifactOutputs": [{"name": "deliver", "path": "delivery.md", "mediaType": "text/markdown", "required": true}]}, {"id": "mr", "name": "发起 MR", "type": "agent", "agentId": "__template__-mr", "maxAttempts": 2, "position": {"x": 1570, "y": 150}, "artifactOutputs": [{"name": "mr-body", "path": "mr-body.md", "mediaType": "text/markdown", "required": true}]}]';
SET @lf_057_edges = '[{"id": "e-0", "source": "clarify", "target": "design", "when": "success"}, {"id": "e-1", "source": "design", "target": "implement", "when": "success"}, {"id": "e-2", "source": "implement", "target": "review", "when": "success"}, {"id": "e-3", "source": "review", "target": "test", "when": "success"}, {"id": "e-4", "source": "test", "target": "accept", "when": "success"}, {"id": "e-5", "source": "accept", "target": "mr", "when": "success"}, {"id": "e-6", "source": "mr", "target": "deliver", "when": "success"}]';

START TRANSACTION;
UPDATE generic_templates
SET payload = JSON_ARRAY_APPEND(
    JSON_SET(
      JSON_ARRAY_INSERT(payload,
        '$.Workflow.nodes[2]',
        CAST('{"id": "prototype", "name": "交互原型", "type": "agent", "agentId": "generic-backend-delivery-prototype", "maxAttempts": 2, "position": {"x": 467, "y": 150}, "artifactOutputs": [{"name": "prototype", "path": "prototype/index.html", "mediaType": "text/html", "required": true}, {"name": "prototype-screenshot", "path": "prototype/screenshot.png", "mediaType": "image/png", "required": false}]}' AS JSON)),
      '$.Workflow.edges[1].target', 'prototype',
      '$.Workflow.updatedAt', '2026-12-10T00:00:00Z',
      '$.Workflow.revision', 2,
      '$.Workflow.browserVerification', true),
    '$.Workflow.edges', CAST('{"id": "e-7", "source": "prototype", "target": "implement", "when": "success"}' AS JSON),
    '$.Agents', CAST('{"version": 1, "updatedAt": "2026-12-10T00:00:00Z", "id": "generic-backend-delivery-prototype", "name": "交互原型", "executorId": "codebuddy", "rules": ["public-engineering"], "skills": [], "mcpServers": [], "prompt": "工作领域：后端服务、数据与 API。把 design.md 约定的交互模型落成可交互的静态 HTML 原型，供产品/评审在线查看与操作。不实现业务逻辑。\\n\\n完成本节点约定的工作并交付产物。\\n\\n### 原型产物规范\\n\\n1. 产出单一自包含静态页面 `prototype/index.html`（位于运行工作区根目录，与 requirement.md、design.md 同级；PHP/后端不可用）：\\n   - 纯静态 HTML/CSS/JS 单文件，CSS/JS/位图内联，优先自包含单文件，避免依赖目录内兄弟资源；\\n   - 数据全部使用 mock，禁止调用任何真实后端接口、禁止出现真实凭据/令牌/内部地址；\\n   - 文件体积控制在 1 MiB 以内（运行产物单文件上限；产物栏页内预览上限 5 MiB）。\\n2. 原型必须是可交互的，不是静态截图：点击、跳转、输入、状态切换至少各覆盖 design.md 中的一条关键交互路径。\\n3. 必须用运行共享浏览器（mcp__agentflow-browser__*）打开原型并逐项核实关键交互：\\n   - 打开 `file://<工作区>/prototype/index.html`（必要时可启动本地静态服务后用 http://localhost:端口 打开）并执行关键交互；\\n   - 截图核验，截图保存到工作区 `prototype/screenshot.png` 并同时可留档在 `.agentflow/browser/`；\\n   - 若浏览器不可用或无法打开，必须在节点结论中如实说明核实方式与限制，不得以「已写好」代替核实。\\n4. 可在节点输出中给出运行期浏览器地址（file:// 或 http://localhost:端口/…），产品可在运行面板同一浏览器中实时查看和操作。\\n5. 发布/留档：\\n   - 以本节点产物契约（`prototype/index.html`，text/html）交付；运行产物栏会自动提供沙箱交互预览（交互预览/源码、桌面/平板/手机视口），不依赖运行存活期；\\n   - 若当前运行工具面中存在 workbench_publish_artifact（无人 run 默认没有，不强制），再用其发布 HTML；没有则跳过。\\n6. 原型为流程产物：不进入任何仓库源码提交；不改后端源码、不提交到 git。提交 gate 终态前必须确保产物契约校验通过。\\n\\n### 输入\\n\\n- 任务需求：{{input}}\\n- 仓库上下文：{{repository}}\\n- 上游设计：读取 .agentflow/inputs/ 下挂载的 design.md（如有缺读则直接读工作区 design.md）"}' AS JSON)),
  updated_at = UTC_TIMESTAMP()
WHERE id = 'generic-backend-delivery'
  AND JSON_EXTRACT(payload, '$.Workflow.nodes') = CAST(REPLACE(@lf_057_nodes, '__template__', id) AS JSON)
  AND JSON_EXTRACT(payload, '$.Workflow.edges') = CAST(REPLACE(@lf_057_edges, '__template__', id) AS JSON)
  AND JSON_SEARCH(payload, 'one', 'generic-backend-delivery-prototype', NULL, '$.Agents[*].id') IS NULL;
COMMIT;
