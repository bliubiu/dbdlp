# CHANGELOG

> 版本规范：CalVer `YYYY.MMDD.MICRO`（年.月日.迭代号）
> 说明：2026.11.14 起进入**代码实施**阶段，此前条目为文档体系迭代记录。

## [ 2026.12.25.2 ] - 0.8.17

### 📚 Docs 文档更新

- 【规则物料】修正 `configs/rules.yaml` 头部过时注释：移除对已废弃配置键 `[engine].rules_file` 的引用，改为说明该文件仅作规则导入/导出物料载体，运行期规则以数据库 `rule_definition` 表为唯一真源，需经控制台「规则管理 → 导入物料」合并生效。关联 Issue：#IL66BQ。

## [ 2026.12.24.6 ] - 0.8.16

### 📈 Improvements 性能/体验优化

- 【扫描任务列表·操作栏】展开「操作」列的全部入口并对齐为同一组图标按钮：「查看任务详情」「查看该任务台账」「删除任务」并排展示（不再折叠在更多下拉菜单中），三枚图标均带中文悬停提示（详情/台账/删除说明）；运行中/待执行任务的删除按钮保持禁用并提示原因。

## [ 2026.12.24.5 ] - 0.8.15

### 🐛 Bug Fixes 问题修复

- 【报告预览与下载不一致】报告预览页此前由前端按实时台账/汇总二次拼装，指标口径与章节内容均与服务端生成的 HTML 报告不同。新增 `GET /api/v1/reports/{id}/preview` 返回 HTML 报告原文（与下载文件同源、不记下载审计）；预览页改为 iframe 直接渲染报告原文，打印调用报告内容区打印；非 HTML 报告提示下载查看。
- 【结果台账·掩码样例列】掩码样例列直接输出全部样例串导致列过宽、撑破表格：样例文本改为 `max-w-[220px]` 截断省略显示，悬停 title 展示完整掩码样例，复制按钮仍复制完整样例。

### 📚 Docs 文档更新

- docs/02 §13.2、docs/03 端点清单、docs/04 端点表补充 `reports/{id}/preview` 预览端点。

## [ 2026.12.24.4 ] - 0.8.14

### 🐛 Bug Fixes 问题修复

- 【扫描任务列表】行操作存在重复的「打开任务详情」入口：移除下拉菜单中与行内详情图标重复的「查看任务详情」项，保留下拉菜单的「查看该任务台账」与「删除任务」。
- 【规则管理】规则详情面板覆盖表格列：左右栅格左列未设 `min-w-0` 且规则表格缺少横向滚动容器，表格内容撑宽后溢出覆盖右侧「规则详情」面板。左/右栅格列补充 `min-w-0`，规则表格外层增加 `overflow-x-auto`，窄屏时表格在自身容器内横向滚动，不再与详情面板重叠。

## [ 2026.12.24.3 ] - 0.8.13

### 🐛 Bug Fixes 问题修复

- 【结果台账·排序】台账列点击排序无效：① 后端 `ListFindings` 完全忽略 `sort`/`order` 参数，固定 `ORDER BY risk_level, schema_name, table_name`；② 前端点击表头只切换箭头状态、未重新请求列表。已实现服务端白名单排序（`instanceId/schemaName/tableName/columnName/dataType/hitRatio/sampleHit/confidence/riskLevel/reviewStatus/updatedAt`，非法值回落默认序，实例列按可读实例名排序；风险等级/置信度/复核状态按权重而非字符串序），前端排序后重新拉取当前筛选结果。
- 【复核流程·复核状态】复核闭环此前为半成品：① `GET /api/v1/reviews` 直接返回领域实体（PascalCase 字段），前端按 camelCase 取值全部为空；② 提交复核后前端未刷新字段台账，复核状态仍显示旧值；③ 详情复核「忽略」结论被后端拒绝（后端只接受 confirmed/false_positive/pending），与文档三结论（确认敏感/误报/待确认）不一致；④ 台账复核状态列缺少规格要求的「行内下拉快捷改判」；⑤ 待复核筛选只匹配 `pending`，漏掉历史 `pending_review`；⑥ 提交复核响应返回空 id。已逐项修复：新增 camelCase 复核记录视图；提交后同步刷新字段详情与复核记录；结论统一为确认敏感/误报/待确认；台账复核状态列可行内下拉快捷改判并即时刷新；待复核筛选兼容两种历史状态；提交前生成复核记录 ID；详情页展示复核状态徽章。

### 📚 Docs 文档更新

- docs/02 §13.2 补充 findings 排序白名单与 reviews 返回字段说明；docs/04 §4.3 复核状态列补充快捷改判说明。

## [ 2026.12.24.2 ] - 0.8.12

### 🐛 Bug Fixes 问题修复

- 【误判治理·入账命中率下限】真实敏感列的取值格式一致，命中率应接近 100%；扫描新增字段级入账门槛（`minFindingHitRatio = 0.95`）：字段聚合后命中率低于 95% 的零星命中视为列内噪声，仅记 DEBUG 日志、不再进入敏感字段台账与报告（`internal/application/scan/pipeline.go`）。修复 5%~10% 命中率的时长/编号/备注串被列为敏感字段的问题；仅影响新扫描结果，历史台账不改写。

### 📚 Docs 文档更新

- docs/05 §4.3、docs/12 §3D 补充字段级入账命中率下限（95%）口径与守护测试说明。

## [ 2026.12.24.1 ] - 0.8.11

### ✨ New Features 新增功能

- 【扫描任务】新增任务删除管理：`DELETE /api/v1/tasks/{id}` 在同一事务内清理任务及其产出（元数据、字段台账、命中、复核记录、断点、报告记录），并回收磁盘报告文件；运行中/待执行任务拒绝（3001），不存在返回 1004，写审计与日志；任务列表行操作新增「删除任务」入口（中文二次确认，运行中任务禁用）。
- 【报告中心】新增报告删除管理：`DELETE /api/v1/reports/{id}` 删除报告产物记录并清理磁盘文件（文件缺失不阻断），写审计与日志，不影响所属任务与字段台账；报告列表操作列新增「删除」入口（中文二次确认）。

### 🐛 Bug Fixes 问题修复

- 【任务/台账实例名】扫描任务与结果台账仍显示数据源编号：`ListDataSourceNames` 仅查未删除数据源，数据源软删除后历史任务与台账映射缺失回落为 ID。改为名称映射包含已软删除数据源（优先 `display_name`，为空回退 `name`），历史任务/台账/报告统一展示可读实例名称。
- 【任务进度展示】任务详情运行中出现「已完成 225 / 总表数 0、已扫描表 2 / 0、命中 0 / 0」且完成后状态仍停在「运行中」：① 进度接口 `doneTables` 误用元数据表数，改为真实 done 断点数；② 详情在 running（summary 尚未落盘）时用已落库元数据补齐总表/总列；③ 前端轮询只在进度刷新时更新 progress、从不刷新任务本身，改为状态变化（进入终态）时同步拉取任务详情并停止轮询。
- 【误判治理】`ipv4` 校验器排除版本号形态（如 `6.5.0.6`）与带前导零的段；`domain` 校验器新增顶级域白名单（ISO 3166-1 国家/地区代码 + 常用通用顶级域），拒绝 `batch.schema.version` 等配置键伪域名；弱格式类（非高敏感、非语义类）校验通过但列名不吻合且命中率低于规则阈值时降为 `pending_review`，避免时长/编号串命中邮编等低占比噪声进入中风险。

### 📚 Docs 文档更新

- docs/02 §13.2、docs/03 端点清单、docs/04 端点表补充任务删除与报告删除端点；docs/05 §4.3、docs/12 §3D 记录误判治理口径与基线复测结果。

## [ 2026.12.23.11 ] - 0.8.10

### 📈 Improvements 性能/体验优化

- 【前端·菜单栏】按设计评审意见细化侧栏：图标统一 20px 并置于 20×20 定宽容器、图标与文字间距 12px、条目统一 44px 行高与 8px 圆角；「批量导入」图标由与「扫描任务」重复的 `ScanSearch` 改为 `FileUp`。
- 【前端·菜单栏】信息架构调整：总览工作台提为顶层入口（下方细线分隔），业务导航收敛为资产 / 识别 / 结果 / 交付 4 组；系统设置移至侧栏底部固定区（与只读状态、折叠开关同区），分组标题 12px 弱化文字、箭头右对齐、组间距 20px。
- 【前端·菜单栏】选中态改为半透明强调蓝底（26% 强调蓝）+ 纯白文字 + 浅蓝图标，去掉高亮浅色块与内描边；新增 8% 藏青亮色半透明 hover 态并提亮文字；侧栏底色加深为 `--c-navy-900`、分隔线 `--c-navy-700`；品牌区保持与顶栏同高 56px，`dbdlp` 主标升至 16px 加粗等宽、副标 11px 弱化。

### 📚 Docs 文档更新

- docs/04 同步 §2.2 侧栏结构（顶层入口 / 4 组 / 底部固定区、选中与悬停令牌）与 §5.2 表面/边框令牌（`--surface-brand` → navy-900、`--border-on-brand` → navy-700）。

## [ 2026.12.23.10 ] - 0.8.9

### 🐛 Bug Fixes 问题修复

- 【前端·全局排版】修复 Tailwind v4 对无类型提示 CSS 变量工具类的歧义解析导致全站字号与字体族长期失效的问题：`text-[var(--text-*)]` 被编译为 `color: var(--text-*)`（非法颜色被忽略、字号未生效、且会覆盖同元素的合法文字颜色），`font-[var(--font-*)]` 被编译为 `font-weight: var(--font-*)`（字体族未生效）。全量改为 `text-[length:var(--text-*)]` 与 `font-[family-name:var(--font-*)]`（36 个源文件、264 处字号 + 74 处字体族）。
- 【前端·菜单栏】上述修复后侧栏菜单恢复 14px 字号与 JetBrains Mono 品牌字标；修复侧栏品牌字标 `dbdlp` 因非法 `color: var(--text-sm)` 覆盖而显示为深色（与藏青底几乎融为一体）的问题，恢复为 `--fg-on-brand` 亮色；导航项、分组标签、活动项胶囊的层级比例恢复正常。

## [ 2026.12.23.9 ] - 0.8.8

### 📈 Improvements 性能/体验优化

- 【前端·字体系统】通过 `next/font/google` 在构建期自托管 Archivo / Inter / JetBrains Mono 三款字体变量（`--font-archivo`/`--font-inter`/`--font-jetbrains`），补齐中文系统回退栈（PingFang SC / HarmonyOS Sans SC / Microsoft YaHei UI），解决此前字体契约仅停留在声明、实际回退系统默认字体的问题。
- 【前端·应用壳层】侧栏品牌区改为双行字标 + 底部「只读采集 · 本地部署」状态条；修复未激活导航项悬停使用浅灰底与浅色文字对比不足的问题（新增 `--sidebar-item-hover`/`--sidebar-label` 令牌）；分组标签收敛字距；顶栏改为吸顶，面包屑祖先项可点击并补充动态 id 段语义（任务详情 / 字段详情 / 报告预览），规则版本改为独立等宽版本胶囊，账号增加首字头像。
- 【前端·页头与布局】新增统一 `PageHeader` 组件并应用到总览、数据源、批量导入、数据源表单、扫描任务、结果台账、报告中心、规则管理、系统设置九处页头；主工作区建立「标题 + 说明 + 提示 + 操作区 + 底线」的统一版面锚点，筛选栏卡片内边距统一为 `--card-padding`。
- 【前端·总览与登录】总览 KPI 卡升级为图标色块 + 辅助说明 + 32px 等宽数字，扫描进度卡增加大号百分比与 8px 进度条并带宽度过渡；登录页增加顶部藏青实色细带与 420px 抬升卡片（`--elev-raised` 不叠边框），补齐品牌锚点与表单收尾区。
- 【前端·基础组件】Card 交互态增加 1px 位移与边框加深；Button 主按钮增加克制的静态投影与按压位移，次按钮悬停边框加深；Table 表头补充底部分隔与不换行；Input 过渡属性精确到边框/阴影/背景；全局补充文本选区色、细滚动条样式、页面入场 `.page-enter` 与 `.stagger-children` 级联动效（均 ≤300ms，`prefers-reduced-motion` 归零，遵循 04 文档 P0 无渐变/无发光/无毛玻璃红线）。

### 📚 Docs 文档更新

- docs/04 同步 §2.2 壳层（侧栏/顶栏/页头/入场动效）、§2.3 P13 登录页、§5.4 字体栈说明。

## [ 2026.12.23.8 ] - 0.8.7

### ⚠️ Breaking Changes 破坏性变更

- 【配置】移除 `[web].static_dir` 配置项：前端静态目录固定为 `<配置目录>/web/out`（缺失时回退 go:embed 内嵌资源），需要指定其他目录时统一使用 `serve --static-dir <目录>` 命令行参数覆盖。

### 📚 Docs 文档更新

- docs/02 §8.2、docs/06 §1.2.5、docs/09 §1/§2.9 同步移除 `static_dir` 配置项说明。

## [ 2026.12.23.7 ] - 0.8.6

### ⚠️ Breaking Changes 破坏性变更

- 【配置】`dbdlp.toml` 配置项缩紧：移除 `[app]`、`[crypto]`、`[engine]` 段，以及 `storage.driver/wal/busy_timeout_ms/max_open_conns/postgres_dsn`、`scan.query_timeout_ms/large_table_rows/skip_binary/retry_max`、`report.formats/mask_samples` 等未生效或内置固定口径项；仅保留运行期真正生效的 `[log]`/`[storage].sqlite_path`/`[scan]`/`[report].out_dir`/`[web]`/`[notify]`。旧配置含已移除键将按未识别字段终止启动，需同步删除。

### 🐛 Bug Fixes 问题修复

- 【加密】密钥文件固定为 `<配置目录>/.dbdlp/key`（Unix 0600），新数据统一使用 AES-256-GCM（标签 0x00），解密按密文首字节算法标签自动路由（0x00 AES-256-GCM / 0x01 SM4-GCM-SIV），不再需要 `[crypto]` 配置；控制台配置回显的加密算法显示为「自动（按密文标签位路由）」。

### 📚 Docs 文档更新

- docs/02 §8、docs/06 §1.2、docs/09 §2.9 同步缩紧后的 `dbdlp.toml` 全字段表与校验规则。

## [ 2026.12.23.6 ] - 0.8.5

### 🐛 Bug Fixes 问题修复

- 【Web 控制台】修复通过 `http://localhost:8080` 打开控制台时接口与报告下载每次请求明显变慢（约 2 秒）：`localhost` 优先解析为 IPv6 `::1`，服务仅监听 `127.0.0.1`，连接被拒绝后 Windows 需等待约 2 秒才回退 IPv4；`serve` 在监听 `127.0.0.1` 时同步监听 `[::1]` 回环地址，并打印两个访问地址。
- 【报告下载】前端下载完成后延迟 1 秒释放 Blob 对象地址，避免部分浏览器在点击后立即 `revokeObjectURL` 导致下载启动延迟或中断。

## [ 2026.12.23.5 ] - 0.8.4

### 🐛 Bug Fixes 问题修复

- 【报告预览】修复报告预览直接打开/刷新时仍可能误报「指定报告不存在或已过期」：废弃列表首 100 条查找，改为按产物 ID 分页遍历 `GET /api/v1/reports`（单页 200），报告总数超过单页上限时旧报告也可打开，列表加载失败明确提示「报告数据加载失败」。
- 【报告预览】修复台账/高风险清单被单页 100 条截断：改为分页拉取任务全量字段台账，风险清单移除前 50 条硬截断并展示全部命中及条数，字段台账计数改为任务全量字段数。
- 【报告预览】修复章节锚点点击只高亮不跳转：点击章节按钮平滑滚动到对应章节并联动高亮。
- 【报告预览】修复下载文件名固定 `.html`：按报告产物格式取扩展名（html/xlsx/json）。
- 【报告预览】打印按钮图标由下载图标改为打印机图标（`Printer`）。
- 【版本管理】修复 `.gitignore` 的 `reports/` 规则未锚定项目根目录、误忽略 `web/app/(console)/reports/`（报告中心与报告预览三个源文件从未入库）的问题，改为 `/reports/` 仅忽略报告产物目录。该误忽略同时导致 Tailwind v4 扫描内容时跳过报告预览页，`col-span-9`/`col-span-3`/`container-report` 等专属工具类未生成、页面 KPI 与栅格布局挤压变形；修正后重建 `web/out` 已恢复。

### ✅ Tests 测试补充

- 前端 `tsc --noEmit` 通过；重新构建 `web/out` 与 `dbdlp.exe`，修正此前可执行文件版本滞后（2026.12.23.2）的问题。

### 📚 Docs 文档更新

- docs/04 同步 P10 报告预览口径（分页查找/全量台账/锚点滚动/扩展名）。

## [ 2026.12.23.4 ] - 0.8.3

### ✨ New Features 新增功能

- 【规则快照】`rule_snapshot` 增加 `regex`、`bytescan`、`dictionary`、`dict_kind` 全量规则正文列（旧库启动时幂等补列）；规则加载写入快照时保存完整定义及摘要，旧版仅摘要快照在当前版本再次加载时自动补写正文。

### 🐛 Bug Fixes 问题修复

- 【历史报告】Web 报告、CLI 报告与扫描自动报告改为优先按任务 `rule_version` 读取规则快照，当前规则变更不再影响历史任务报告中的规则清单与规则正文。
- 【历史规则接口】`GET /api/v1/rules?version=` 返回完整快照正文；仅含摘要的旧快照按元数据回显并给出明确提示。

### ✅ Tests 测试补充

- 新增规则快照正文完整还原、历史报告组装/导出使用任务版本快照、历史规则版本接口返回快照正文等回归测试。

### 📚 Docs 文档更新

- 同步 docs/02 规则快照表结构与可追溯说明，docs/05 规则快照 DDL、落库口径与历史复现落地注记。

## [ 2026.12.23.3 ] - 0.8.2

### 🐛 Bug Fixes 问题修复

- 【扫描任务】修复暂停/续扫为状态桩实现：暂停真实取消执行上下文并保留 `pending` 断点，不覆盖为失败；续扫注册可取消上下文并从断点继续未完成表；任务详情/批量发起改为异步建任务后立即返回，页面轮询获取进展。
- 【扫描任务】修复请求采样参数未生效：`sampleRows`/`batchSize`/`concurrency`/`lowPeakWindow` 归一化后落库到 `scan_task`，`batchSize` 自动收敛到 `sampleRows`；续扫与重试复用任务落库参数。
- 【扫描任务】修复模式级字段列举失败被静默跳过导致任务假成功：记录「模式/*」失败断点并计入失败摘要，全部模式失败时任务判 `failed`，支持重试重新列举整个模式。
- 【扫描任务】修复台账写入失败仍标记表完成、任务假成功：改为先 `SaveFindings` 成功再标记 `done`，失败保留 `failed` 断点并可重试补齐。
- 【扫描任务】低峰窗口接入真实执行链路：定时计划自动应用配置窗口，手动请求仅显式传入窗口时生效；每批查询前校验窗口；单任务超时终止并保留断点可续扫。
- 【定时计划】定时触发自动传入默认低峰窗口与 HTML 报告输出目录（新增 `RunScheduled`），任务完成自动生成报告。
- 【扫描任务】修复无主键表采样循环重复计数：无主键时一次性取满剩余采样行数后结束，不再重复扫描同一批数据。
- 【扫描任务】修复范围过滤不支持中文逗号/分号与正则项的问题；前端纳入/排除清单同步兼容中英文分隔符与 JSON 数组。
- 【报告】修复报告生成首 200 条截断、全库复核记录混入其他任务、创建报告响应 `artifactId` 为空、重复导出覆盖旧文件、空台账环形图中心显示 1 等缺陷；支持全量分页读取台账并按任务台账过滤复核记录。
- 【报告/任务】任务与报告实例名优先使用 `displayName`（可读实例名称），内部实例标识不再出现在报告标题与告警中。
- 【数据源驱动】修复连接串账号口令特殊字符未转义、配置 DSN 未生效、查询超时误设为连接生命周期、数据库连接/查询超时未生效、达梦连接串误带服务名/库名问题；补充连接与查询超时配置。
- 【数据源】修复修改数据库类型未触发重新连接测试；创建数据源时实例名称、备注、启用状态改为单次原子落库，避免补写失败被静默忽略。

### ✅ Tests 测试补充

- 新增扫描暂停/续扫、模式级失败重试、台账写失败回滚、无主键采样、低峰窗口等待、可读实例名、定时报告输出、报告不覆盖/空环形图、连接串转义与查询超时、异步任务参数落库、报告产物 ID 与复核隔离、数据源原子落库与方言切换重测等回归用例。

### 📚 Docs 文档更新

- 同步 docs/02 任务接口异步执行/参数落库/暂停续扫/低峰窗口口径，docs/04 前端发起任务交互说明，docs/05 定时触发入口说明。

## [ 2026.12.23.2 ] - 0.8.1

### 🐛 Bug Fixes 问题修复

- 【报告预览】直接打开/刷新 `/reports/<报告产物ID>/` 时误报「指定报告不存在或已过期」：取数后读取的是组件渲染闭包中的旧 store 快照（`items` 恒为空数组），改用 `useReportStore.getState()` 读取最新列表，并透出列表加载失败信息。
- 【基线对比】「基线对比（资产漂移）」在任意一类清单为空时前端渲染抛异常：Go 端 `added`/`escalated`/`resolved` 为 nil 切片时序列化为 `null`（前端读取 `items.length` 报错）。后端初始化为空切片 `[]`、`sensitiveTypes` 兜底空数组，前端对三类清单做空值兜底并透传后端中文错误信息；补充「无差异对比输出 `[]`」回归测试。

### 📈 Improvements 性能/体验优化

- 【结果台账】筛选区与结果表格由左右分栏改为上下布局：筛选面板改为顶部横向筛选栏（关键字 / 风险等级 / 复核状态 / 所属任务 / 重置），表格独占整行宽度；表头与单元格不换行、收紧单元格左右内边距，并在表格容器内提供窄屏横向滚动兜底，减少频繁水平滑动。

### 📚 Docs 文档更新

- docs/04 同步 P07 上下布局与表格滚动口径；docs/02 补充基线对比三清单空差异返回 `[]` 的契约说明。

## [ 2026.12.23.1 ] - 0.8.0

### ✨ New Features 新增功能

- 【识别引擎】手机号切分候选识别（docs/05、docs/12 §3C）：`Detect` 增加二遍匹配，新增 `digitCandidate` 保守切分——仅对「含分隔符且去分隔后恰为 11 位」「13 位以 86 开头」两种形态产出候选，不切任意子串，覆盖 `+86`/空格/连字符/点/括号/全角标点等分隔形态；自建集严格召回由 11.5% 提升至 99.5%（199/200），纯 11 位回归无副作用。
- 【规则管理】列名匹配关键词（`column_match_keywords`）可配置：新增 `column_keyword` 表与 `GET/PUT /api/v1/rules/keywords`，内置 12 类 62 词首次种子写入；引擎侧 `columnHints` 由硬编码改为注册表注入（整体替换语义），YAML 物料透传该段；规则页新增「列名关键词」卡片（按类型编辑、整类保存）。此前列名元数据匹配词写死在代码里，现场无法按业务列命名习惯调优。
- 【报告中心】基线对比（资产漂移）报告：`GET /api/v1/reports/compare?baseTaskId=&targetTaskId=`，按「数据源+模式+表+字段」键 diff 两次扫描结果，输出 `added`（新增敏感字段）/`escalated`（风险升级）/`resolved`（已消除）三清单，前端报告页新增对比卡片，双任务下拉 + 分组结果展示，支撑周期性合规巡检的资产漂移跟踪。
- 【告警通知】webhook 告警（docs/02）：新增 `[notify]` 配置段（`enabled`/`webhook_url`/`hit_threshold`/`fail_threshold`），实现 `port.Notifier` 的异步 POST JSON（超时 10s、失败仅 WARN 不阻断、panic 恢复）；任务四条终态路径（流水线完成/失败、重试终态、断点续扫终态）统一经 `notifyFinished` 上报，命中数或失败数达阈值才触发，避免每任务刷屏。
- 【数据源】实例标识与实例名称分离（docs/02、docs/04 §3.1）：新增 `display_name` 列（幂等迁移）与 `displayName` 请求/响应字段，实例名称允许中文（≤64 字符），页面输入框由「实例标识」改为「实例名称」；实例标识 `name` 由后端自动生成（`ds-` + 8 位随机十六进制，含软删记录查重防碰撞），前端不再提交、编辑不可改，用户免维护。展示层（列表/总览/任务发起/定时计划/台账实例名映射）一律「displayName 为空回退 name」，存量数据零迁移；列表 keyword 搜索同时匹配名称与标识。
- 【周期调度】定时扫描计划：新增 `scan_schedule` 表、`Schedule` CRUD 与 5 条 `/api/v1/schedules` 路由；调度表达式支持 `HH:MM`（每日）/`每 N 分钟`（1~1440）/`每 N 小时`（1~720）；`Service.Run` ticker 驱动，同计划触发期间占位防重，命中后复用批量扫描（`RunBatch`，goroutine + `WithoutCancel` 与请求解耦）；前端任务页新增「定时计划」卡片（创建/启停/删除/立即执行）。Web 模式随服务启动、`OnClose` 优雅停止。

### 🐛 Bug Fixes 问题修复

- 【数据源表单】修复新建/编辑数据源必报「请求体不是合法的 JSON」：前端把 `includeSchemas`/`excludeTables`/`excludeColumns` 以字符串数组提交，而后端契约是逗号分隔的 `string`（`ContainsToken` 按 `,` 切分 token），Go 反序列化数组到 string 字段直接失败。前端类型定义（`DataSource`/`DataSourceInput`）对齐为 `string`，提交时 `join(',')`、详情回填时 `split(',')`；编辑回填原先把 string 当数组调用 `.join` 的隐患一并消除。
- 【任务查询】`GetTask` 将可空列 `low_peak_window` 直接 `Scan` 进 `string`，NULL 行报错导致任务详情读取失败；改用 `sql.NullString` 承接。
- 【数据源表单】纳入模式输入框无法输入英文逗号/空格：原实现把输入值实时按逗号切数组再 `join(',')` 回显，输入中间态被吞。改为保留原始字符串，提交时统一规整（兼容中英文逗号、去空白空项）。
- 【数据源/达梦】达梦连接串不再拼接服务名：此前把 `serviceName` 作为 `?schema=` 传给 `chunanyong/dm`，驱动执行 `set schema` 报 `-2103 无效的模式名`。达梦不需要服务名/库名（账号即默认模式）：后端连接串移除 schema 参数，表单在达梦方言下隐藏该字段且不做必填校验，摘要显示「达梦无需填写」。
- 【数据源列表】新建并连接测试通过后列表仍显示「未验证」：列表/详情响应缺少前端消费的 `connectionState` 字段（仅返回 `lastTestOk`），前端判定为 unknown。后端视图补 `connectionState`（`unknown`/`ok`/`failed`，由 `last_test_at`/`last_test_ok` 推导），新建即回显「连接正常」。
- 【静态托管】动态路由（`/tasks/<id>/`、`/findings/<id>/`、`/reports/<id>/`、`/datasources/<id>/edit/`）在 Next.js 静态导出下只有 `sample` 占位页，真实 id 地址 404 后回落首页 `index.html`，表现为打开任务详情/报告预览却显示总览工作台。Go 静态处理器（磁盘与内嵌两路）新增动态路由占位页映射，真实 id 由前端从地址解析。
- 【结果台账】列显隐勾选与表头显示不一致：原实现构建表格前按 `col.id` 过滤，accessor 列在构建前没有 `id`（由 `accessorKey` 派生）永远无法隐藏。改用 TanStack `state.columnVisibility` 统一控制显隐，并修正空态 `colSpan`。
- 【扫描任务】发起扫描任务不会自动生成报告：HTTP 单任务/批量/重试与计划手动触发均把报告格式设为 `html` 并传入报告输出目录，任务完成后自动导出 HTML 审计报告并登记 `report_artifact`（`generated_by=scan`）；报告中心仍可手动追加 Excel/JSON 格式。任务详情头部新增「查看结果台账」入口。
- 【报告预览】报告预览页按报告列表首 100 条查找当前产物，避免报告数量超过默认分页 20 时提示「报告不存在」。
- 【批量导入模板】同步达梦无需服务名/库名的口径：Excel 模板「数据源」Sheet 增加达梦示例行（服务名/库名留空）并新增「填写说明」Sheet（逐列必填口径，含达梦说明与各数据库默认端口）；YAML 模板增加达梦示例与注释；补充模板内容回归断言。
- 【静态导出动态路由】直接打开/刷新 `/tasks/<真实id>/`、`/findings/<id>/`、`/reports/<id>/`、`/datasources/<id>/edit/` 时，占位页烘焙的 `params.id` 为 `sample`，任务详情因此以 `sample` 调接口报「指定的扫描任务不存在」。新增 `web/lib/route.ts` 的 `usePathId` 统一从地址栏解析真实 id（解析完成前仅渲染骨架屏，不发出错误请求），修复任务详情、字段明细、报告预览、数据源编辑四个页面。
- 【发起扫描任务交互】提交态落地 `submitting`：提交中禁用表单与关闭弹窗、按钮显示「正在发起…」并防重复提交，单数据源同步执行时提示预计数秒后自动打开详情，完成后清空勾选；提交错误独立为 `submitError` 仅展示在弹窗内，不再与列表加载错误混用；数据源选择项展示连接状态徽章并仅允许勾选「连接正常」项，全选仅覆盖可用项；批量受理后延迟二次刷新列表。
- 【批量导入模板】Excel/YAML 模板表头与「新建数据源」页面字段对齐（10 列）：`实例名称`、`数据库方言`、`主机`、`端口`、`服务名 / 库名`、`只读账号`、`只读账号密码`、`纳入模式`、`排除表`、`排除字段`；移除页面没有的 `实例标识`/`完整连接串`/`备注` 模板列（旧表头别名与旧列继续兼容解析）。导入时「实例名称」写入 `display_name`，实例标识由后端自动生成并按实例名称幂等去重；同步更新「填写说明」Sheet、YAML 模板、docs/06 §6.1 及回归测试。
- 【报告产物】自动扫描生成的报告登记 `report_artifact` 时未写入文件大小，报告列表显示 `0 B`；导出后改为读取磁盘实际大小入库，历史 `fileSize=0` 记录由列表按磁盘实际大小兜底。明确报告预览 URL 使用产物 ID、磁盘文件名使用任务 ID，通过 `file_path` 关联，避免误用磁盘文件名直接拼 URL 导致打开控制台回落页。
- 【发起扫描弹窗】优化弹窗尺寸与提交反馈：弹窗宽 720px（视口不足自动收缩）、最大高度不超视口，头部与底部按钮固定、表单区独立滚动；数据源选择新增关键词筛选（实例名称/标识/方言）与「仅看连接正常」过滤，并支持按当前筛选结果全选可用项；提交中顶部固定展示加载状态条、按钮显示进行态文案与旋转图标，提交错误固定展示在顶部，避免按钮在弹窗外或无动态感知。

### 📚 Docs 文档更新

- docs/02 新增关键词配置、对比报告、定时计划三组 API 契约；docs/05 补充手机号切分候选规格与保守切分边界；docs/12 新增 §3C 切分候选复测记录（11.5%→99.5%）。

## [ 2026.12.22.1 ] - 0.7.0

### ⚠️ Breaking Changes 破坏性变更

- 【规则管理】规则运行期真源由 `rules.yaml` 迁移为数据库 `rule_definition` 表：引擎加载、报告生成、规则版本快照均只读 DB；`configs/rules.yaml` 降级为**导入/导出物料**（非必须文件），`rules_file` 配置键保留兼容但不再参与运行。部署升级后需在控制台「规则管理」执行一次物料导入，将历史自定义规则迁入 DB。

### ✨ New Features 新增功能

- 【账号安全】新环境默认创建 `admin`/`admin` 账号并强制首次改密：`web_user` 新增 `must_change_password`，未改密前业务端点统一 403 拦截；新增 `POST /api/v1/auth/change-password`，改密成功清除标记并注销全部会话；登录/`auth/me` 返回标记，前端新增 `/change-password` 页并在登录后强制跳转。环境变量引导创建的账号不受强制改密约束。
- 【规则管理】控制台支持规则在线新增/编辑/启停/删除（DB 真源 CRUD）与 YAML 物料导入导出；规则版本 = 规范化内容摘要（词典与字节扫描特征参与），变更对新建任务即时生效；`GET /api/v1/rules/snapshots` 版本快照仅落正则摘要。
- 【扫描任务】支持一次选择多个数据源发起扫描：`POST /api/v1/tasks` 新增 `dataSourceIds[]` + `parallel`（与 `dataSourceId` 互斥，默认并发 3、上限 8、单次 ≤20 源）；逐源校验存在性与运行互斥，不满足的逐条跳过（中文原因）不阻断其余；批量任务后台并发执行，与 HTTP 请求生命周期解耦（`context.WithoutCancel`）。前端发起弹窗改为数据源多选（全选/已选计数）+「任务并发数」输入。
- 【部署形态】`go:embed` 单文件部署：前端静态产物内嵌二进制（`web/embed.go`，`all:out`），磁盘 `static_dir` 存在时优先读磁盘（可热更前端）、缺失时自动回退内嵌；新增一键发布脚本 `scripts/build-release.sh`（前端构建 → `CGO_ENABLED=0` 交叉编译 → SHA256）。
- 【报告中心】报告列表逐条标记产物文件存在性：响应新增 `fileMissing`（`status` 同步 done/failed），失效记录前端显示红色「文件已失效」徽章并禁用下载按钮，消除「列表有记录、下载必失败」的体验断层。

### 🐛 Bug Fixes 问题修复

- 【任务弹窗】修复发起扫描弹窗内数据源下拉无响应：Radix Select/DropdownMenu 浮层 z-index（1000）被弹窗遮罩（1200）盖住，统一提升至 `calc(var(--z-modal)+10)`。
- 【报告序列化】报告列表原先直接输出 PascalCase 字段（`TaskID`/`FileSize` 等），前端消费 camelCase 导致大小/时间列恒空；改为显式视图结构输出 camelCase 并补充 `status` 字段。
- 【CLI】修复 `serve` 启动日志打印的静态资源目录与实际不符的误导文案，按磁盘/内嵌模式分别准确提示。

### 📈 Improvements 性能/体验优化

- 【多库定位】品牌文案「达梦敏感数据扫描」统一改为「数据库敏感数据扫描」（侧栏/登录/页面标题等 12 处），方言取值收敛为后端真实注册的 oracle/dameng/mysql/postgres，数据源表单方言改为下拉选择。
- 【台账可读性】结果台账/任务列表/报告封面的实例标识改用可读数据源名（`ListDataSourceNames` 批量映射，`dataSourceId` 保留主键可追溯），Excel 概览新增「实例名」「数据源ID」两行。
- 【数据源管理】操作列收敛为三个平铺图标按钮（连接测试/编辑/删除），各自挂悬停提示；连接测试增加 loading 态与「测试中…」徽章、结束后按结果弹 toast（通过含耗时/失败含原因）；资产 IP 明文展示（界面例外，日志/审计/报告内仍按 §14.2 脱敏）。

### 📚 Docs 文档更新

- 同步 README（特性、快速开始）、docs/02（API 契约：批量任务、规则 CRUD、报告 `fileMissing`）、docs/03/05（规则 DB 真源口径）、docs/04（P09 失效标记、实例名口径）、docs/06（`static_dir` 内嵌回退、任务覆盖表）、docs/07（真源验收项）、docs/09（单文件部署形态 §2.3.1、随包清单）。

### 🔧 Dependencies 依赖更新

-

### 🗑 Deprecated 废弃功能

- `dbdlp.toml` 的 `rules_file` 配置键标记为兼容保留项（不再参与运行期规则加载），计划后续版本移除。

## [ 2026.12.11.1 ] - 0.6.1

### 🐛 Bug Fixes 问题修复

- 【识别聚合】`sample_hit` 口径由「命中条数」修正为「命中样本行数」（docs/05 §4.1）：采样层为每条命中填 `port.Hit.RowNo`（1 起，仅内存使用、不落库），`aggregator` 按行号去重计数，同一行命中多条规则只计 1 行，并对 `sample_hit > sample_total` 做钳制。修复前 18 位数字串同命中身份证/银行卡/信用代码时命中率被算成 200% 封顶 100%，进而虚高置信度与风险等级；E2E 单列场景（每行命中一条规则）结果不变，`TestEngineEndToEnd` 仍为 10/10、命中率 1.0。
- 【识别聚合】规则 `threshold` 现在真正参与判定（docs/05 §4.1/§4.2）：此前 `ComputeConfidence` 写死 `hit_ratio >= 0.5`，`rules.yaml` 配置的 0.6~0.9 阈值只进快照不生效。改为 `port.Hit.Threshold` 由识别层从规则带入、聚合层取多命中的最高阈值比较，未声明阈值回退 0.5 保持旧行为；`ClassifyRisk` 同步把「命中率低」量化为 `hit_ratio < threshold`——未过校验但命中率达阈值起评 `medium`，语义类仍固定 `pending_review`（docs/05 §6.3）。
- 【MySQL 适配】修复主键查询跨表串用缺陷：`TableStats` 关联 `information_schema.TABLE_CONSTRAINTS` 与 `KEY_COLUMN_USAGE` 时只按约束名 join，而 MySQL 各表主键约束名统一为 `PRIMARY`，22 行表会取回别表的 `ID` 作为主键，采样 SQL 报 `Unknown column 'ID' in 'order clause'`，导致 7 张表扫描失败、列级召回仅 12.5%。已补 `TABLE_NAME` 关联与 `ORDINAL_POSITION` 排序；修复后 MySQL 与其余四方言一致（8 表/44 列/27 命中/召回 24/24）。
- 【验证】新增 `TestAggregateHitRowDedup`、`TestAggregateThreshold`、`TestClassifyRiskHitRatio` 三组用例；`go build ./...`、`go vet ./...`、`go test ./internal/...` 全绿；值级基线（docs/12 §1.2 十三类 + 语义三类）复跑数值完全一致，聚合口径变化的影响面已单列于 docs/12 §3B。

### 🧪 Tests 测试资产

- 新增 `testdata/golden/golden_selfbuilt.toml`：自研 8 表 44 列列级金标准（类型/风险/复核/抽样下限），含 `known_gaps`、`known_false_positives`、`negative` 三类单列清单与可配门槛；期望来源标注为 `testdata/README.md` 对照表与 `docs/05` 分级口径，不由实现回填。
- 新增 `testdata/tools/dataset_to_sql.py`：Oracle 测试集 SQL → SQLite 直写库 / MySQL / PostgreSQL / 达梦 装载脚本的离线降级器（跳过 PL/SQL 匿名块、`EMPTY_CLOB()` 转空串、`CONNECT BY` 复刻 1000 行、装载后行数自检），数据真源保持单份；同步生成 `testdata/mysql/`、`testdata/postgresql/` 两份带水印的装载脚本。
- 新增 `testdata/tools/e2e_verify.py`：金标准 × 台账（或 JSON 报告）→ 列级召回/精确率/F1、风险与复核准确率、负样本高风险数、抽样偏差、台账与报告明文泄露、稳定性一致率；支持 `--baseline/--snapshot-out` 做重复扫描与跨方言比对，失败非零退出。
- 校验收紧两处：JSON 报告模式缺少复核状态时自动跳过 `review` 维度并显式提示（避免把「字段不存在」记成漂移）；`argparse` 关闭参数缩写，防止 `--report` 被静默解析成 `--report-dir` 而误走默认台账。
- 新增 `testdata/golden/stability_baseline.json` 稳定性基线；`.gitignore` 增加 `build/`（端到端产物）。
- 实测五方言（SQLite 本机 + MySQL 8 / PostgreSQL 16 / Oracle 11.2 / 达梦 DM8 容器）：均为 8 表/44 列/27 命中、列级召回 24/24、精确率 24/24、风险 24/24、复核 7/7、负样本高风险 0、抽样偏差 0、明文泄露 0，与 SQLite 基线一致率 100%；同库两次独立扫描一致率 100%。

### 📚 Docs 文档更新

- 新增 `docs/14-数据集金标准与端到端校验指南.md`（数据集分层、金标准字段语义、四步校验流程、指标定义与门槛、五方言实测基线、已知差距、CI 分层与范围收敛要求）；`docs/10` 增补 §3B 列级自动化校验与 §3C 五方言一致性记录；`docs/05` §4.1/§4.2/§4.3 补「落地注记（2026-12-11）」；`docs/12` 新增 §3B 聚合口径修复复测记录。
- 废弃并删除 `docs/decisions/ADR-004.md`（语义识别决策）：该方案已实施完毕（语义三类 precision 100%），决策内容固化在 `docs/05` §6.1~§6.3 与实现中，不再双处维护。代码注释与 `docs/05`、`docs/12` 中的 `ADR-004` 引用统一改指 `docs/05` §6.2/§6.3（词典形态与强制复核）；`docs/13` 审查报告 D-4 由「决策留痕丢失（P1）」改为「按项目方决议删除」，审查原文保留。

## [ 2026.11.15.5 ] - 0.6.0

### 🐛 Bug Fixes 问题修复

- 【CLI】修复 `serve --static-dir` 参数不生效：该参数此前仅在启动日志中打印、未下发到处理器，实际托管目录始终取 `[web].static_dir` 配置值（相对配置目录解析），且日志打印出与实际不符的目录误导使用者。修复后（`internal/interfaces/cli/serve.go`）命令行显式指定时经 `http.Handler` 接口断言调用 `Handler.SetStaticDir` 真正覆盖；`internal/interfaces/http/server.go` 新增 `Handler` 包装类型（路由转发＋静态目录覆盖入口），`static.go` 新增 `Server.SetStaticDir`（相对路径内部转绝对，与装配期行为一致）。验证：`--static-dir` 指向前端产物时首页/SPA 路由/`_next` 资源 200、API 不受影响；指向不存在目录时静态 404、API 正常（优雅降级）；新增 `TestSetStaticDirOverride` 覆盖覆盖前 404→覆盖后 200 与相对路径转绝对路径断言。

### 📚 Docs 文档更新

- 【文档整理】按「简洁明了、去冗余、去反复引用」收敛 `docs/01`～`docs/12`：统一 `docs/01`～`docs/09` 共 9 篇规格／手册类文档头为一行元信息（10～12 为报告／记录类，保留执行日期、样本、复跑命令等原有信息）；删除 `docs/01` §12.2.1「四方未决项登记差异清单」整节与各篇「本轮不自行关闭／差异待总监裁定」类过程留痕；把对已删除的 `OPEN-DECISIONS.md`、`ADR-001～003`、`design-tokens.css/json` 的悬空引用改指 `CHANGELOG.md` 与 `docs/04` 第 5 章；各文档中的 `go 1.26.0` 统一订正为 `go.mod:3` 现值 `go 1.26.11`。合计 7,245 → 7,165 行、620,431 → 604,379 字节（-2.6%）；`docs/13-项目质量审查报告.md` 作为审查证据保持原样。核验通过：代码块围栏全部配平、无连续空行、无双反引号语法破损、无悬空引用与版本残留、表格结构完整、标题数仅 `docs/01` 减少 1（对应删除的 §12.2.1）。清理前原文备份于系统临时目录 `dbdlp_docs_backup`。

## [ 2026.11.15.4 ] - 0.6.0

### ✨ New Features 新增功能

- 【CLI】新增 `version` 子命令：输出 CalVer/SemVer 版本信息（`dbdlp 版本 2026.11.15.4 (0.6.0)`）。装配前短路（`cmd/dbdlp/main.go` `isVersionOnly`），干净目录执行零副作用（不生成密钥与存储文件），满足「无需启动任何服务即可输出版本信息」；兼容 `--config <dir> version` 与 `--config=<dir> version` 两种标志顺序；构建时可由 `-ldflags "-X dbdlp/internal/interfaces/cli.Version=... -X dbdlp/internal/interfaces/cli.Commit=..."` 注入。

## [ 2026.11.15.3 ] - 0.6.0

### 🔧 Chores 依赖/构建

- 【PostgreSQL 驱动迁移至 pgx v5】`internal/infrastructure/datasource/postgres.go` 由 `lib/pq` 切换为 `github.com/jackc/pgx/v5`（**stdlib 模式**，驱动名 `pgx`）：`sql.Open("postgres", dsn)` → `sql.Open("pgx", dsn)`，blank import 由 `_ "github.com/lib/pq"` 改为 `_ "github.com/jackc/pgx/v5/stdlib"`。沿用既有 `database/sql` 抽象层——`roConn`/`port.ReadOnlyConn`/`port.Rows`/`scanToStrings` 与 `roConn` 只读守卫保持不变，pgx 在底层以原生 wire 协议与连接管理运行；`$N` 占位符与 `LIMIT $N` 分页逻辑不变。`go.mod`/`go.sum`：`lib/pq` 移除，`pgx v5.13.0` 及其间接依赖（`pgpassfile`/`pgservicefile`/`puddle/v2`）新增，`go mod tidy` 已清理。真机复扫 10.180 PG 容器（`e2e-pg` :5432，`dbdlp_test`）通过：`状态=done`、命中 5 字段、失败表 0、UTF-8 报告合法；`go build`/`go vet`/`go test ./...` 全绿。

---

## [ 2026.11.15.2 ] - 0.6.0

### ✨ New Features 新增功能

- 【语义识别实施（ADR-004 按推荐执行）】新增第五种规则形态 `dictionary`（词典＋结构规则，值级整串判定）：内置人名（姓氏/复姓表＋1~2 字名，机构特征词排除）、公司名（后缀词典＋前缀 ≥4 汉字）、地址（区划层级词＋结构词 ≥2）三条语义规则；`port.Rule` 扩展 `Dictionary/DictKind` 字段，YAML 规则新增 `dictionary/dict_kind` 段（dict_kind 枚举校验）。语义命中 `VerifyPassed=false` → 列级 `pending_review` 强制复核（SEM-01），置信度封顶「中」，掩码走通配全 `*`。
- 【语义基线评测】`testdata/baseline/semantic_{person,company,address}.csv`（openDLP dataset-test 语义列 200 正样本＋普通文本负样本）与评测扩展：precision 100%（负样本零误报，≥90% 达标），召回 人名 59%/公司名 50%/地址 97% 单列（词典迭代扩充路径见 docs/12 §3A）。
- 【e2e 实证】语义验证库（本地 SQLite）扫描：NAME/COMPANY/ADDRESS 三列命中且复核状态 `pending_review`，NOTE 对照列零命中——语义类「识别→分流→复核」链路闭环。
- 【控制台语义展示优化】`web/lib/format.ts` 新增敏感类型中文映射（含语义类与扩展类型）与 `isSemanticFinding` 行级判定；结果台账（P07）：敏感类型徽章中文渲染、Verify 列对语义行中性展示「○ 语义」（无结构化校验是预期行为，替代误导性红色「未通过」）、待复核徽章附引导提示；字段明细（P08）同步（Verify 行「语义命中（无结构化校验，建议人工确认）」）。tsc 通过，浏览器渲染验收通过。

### 📚 Docs 文档更新

- `docs/12` 新增 §3A 语义类基线数值与提升路径；`docs/decisions/ADR-004` 状态由 Proposed 更新为实施中。

---

## [ 2026.11.15.1 ] - 0.5.0

### ✨ New Features 新增功能

- 【规则基线评测体系】新增 `testdata/baseline/`（hitsz-ids/openDLP 样本每类 200 对正负样本，14 类入库，Apache-2.0）与 `internal/domain/detector/baseline_test.go` 可复跑评测（docs/08 M3 判据「基线评测有记录」、docs/07 EV-05「基线进版本库」）：口径对齐 EV-02/EV-03——严格召回（命中＋校验通过）、高置信误报（负样本校验通过）、仅格式命中分层统计。

### 📈 Improvements 性能/体验优化

- 【规则回流调优第一批】固话正则支持括号区号形态并将 `bytescan.max_len` 13→16（括号形态 14~16 字符被预过滤截断），严格召回 44.5% → **99.0%**；护照放宽为 1~2 位字母前缀＋7~8 位数字（覆盖 `EY3444290` 双字母形态），64.0% → **99.5%**。回流后 10/13 类严格召回 ≥99%，EV-02 中置信类全部达标；其余差距（MOBILE 变形形态、SOCIAL 样本校验位缺陷、BANK_CARD Luhn 数学属性误报）已归因并单列于 `docs/12`。

### 📚 Docs 文档更新

- 新增 `docs/12-规则基线评测记录.md`：首版/回流后两轮数值、差距归因（SOCIAL 样本校验位非真实、MOBILE 变形形态、POSTCODE 样本噪音）、EV-02 达标判定与复跑方法。
- 新增 `docs/decisions/ADR-004.md`（Proposed）：语义类（人名/地址/公司名）内容级识别方案——推荐词典＋结构规则内置（分期：公司后缀/区划结构先行、人名词典配合白名单），语义命中置信度封顶「中」并强制复核；NLP 模型方案本期否决。
- 【新方言真机验证通过】MySQL 8.0（`dbm-mysql` :3306）与 PostgreSQL 16（`e2e-pg` :5432）容器真机走通「建库 → datasource add → 扫描 → 台账 → 报告」全链路（M3 判据达成）：IPv6/MAC/DOMAIN 新规则正确命中、负样本排除、中文数据正常；MySQL 库内占位列被判定 `pending_review`（EV-04 分流首次真机实证）。

---

## [ 2026.11.15.1 ] - 0.5.0

### ✨ New Features 新增功能

- 【MySQL 方言驱动】新增 `internal/infrastructure/datasource/mysql.go`：基于 go-sql-driver/mysql 的只读适配器，覆盖 `Connect`/`ListSchemas`/`ListColumns`/`TableStats`/`SampleRows`；DSN 仅保留 `charset=utf8mb4&parseTime=true&loc=Local`（只读性由 `roConn` 守卫保障，不依赖驱动参数）；系统库排除 information_schema/mysql/performance_schema/sys。
- 【PostgreSQL 方言驱动】新增 `internal/infrastructure/datasource/postgres.go`：基于 lib/pq 的只读适配器，覆盖同组接口；`ListSchemas` 排除 pg_catalog/information_schema 与 `pg_%` 模式，`TableStats` 经 `pg_class`/`pg_index` 取主键，`SampleRows` 用 `$N` 占位符与 `LIMIT $N` 主键分页。
- 【方言白名单放开】`datasource.NewDriver` 注册 mysql/postgres 分支（`registry.go`）；CLI `add`/`test` 的 `--dialect` 帮助文本更新为 `oracle|dameng|mysql|postgres|sqlite`，应用层经工厂直接放行。
- 【Web 数据源导入错误处理】导入失败链路增强：前端 `web/components/business/import.tsx`/`stores/useImportStore.ts`/`services/datasources.ts` 归一化逐行错误并可读展示失败清单；后端 `internal/interfaces/http/task_handlers.go`/`views.go` 补齐契约字段；新增 `web/scripts/verify_import_errors.py` 校验导入错误响应。

### 🐛 Bug Fixes 问题修复

- 【HTML 报告非标准编码（中文预览乱码）】根因在 `internal/domain/mask/mask.go`：脱敏函数原按**字节**切片（`v[:1]`/`v[len-1:]`），中文「京A12345」(UTF-8 9 字节) 掩码后保留孤立首字节 `0xe4`，破坏多字节序列致整份 HTML 含非法 UTF-8 字节（与第八轮观测 0xe4/0xae/0x8a 解码失败吻合）。已改为按 `[]rune` 处理（`京A12345`→`京*****5`，`utf8.ValidString` 通过）；`reporter.go`/`excel.go` 加 `toValidUTF8`（`strings.ToValidUTF8(s,"\uFFFD")`）写出防御层，与 JSON 降级行为对齐。新增 `TestMaskGenericMultibyte`/`TestMaskEmailMultibyteLocal`/`TestReportersInvalidUTF8`（注入 `[]byte{0xe4,0x41,0x42}` 断言 HTML 整文件 `utf8.Valid`、xlsx 单元格内容 `utf8.ValidString`）。
- 【PostgreSQL 采样 LIMIT 占位符缺失】`SampleRows` 生成 `LIMIT $N` 但未把 `q.BatchSize` 追加进参数切片，首页（args 为空）触发 `pq: there is no parameter $1` 致采样失败、表 0 命中。修复为先 `args = append(args, q.BatchSize)` 再按 `len(args)` 生成占位符，与 `WHERE pk > $1` 自然衔接。
- 【MySQL DSN 非法参数】旧 DSN 含 `readOnly=true`，go-sql-driver/mysql 不支持（`Error 1193 Unknown system variable 'readOnly'`）。已移除，只读性由 `roConn` 守卫保障（与 PG 一致）。

### 📈 Improvements 性能/体验优化

- 端到端验证：在 `192.168.10.180` 容器矩阵（Oracle/达梦/MySQL/PG）完成登记与扫描；PG（`dbdlp_test`）与 MySQL（`dbdlp_test`）均 `状态=done | 表1 | 字段7 | 命中4 | 失败0`，HTML 报告 UTF-8 严格解码通过、中文脱敏正常显示（`138****8000`、`z****@example.com`、`6*****************3`）。报告产物 `reports/e2e_pg_20261114/`、`reports/e2e_mysql_20261114/`。
- 依赖新增 `github.com/go-sql-driver/mysql`、`github.com/lib/pq`（`go.mod`/`go.sum`）。

### 📚 Docs 文档更新

- `docs/01`~`docs/10` 多份修订（版本口径收敛、设计令牌内联、契约对齐等，详见各文档差异）；新增 `docs/11-前端设计复核报告.md`。
- 【文档收敛/删除】删除决策记录 `docs/decisions/ADR-001.md`、`ADR-002.md`、`ADR-003.md`、`OPEN-DECISIONS.md` 及 `docs/design-tokens.css`、`docs/design-tokens.json`（相关结论已合并/收敛至 `docs/04` 等正文，按本轮评审裁定不再单列）。

### 核验结果（可复现）

- `go build ./...`、`go vet ./...`、`go test ./...` 全绿（TEST_EXIT=0）；`gofmt -l .` 为空。

---

## [ 2026.11.14.5 ] - 0.4.2

### ✨ New Features 新增功能

- 【IT-06 单表失败不阻断】扫描编排由「全库一次跑完再统一提交」重构为「模式 → 表」分组逐表扫描（`internal/application/scan/pipeline.go`）：单表采样/识别失败只记 `failed` 断点并继续下一张表，**失败表的台账整体作废不入库**（避免重试产生重复行），台账改为**按表增量落库**（进程中断不再整批丢失）。任务状态按结果判定：有失败表 → `partial`，一张都没扫成 → `failed`，否则 `done`。
- 【失败表可重试 / 断点续扫】新增 `RetryFailed`、`RetryFailedTables`（支持 `targetIds` 定向重试「模式/表」）、`Resume`（重新枚举目标库、跳过 `done` 断点、覆盖中断后未触及的表）；`scan_checkpoint` 唯一键 `(task_id, table_meta_id, column_name)` 承载 `pending`/`failed`/`done` 三态。`port.Store` 新增 `ListCheckpoints`（返回全部断点，含 `done`），`ListPendingCheckpoints` 复用同一查询助手。
- 【接口与 CLI 接线】`POST /api/v1/tasks/{id}/retry` 由状态迁移存根改为**同步真实重扫**，响应 `{retried, newFindings, remaining, status}` 并写审计与 INFO 日志；错误按哨兵映射（`ErrTaskNotRetryable`→3001、`ErrNoFailedTable`/`ErrTargetNotFailed`→1004、其余→5000）。新增 `dbdlp retry --task` 与 `dbdlp resume --task`（均支持 `--report` 多格式、`--out`）。
- 【元数据幂等】`SaveMetadata` 改为先复用任务内已有的 `schema_meta`/`table_meta` ID，`column_meta` 走 `ON CONFLICT ... DO UPDATE`，支撑续扫补齐元数据而不撞唯一约束。
- 【内置规则补齐】新增 IPv6／MAC／域名三条内置规则与 `ipv6`／`mac`／`domain` 三个校验器（`internal/domain/rule`）：IPv6 覆盖完整 8 组／`::` 压缩／内嵌 IPv4 映射形态（`net.ParseIP` 精确判定，拒绝全压缩空地址 `::` 与双 `::`）；MAC 要求分隔符一致；域名校验标签字符集／长度／TLD 纯字母并排除 IPv4 形态。正负样本单测覆盖（负样本：双 `::`／9 组／含 `G`／5 组／混合分隔符／无 TLD 等），对应 `testdata` 预留列，复扫验证命中。
- 【HTML 审计报告八章节】`internal/infrastructure/reporter/html_report.go`（新文件，保持单文件 ≤300 行门禁）按 `docs/02` §14.1 与 `docs/04` §4 原型实现八章节 HTML 报告：扫描概况（KPI＋条形）→ 风险汇总（C1 环形 SVG＋C3 类型 TOP）→ 高/中/待复核清单 → 加密脱敏现状 → 整改建议 → 附录（规则清单＋任务记录）；风险徽章三重编码、掩码样例弱底、四级色彩语义与后端六值收敛。浏览器渲染验收通过。

### 🐛 Bug Fixes 问题修复

- 【前后端任务状态枚举错位】前端 `TaskStatus` 误把 `docs/04 §4.5` 的**设计令牌名** `--state-idle-*` / `--state-success-*` 当成接口枚举值（`idle`/`success`），而后端 `port.TaskStatus` 实际为 `pending`/`done`。后果：成功任务的进度轮询永不停止、状态徽章与筛选下拉值全部失配。已把 `web/types/api.ts` 对齐为 `pending/running/paused/done/partial/failed`，同步修正 `lib/format.ts`（标签与 `isTerminalStatus`）、`components/business/tasks.tsx`（徽章与筛选值）、`components/business/reports.tsx`（报告状态徽章）、两个 Zustand 切片的轮询终止判断（统一走 `isTerminalStatus`）。
- 【任务汇总字段名双轨导致页面静默失配】后端 `TaskSummaryView` 下发 `tableCount/columnCount/hitColumnCount/failedCount`，前端 `TaskSummary` 却读 `totalTables/totalColumns/hitColumns/failedTables`，导致「命中列恒显示 0 / 0」「失败表恒 0」「重试按钮恒禁用」「失败对象清单恒空」。已在后端补齐与原始计数同源的控制台契约字段，并在 `handleGetTask` 用 `scan_checkpoint` 真实统计 `doneTables`/`failedTables` 与 `failedObjects`（`id` 即断点键「模式/表」，可直接作为 `targetIds` 回传）；列表接口不查断点，避免 N+1。
- 【重试响应语义】前端 `retryTask` 原声明 `{ retried }` 且提示「已重新提交」，与后端真实重扫语义不符；现声明 `{retried, newFindings, remaining, status}` 并提示实际重扫表数、新增命中与剩余失败表，确认按钮文案改为「重试失败对象」。
- 【前端既有类型错误】`web/services/datasources.ts` 缺失 `requestEnvelope`/`ApiError`/`ApiErrorCode`/`ImportResult`/`ImportErrorRow` 导入，且 `normalizeImportResult` 把未知结构误断言为 `ImportErrorRow`，`tsc --noEmit` 报 18 处错误。已补齐导入并把逐行原始值按 `unknown[]` 归一化。

### 📈 Improvements 性能/体验优化

- 重试/续扫共用 `scanEnv` 装配（`env.go`）与 `datasourceConfig`/`splitTableKey`（`datasource.go`），消除重复代码并满足单文件 ≤300 行门禁；删除被取代的 `failed.go`（事后过滤方案）。
- 新增 `internal/application/scan/retry_test.go`（3 用例：单表失败不阻断且可重试、指定对象重试不重跑成功表、续扫跳过已完成表）与 `internal/interfaces/http/task_retry_test.go`（2 用例：部分失败→修复→定向重试→done 且台账两表各一条无明文；404/1004、401/1002、409/3001 错误码）。后者额外断言控制台契约字段与 `targetIds` 闭环。
- CLI 端到端脚本 `.tmp/e2e_retry.py` 走通 `init → datasource add → scan → 三格式报告 → retry/resume`，台账 2 条、断点全 `done`、任务 `done`。
- 【CLI 任务审计补齐（DEF-01 收尾）】`internal/application/scan/audit.go`：用例层可选审计主体（`WithAuditActor("cli")`，HTTP 形态保持空串由 handler 留痕避免双写）；`Run/RunConfig` 成功/失败（含报告导出失败分支）、`RetryFailedTables`、`Resume` 统一记 `task.start`/`task.retry`/`task.resume`，detail 含状态/表数/命中数与重扫统计；真机验证 CLI 扫描审计留痕。至此 datasource 与 scan 两条 CLI 链路的审计缺口全部关闭。
- 【限速与低峰执行落地】`internal/application/scan/scheduling.go`（新文件）：批次间歇 `batch_interval_ms` 在采样循环批间生效（`paceBatch`，ctx 可取消）；低峰窗口 `low_peak_window` 由编排消费——窗口外暂停采样查询并轮询等待（`waitLowPeak`，支持跨午夜窗口，非法/空窗口视为不限）；`assembly` 经 `WithScheduling` 注入。`inLowPeakWindow`／`parseHM` 单测覆盖跨午夜与边界。

### 📚 Docs 文档更新

- `.tmp/gate05_check.py`（临时校验脚本，非交付物）按正确口径复核 GATE-05：单文件代码行 ≤300、入口 <100、domain/application/interfaces 依赖方向。

### 核验结果（可复现）

- `go build ./...`、`go vet ./...`、`go test ./...` 全绿（含 `internal/interfaces/http` 与 `internal/application/scan` 定向复跑 `-count=1`）；`gofmt -l .` 为空。
- `npx tsc --noEmit` 通过；`npm run build`（Next.js 16.4.6 / Turbopack）编译成功，16 个静态页面全部生成。
- GATE-05：最大单文件 274 代码行（`internal/interfaces/http/views.go`）、`cmd/dbdlp/main.go` 32 代码行、分层依赖方向检查通过。

### 已知未实现／如实标注

- `skippedTables` 本期固定返回 0：后端尚未统计 `excludeTables`/`excludeColumns` 过滤掉的表数，UI 保留该字段但数值不代表真实跳过量。
- `GET /datasources/{id}/metadata?refresh=true` 仍读上次扫描元数据（缺应用层 `CollectMetadata`）；`POST /tasks` 的 `sampleRows/batchSize/concurrency` 仍仅校验未生效（审计已注明「本次未生效」）；`pause` 仍为状态迁移（无执行体中断钩子，`resume` 已能按表续扫）；前端 `Dialect` 枚举（`dm`/`postgresql`/`kingbase`）与后端产品方言（`dameng`/`postgres`/`opengauss`）仍有偏差。
- HTTP 端到端脚本因 API 只接受 5 种产品方言、SQLite 目标适配器属测试专用，创建数据源处被 1001 拒绝；HTTP 成功路径改由 Go 测试覆盖。

---

## [ 2026.11.14.4 ] - 0.4.1

### ✨ New Features 新增功能

- 【端到端验收】按 `docs/03` §12 锁定流程完成 **Spec 12 第 1~8 步 API 主链**真机走通（serve → 登录 → API 建源 → multipart YAML 导入部分成功 → API 扫描+进度轮询 → 台账 → API 报告导出+审计 → 日志/页面复核），MVP（M1）交付判据全部达成；新增 `docs/10-端到端验证测试报告.md`（15 项测试矩阵、缺陷清单与处理状态）。
- 【报告原型】新增 `docs/prototypes/report-html-prototype.html`：按 `docs/04` §4 设计规格与 `docs/02` §14.1 八章节契约制作的 **HTML 审计报告输出原型**（自包含零依赖，真实扫描脱敏数据填充）——①扫描概况（KPI＋C2 识别率）②风险汇总（C1 环形＋C3 类型 TOP，图例含数量占比）③④高/中风险清单 ⑤待复核 ⑥加密脱敏现状（掩码规则表＋存储形态）⑦整改建议 ⑧附录（规则清单 13 条＋任务记录）；风险徽章三重编码（色块＋图标＋中文）、掩码样例 `--sample-*` 等宽弱底、数据源 IP 脱敏 `*.*.10.180`、打印分页样式，供评审后照原型补齐 `reporter` 八章节实现。视觉验收通过（四区段逐页核查）。

### 🐛 Bug Fixes 问题修复

- 【CLI 审计缺失（DEF-01）】`datasource add/test/import` 原不写 `audit_log`（`AppendAudit` 仅 HTTP 层调用），纯 CLI 部署形态下数据源操作不可审计——docs/06 契约要求 CLI 同构留痕。已在 `application/datasource` 补 `audit` 助手：创建成功记 `datasource.create/success`、门禁拒绝记 `datasource.test/failed`（含中文原因）、导入记 `datasource.import`（partial 语义＋失败行明细）；actor=`cli`、审计写入失败仅记 WARN 不影响主流程。真机验证成功/失败双路径均留痕。
- 【负样本池误判高风险（DEF-03，EV-03/EV-04 违约）】列级聚合以「任一 hit 过校验」置 `VerifyPassed=true`，负样本池中 3 个碰巧通过校验器的纯数字串（订单号过 Luhn／全 0 卡号）把整列抬为 `high`，掩盖列内大量校验未过的格式命中——违反 EV-03「NG-01~06 判高风险数必须 0」。`domain/aggregator` 的 `ClassifyRisk` high 分支收紧为「校验过 **且** 列名/注释吻合」（对齐 §14.4 置信度维度），校验过但缺上下文吻合降为 `medium` 交人工确认；列风险为 `pending_review` 时回写 `ReviewStatus=pending_review`（EV-04 分流）。复扫验证：NG 池 high→medium，全库 high 字段 13→11 且全部列名吻合。
- 【样例规则 bytescan 自相矛盾（DEF-02）】`configs/rules.yaml` 的 `CONTRACT_NO` 正则实际匹配 18 字符而 `bytescan.min_len/max_len=16`，18 字符值被字节扫描预过滤致自定义规则静默不命中；修正为 18 并经正负样本复扫验证。
- 【命中率超 100%（DEF-04）】同一采样值命中多条规则（如 18 位数字串同命中身份证/银行卡/信用代码）时 `HitRatio = len(hits)/sampleTotal` 可达 280%，违反 docs/04 §4.3 口径；`domain/aggregator` 按采样行数封顶 100%，`命中/样本` 列保留多类型命中明细数语义，复扫验证超 100% 字段为 0。

### 📈 Improvements 性能/体验优化

- 【复核分流可验证】聚合器新增 `pending_review` → `ReviewStatus` 回写链路（单测 `TestAggregatePendingReview` 覆盖），复核 API/台账/报告可按 `verify_passed=false` 过滤格式命中，M2「误报复核」闭环的数据基础补齐。

### 📚 Docs 文档更新

- `docs/10-端到端验证测试报告.md` 缺陷状态更新（DEF-01/02/03 全部关闭、OBS-01/02 留痕）；`testdata/README.md` 数据源信息与核验结论维持同步。
- 新增 `archify/architecture-dbdlp-20261114-112500/dbdlp-architecture.html`：**项目架构总览图**（Archify 可探索 HTML，深/浅主题、动效路由、搜索/透镜/导出）——四层 DDD 依赖倒置拓扑、扫描主旅程、只读防线安全边界、crypto/store/reporter 分支与三张要点卡片；validate/deliver/check/browser-check 四门禁通过，感知验收通过，候选与回执留痕于 `.archify/`。

---

## [ 2026.11.14.3 ] - 0.4.0

### ✨ New Features 新增功能

- 【测试数据集】新增 `testdata/`（Oracle／达梦双版本 SQL，可重复执行、幂等清理）：自研测试集 8 表——客户（混合正负样本行 5/10/15/20）、人员（语义类+中低置信类）、企业、网络（含 `127.0.0.1` 脱敏保留场景）、出行（新能源车牌）、CLOB 文本边界（JSON 内嵌／超长截断／中文上下文／空值族）、通用负样本池（NG-01～NG-06 逐行标注）、千行分页大表（`CONNECT BY` 生成，验证主键分页/断点续扫）；正样本校验位均按 `internal/domain/rule/verifier.go` 同款算法生成并独立复核（身份证加权模11、Luhn、信用代码 GB32100）。
- 【openDLP 来源测试集】引入 [hitsz-ids/openDLP](https://github.com/hitsz-ids/openDLP)（Apache-2.0）测试数据并转换落库：长表 `T_DBDLP_TEST_OPENDLP_PAIRS`（14 类 × 500 对正负样本，14000 行，按类轮转交错——前 28 行即覆盖全部类型正负）、宽表 `T_DBDLP_TEST_OPENDLP_WIDE`（17 列综合基准 1000 行，源列 `DATE` 因 Oracle 保留字改 SQL 列名 `SAMPLE_DATE`）；附转换器 `testdata/tools/opendlp_to_sql.py`（参数可调、支持全量再生）。
- 【e2e 数据源登记】`ORA-E2E-TEST`（oracle/XE）与 `DM-E2E-TEST`（dameng/5236）两数据源经连接测试后加密落库，扫描模式统一为专用业务用户 `DBDLP_TEST`（测试表由此前 SYSTEM/SYSDBA 迁入——扫描器按设计强制排除系统模式，`include-schemas` 不覆盖）。

### 🐛 Bug Fixes 问题修复

- 【Oracle 驱动占位符】`internal/infrastructure/datasource/oracle.go` 全部绑定参数误用 `?`（go-ora 需 `:N`），`ListColumns`／`TableStats` 触发 `ORA-00911: invalid character`——连接测试仅 Ping 未暴露；`Placeholder(i)` 同步修正为 `:N` 对齐接口契约。e2e 真机暴露后修复。
- 【Oracle 11g 分页兼容】采样分页原用 12c 语法 `FETCH FIRST n ROWS ONLY`（11g 报 `ORA-00933`），改为 ROWNUM 三明治分页；同时修正行号别名 `__RN` 未加引号（未加引号标识符须字母开头，`ORA-00911`）。修复后 11g 全表扫描通过。
- 【测试集数据缺陷】`T_DBDLP_TEST_NETWORK` 行 8 补 `127.0.0.1`（README 已声明脱敏保留场景但数据缺失）；openDLP 宽表 `DATE` 列名撞 Oracle 保留字（建表 `ORA-00904` 连锁失败），转换器加 `WIDE_SQL_NAMES` 映射改为 `SAMPLE_DATE`。
- 【达梦脚本编码】实测确认达梦 `disql` 读脚本文件固定按 GB18030 解码后再转服务端字符集（UTF-8 实例上装载 UTF-8 脚本致中文双重编码乱码，100 处 `[-2007]`/`[-70037]`），达梦版脚本改为 **GB18030 编码交付**并在头部注明，转换器同步输出 GB18030。

### 📈 Improvements 性能/体验优化

- 【端到端扫描核验】e2e 环境（Oracle 11.2.0.4 EE + 达梦 DM8 容器）完成「装载 → 登记 → 扫描 → 报告 → 核验」闭环：两库各 10 表／66 字段／命中字段 28，**逐字段结果完全一致**（交叉验证）。正样本召回符合设计（混合列负样本行精确不命中 16/20，千行表全命中 20/20）；报告脱敏合规（`139****0001`／`110101********1006`／`*.*.10.3`，`127.0.0.1` 原样保留）；对照列（MEMO/REMARK/ORDER_NO 等）零误报。
- 【边界暴露】负样本池命中明细定位三项引擎待迭代点（测试集价值留痕）：① 校验未过的仅格式命中未进 `pending_review` 分流（EV-04 口径差距）；② 纯数字串与信用代码字符集重叠（`202611140000123456` 碰巧过模31校验被判 high，需字段上下文降误报）；③ openDLP 手机号变形样本（`+86`/分隔符）整串正则仅命中 4/20（RS-07/BD-03 预期差距）。

### 📚 Docs 文档更新

- 新增 `testdata/README.md`：执行方式（Oracle sqlplus／达梦 disql 及 **GB18030 编码要求**）、8 张自研表逐列期望识别结果对照表（对齐 docs/07 RS/NG/BD 编号）、验收检查清单（EV-02/03/04、IT-03、脱敏特例）、openDLP 测试集类型映射与全量再生方法、e2e 数据源信息（IP 按脱敏策略写为 `*.*.10.180`，口令仅指向容器环境变量不落盘）与扫描核验结论。

---

## [ 2026.11.14.2 ] - 0.3.0

### ✨ New Features 新增功能

- 【日志系统】落地 `internal/infrastructure/logging`（`redact.go`／`writer.go`／`logging.go`），对齐 `AGENTS.md` §日志系统：五级（TRACE/DEBUG/INFO/WARN/ERROR，默认 INFO）、时间戳 `YYYY-MM-DD HH:MM:SS.SSS`、格式 `时间戳  级别  trace_id  PID  模块:行号 - 内容`、文件落 `项目根目录/logs/`、按日轮转、保留 32 天自动清理、文件名 `dbdlp-YYYYMMDD.log`、UTF-8 中文。脱敏层按敏感键（password/token/secret/dsn/cookie/口令/密码…）整体替换为 `******`，自由文本按身份证 → 手机号 → 银行卡 → IPv4 顺序掩码。应用层（scan／datasource／cli）全面注入 `port.Logger`；测试替身按 `docs/07` §1.3 放 `internal/application/testing`（`NopLogger`），不污染 domain。
- 【HTTP API】落地 `internal/interfaces/http`，**32 个端点与 `docs/02` §13 逐条对齐（零缺失零多余）**：统一响应 `{code,data,message}`、分页 `{items,total,page,limit,hasMore}`、Bearer 鉴权（`POST /api/v1/auth/login` 除外）、bcrypt 口令校验与连续失败锁定、会话只存 token 的 sha256 散列、数据源响应 `password` 恒为 `******`、`GET /api/v1/config` 只回显五键且不含密钥/DSN、批量导入逐条连接测试＋部分成功、导入模板下载、审计留痕、`/api/v1/*` 优先于静态资源的 SPA 回落。
- 【Web 控制台】落地 `web/`（Next.js 16 App Router 静态导出 → `web/out`，`trailingSlash: true` 与 Go 托管逻辑对齐）：14 个路由页（总览／数据源列表·新建·编辑·导入／任务列表·详情／字段台账·明细／报告列表·预览／规则／配置／登录），统一 API 封装层（token 只存 sessionStorage，统一抛 `ApiError`），状态层用 Zustand，图表用 ECharts，表格用 TanStack Table，样式走 `docs/design-tokens.css` 的 311 个令牌变量。Go 进程同端口托管前端，无独立 Node 服务、无跨域配置。
- 【CLI】新增 `dbdlp serve` 子命令：启动 HTTP API 并托管前端静态资源，`--listen`／`--static-dir` 可覆盖，SIGINT/SIGTERM 优雅停机（15s 超时）。新增控制台管理员引导：`DBDLP_ADMIN_USER`／`DBDLP_ADMIN_PASSWORD` 环境变量首次创建 bcrypt 账号，账号已存在不覆盖口令，口令不落配置不进日志。
- 【规则加载】`internal/domain/rule/loader.go` 改为真正的 YAML 解析，补齐 `docs/02` §6.3 定义但此前缺失的语义：`globals.default_threshold`（缺省阈值）、`globals.disabled_rules`（禁用≠删除，仍进规则快照）、YAML 规则与内置同 `rule_id` 时覆盖内置定义（本文件内 `rule_id` 重复仍拒绝启动）；`rule_version` 摘要扩展为覆盖文件声明版本与规则全字段（含 bytescan 参数）。新增 `configs/rules.yaml` 样例（内置覆盖 + EMPLOYEE_NO／CONTRACT_NO／CUSTOMER_NO 三类自定义）与 `internal/domain/rule/loader_test.go`。
- 【配置】新增根目录 `dbdlp.toml` 全字段样例（`DisallowUnknownFields` 校验通过）。

### 🐛 Bug Fixes 问题修复

- 【规则加载器误用格式】`rules.yaml` 原用 `toml.Unmarshal` ＋ `toml:` 标签解析，与文档锁定的 YAML 格式矛盾——自定义规则静默不生效、`globals` 语义完全无法配置。已改为 `gopkg.in/yaml.v3` ＋ `yaml:` 标签。
- 【报告导出静默失败】`--report json,html,excel` 原把整串当单一格式传给 `ReportFormat`（不支持多格式），且 `exportReport` 把错误直接吞掉且不记日志——扫描显示「完成」、台账入库，但报告目录里一个文件都没有，成功信号与交付物完全脱节。已改为按逗号拆分逐个导出、失败记 ERROR 并向上返回错误，CLI 仍打印任务 ID 不丢失；`report` 子命令同步支持多格式。
- 【日志过度脱敏】银行卡正则 `\b\d{16,19}\b` 把系统长数字标识（数据源 ID／任务 ID／流水号）当成银行卡掩码，日志里 ID 变成 `1*****************0-...`，排障信息尽失。改为「先候选再验 Luhn」：只有 Luhn 校验位通过的 16~19 位数字才按银行卡脱敏（非 Luhn 有效者视为系统标识原样保留）。
- 【配置目录相对路径】`--config` 指向其他目录时，存储与报告目录原先仍写到进程 CWD；现统一按配置目录解析。

### 📈 Improvements 性能/体验优化

- 【架构门禁 GATE-05 修复】拆分 3 个超 300 行的文件：`internal/domain/port` 拆为 `port.go`（端口接口，199 行）＋ `values.go`（值类型，207 行）；`internal/infrastructure/store/methods.go`（479 行）拆为 `datasources.go`／`tasks.go`／`findings.go`／`sessions.go`；`internal/application/scan/service.go`（362 行）拆为 `service.go`／`sampling.go`／`report.go`。入口 `cmd/dbdlp/main.go` 由 184 行降至 39 行，组合根迁至 `cmd/dbdlp/assembly.go`（满足「入口 < 100 行」）。拆分后 `gofmt -l` 为空、`go build`／`go vet`／`go test ./...` 全绿、CLI 端到端回归通过。
- 【契约审计】新增三项自动化核对并留痕：① 文档 §13 端点表 ↔ 实际注册路由 **32/32 完全对齐**；② 前端服务层 21 个调用点 **100% 命中**后端路由、缺失 0；③ 前端 P0 红线扫描（emoji 0、硬编码色值 0、渐变 0、令牌经 `globals.css` 接入）。
- 【安全验证】原始 socket 绕过客户端 URL 归一化，对 8 种目录穿越向量（字面 `..`、URL 编码、反斜杠、`....//` 等）实测**零泄露**：字面 `..` 被 Go `ServeMux` 以 307 规范化重定向，编码变体返回 404。

### 🔧 Dependencies 依赖更新

- `gopkg.in/yaml.v3` 由间接依赖转为直接依赖（规则加载器改用 YAML 解析）。
- 本地 `goimports` 版本过旧，无法解析泛型语法（`Page[T any]`），在本仓库不可用；改用 `gofmt` ＋ 按标识符引用精确计算导入的脚本。

### 📚 Docs 文档更新

- 文档体系不变；本条记录代码实施阶段的第二批落地范围，以及对文档契约的三处实现取舍（规则加载器的 YAML 覆盖语义、报告多格式、入口文件拆分）。

---

## [ 2026.11.14.1 ] - 0.2.0

### ✨ New Features 新增功能

- 【工程骨架】按 `AGENTS.md` 四层 DDD ＋ clean architecture 落地 Go 工程：`internal/domain`（port／mask／rule／detector／aggregator）、`internal/application`（scan／datasource 用例）、`internal/infrastructure`（config／crypto／datasource／store／reporter）、`internal/interfaces/cli`（cobra），入口 `cmd/dbdlp`。
- 【领域契约】`internal/domain/port` 定义全部端口与值类型：`Driver`／`ReadOnlyConn`／`Rows`／`Store`／`Detector`／`Aggregator`／`Reporter`／`Cipher`／`KeyStore`，无循环依赖。
- 【识别引擎】自研四层流水线（字节扫描 → 正则 → 校验器 → 自定义规则）：内置 10 条规则（手机号／身份证／银行卡／统一社会信用代码／邮箱／IPv4／护照／车牌／邮编／固话），校验器含身份证 GB11643 与 USCC GB32100 模 31 校验、银行卡 Luhn。
- 【加解密】AES-256-GCM 与 SM4-GCM 双算法，密文格式 `ENC(base64([1B 算法标签][12B nonce][密文][16B tag]))`；密钥 32 字节存 `.dbdlp/key`（0600），失败即中止。SM4 改用 `emmansun/gmsm` 并以国标 GB/T 32907 向量校验。
- 【多数据源】Oracle（`sijms/go-ora/v2`）、达梦（`gitee.com/chunanyong/dm`）只读适配器，统一元数据 SQL 与主键范围分页（无 OFFSET）；另附测试用 SQLite 目标适配器。
- 【持久化】SQLite（`modernc.org/sqlite`，纯 Go 无 CGO）落 14 张表 DDL；数据源凭据以 `ENC()` 密文入库，报告与台账只存脱敏样例。
- 【报告】JSON／HTML／Excel 三格式导出（`excelize/v2`），风险分布与敏感字段台账同源，**报告只含掩码样例，不含明文原值**。
- 【CLI】`dbdlp init`（生成密钥）、`datasource add|test|import`（连接测试前置门禁、批量导入部分成功）、`scan`（元数据 → 采样 → 识别 → 聚合 → 台账 → 报告）、`report`（基于台账重导出）。

### 🐛 Bug Fixes  问题修复

- 【只读守卫】`scanToStrings` 原以 `maxTextLen=0` 表示元数据查询，导致所有元数据字符串被截断为空串，表名退化为 `""` 后 `PRAGMA table_info('')` 无返回，元数据链路整体失效。改为 `maxTextLen<=0` 表示不截断。
- 【只读守卫】允许 `PRAGMA` 前缀（仅 SQLite 元数据用；写/DDL 关键字与分号多语句拦截不变）。
- 【台账语义】扫描编排改为仅对「检出敏感数据」的字段记入台账，无命中列不再产生空台账项。
- 【幂等性】`SaveRuleSnapshot` 改为 `ON CONFLICT(rule_version,rule_id)` upsert，同一规则版本可被多次任务快照；`regex_digest` 改存 sha256 摘要，对齐 DDL 列语义。

### 📈 Improvements 性能/体验优化

- 【安全】连接测试前置门禁：连通性校验未通过的数据源一律不落库（已由用例覆盖）；CLI 报告与台账经实测确认不含明文手机号原值。
- 【可验证性】新增端到端引擎用例（SQLite 目标库 → 采样 → 识别 → 聚合 → 台账 → Excel/JSON 报告），断言命中率、风险等级、置信度与脱敏一致性。
- 【P0 门禁整改】CLI 批量导入结果标记由 `✓/✗` 改为 `[OK]/[FAIL]`（规避中文 Windows GBK 终端乱码）；HTML 报告色值由散落字面量收敛为 `colText`／`colMuted`／`colBorder`／`colHeadBG`／`colHighRisk`／`colPillBG` 命名常量，便于后续与 `docs/04` 设计令牌对齐。全量 Go 源码 emoji 扫描结果为 0。
- 【代码规范】全量 `gofmt -w` 归一，`gofmt -l` 输出为空。

### 🔧 Dependencies 依赖更新

- 引入：`spf13/cobra`、`pelletier/go-toml/v2`、`modernc.org/sqlite`、`xuri/excelize/v2`、`emmansun/gmsm`、`sijms/go-ora/v2`、`gitee.com/chunanyong/dm`。
- 工具链：Go 1.26.0（`go.mod` 声明 `go 1.26.0`）。

### 📚 Docs 文档更新

- 文档体系不变；本条记录文档契约向代码的首批落地范围与偏差（仅规则快照列语义、SQLite 目标适配器两处）。

---

## [ 2026.11.13.5 ] - 0.1.5

### 📚 Docs 文档更新

- 【文档二次去冗余】在 2026.11.13.4 整体精简基础上，进一步清理三类残留：① 纠偏叙事（01 §0.2「相对 v1.0 关键纠正」折叠为结论、§12.1 压为精简表；02/06 文件头纠偏长尾收为版本基线一句；ADR-001/003 后果中回扣「v1.0 偏差」句删除——ADR Background 决策理由保留）；② 反复交叉引用复述（07 §10.1/§10.2 章节枚举大表压为 2-3 句上游依据；04 §0 配套文档列章指针压缩；06 §0.2/§8.6、02 §23 参考依据长表压缩；OPEN-DECISIONS 溯源标注精简为短注）；③ 自查清单重复（06 §8.4 施工自检清单改为指向 02 §21/07 §10.3 的短指针；09 §0.4 团队 P0 自检删表改为引用 04 §0.5、前端离线自查 3 处合并为 1 处）。
- 净减约 41 行；强校验基线四项、U-03/U-01 关闭口径、端点 32/33 争议、所有锁定数字/版本/路径/DDL/接口签名/测试编号均原样保留，未触碰 AGENTS.md/references/。

## [ 2026.11.13.4 ] - 0.1.4

### 📚 Docs 文档更新

- 【文档集精简】以 `AGENTS.md` 为唯一基准，对 `docs/` 下 12 份文档做"保留施工级实质、删除冗余"的精简：删 v1.0/v2.0 纠偏长叙事、重复交叉引用复述、冗长自检/待验证清单与命令注释；保留全部锁定表格（驱动/方言差异、dbdlp.toml 字段表、14 张表 DDL、Go 接口签名、端点清单、测试编号 UT/IT/ST/EP/AC/RS）、代码块、SQL、已验证结论（U-03/U-01 已关闭）与四项强校验基线（默认 INFO、`项目根目录/logs/`、格式串、保留 32 天）。
- 影响文档 01/02/03/04/05/06/07/08/09 + ADR-001/002/003 + OPEN-DECISIONS；总行数约 9060 → 7090（整体精简约 22%）。端点 32/33 争议、DIFF-01 批量导入语义、跨文档强校验基线一致性均原样保留，未为凑篇幅牺牲施工级内容（锁定表格构成篇幅硬下限）。

## [ 2026.11.13.3 ] - 0.1.3

### 📚 Docs 文档更新

- 【U-03 真机验证关闭】在 `root@192.168.10.180` 数据库容器上以只读方式完成 U-03 三方方言元数据字典验证，U-03 正式关闭（此前 Oracle／达梦已于同环境验证，本期补齐 openGauss）：
  - Oracle（`e2e-oracle` 11.2.0.4-ee）：`ALL_TABLES`／`ALL_TAB_COLUMNS`／`ALL_COL_COMMENTS`／`ALL_TAB_COMMENTS` 全部可查，`ALL_TAB_COLUMNS` 实测 91138 行。
  - 达梦（`e2e-dm8` DM8）：系统模式实测仅 `SYS`／`SYSDBA`／`SYSAUDITOR`／`SYSSSO` 四项为用户级（`DMHR`／`CTISYS` 未创建为数据库用户，属可选示例／特定版模式）；`SYS.SYSCOLCYT`／`SYSCOLUMNCOMMENTS`／`SYSCOLUMNS` 均存在。
  - openGauss（`e2e-gauss` openGauss 6.0.0）：复用 PostgreSQL 兼容 `information_schema.columns`（实测 5911 行）／`information_schema.tables`（494 行）／`pg_catalog.pg_class`（133 行），`LIMIT n` 分页验证通过；系统模式实测 16 个（`public` 为用户默认模式不排查，其余 15 个须排除：`pg_catalog`／`information_schema`／`pg_toast`／`blockchain`／`coverage`／`cstore`／`db4ai`／`dbe_perf`／`dbe_pldebugger`／`dbe_pldeveloper`／`dbe_sql_util`／`gaussdb`／`pkg_service`／`snapshot`／`sqladvisor`）。
- 影响文档 02／05／06／07／08／09／ADR-001／ADR-002：U-03 表述由「已降级建议项」统一更新为「已关闭（Oracle／达梦／openGauss 真机验证通过）」；02 第 5.3 节方言差异表与 §5.3.1 元数据 SQL 基线据实测增补 openGauss 字段字典、系统模式排除清单与分页语法。
- 注：原 2026.11.13.3～.9 的细粒度迭代条目在文档体系收敛时并入里程碑视图，U-03 相关结论由本条覆盖；细节见各文档正文与 `.workbuddy/memory/2026-11-13.md`。

## [ 2026.11.13.2 ] - 0.1.2

### 📚 Docs 文档更新

- 【配置契约收敛】经用户裁定对齐 `AGENTS.md` 项目总纲：配置目录与密钥文件命名统一为 `.dbdlp`（密钥文件 `.dbdlp/key`，保留 `0600` 权限与 `--config-dir` ＞ 项目根 `./.dbdlp` ＞ 用户主目录 `~/.dbdlp` 查找顺序）；运行配置文件由 `dbcli.toml` 更名为 `dbdlp.toml`（仅文件名变更，`config_dir` 键与 `--config-dir` 通用名保留不动）。
- 【数据源配置移除文件化】数据源配置文件移除，资产数据源统一持久化到后端存储库 `data_source` 表（支持增删改查与 Excel／YAML 批量导入），命令行／TUI 通过控制台 API 或 CLI 子命令写入该表；密钥文件 `.dbdlp/key` 仍外置保留（凭据以 `ENC()` 密文入库，密钥与密文不同库）。
- 【文档同步】影响文档 `02`／`03`／`06`／`07`／`09` 与 `OPEN-DECISIONS.md`（路径命名分歧未决项翻 `RESOLVED`）；`configs/rules.yaml` 路径保持不变。



-------

## [ 2026.11.13.1 ] - 0.1.1

### ⚠️ Breaking Changes  破坏性变更

- 【文档体系】废弃旧「A 路线 —— 达梦单库 ＋ 内嵌 GoDLP 软件开发工具包」方案：`docs/01-项目产品说明书PRD.md` 与 `docs/02-架构设计文档.md` 全文重写为 v2.0 已确认基线，改以 `AGENTS.md` 项目总纲为唯一基准。
- 【技术路线】识别引擎改为自研四层流水线（字节扫描器 → 正则规则 → 校验规则 → 自定义 YAML 规则），godlp 降级为设计参考、零依赖；数据源改为统一抽象，Oracle 与达梦为首批实现。
- 【运行形态】本期纳入网页控制台（按总纲锁定的前端技术栈），资产数据源配置写入后端存储数据库并支持增删改查与 excel/yaml 批量导入，不再停留在文件配置。

### ✨ New Features 新增功能

- 【文档集】新增 `03-规格契约Spec.md`、`05-敏感识别规则与算法规格.md`、`06-数据源接入与配置管理手册.md`、`07-测试设计与验收规格.md`、`08-开发计划与任务拆解.md`、`09-部署运维与安全手册.md`，形成从需求到开工的闭环。
- 【前端】新增 `04-前端控制台与报告设计规格.md`（13 个页面）、`design-tokens.json` 与 `design-tokens.css`（机器可读设计令牌，浅色主题）。
- 【决策留痕】新增 `docs/decisions/ADR-001～003`（MADR 格式）与 `docs/decisions/OPEN-DECISIONS.md`（未决登记册，9 未决 + 1 已决）。
- 【记忆通道】新增 `.workbuddy/memory/pitfalls.jsonl`，落 1 条已验证的契约类踩坑记录，并在规格契约第 11 章内嵌已知坑。

### 🐛 Bug Fixes  问题修复

- 【文档】修复旧架构文档第 5 行失效互引（《达梦敏感扫描平台-PRD.md》与实际文件名不符）。
- 【文档】关闭旧版两份文档共 10 条悬空的「待确认事项」，能按总纲定调的给出结论，其余转入未决登记册并写明阻塞与关闭条件。
- 【配置契约】修正产品需求文档日志默认级别 `INFO → ERROR`、日志目录由 `data/` 移出至 `项目根目录/logs/`，补齐日志行格式串，消除三处「待锁定格式」占位，并同步 U8 状态为已关闭。
- 【第三方接口】证伪旧架构文档第 1.4 节 godlp `Close() error` 与真实签名不符；全部第三方库签名改为联网核实后写入「第三方库核实结论表」，未核实的标注「待验证」。
- 【图标版本】裁定 `lucide-react` 由 1.69.0 统一到 **1.72.0**（npm 实时版本＋包内类型声明核验），并锁定 v1 canonical 图标名，避免 0.x 旧别名失效。

### 📈 Improvements 性能/体验优化

- 【可施工性】全部文档提升到可施工级：含接口签名、14 张表完整 DDL、32 条端点清单、配置字段表、规则定义、EARS 验收标准与端到端验证命令。
- 【一致性】建立跨文档强校验基线（默认 ERROR、`项目根目录/logs/`、日志格式串、保留 32 天），在 01／02／03／09 文档锁定，并由 07 文档落持久回归用例。
- 【合规】明确全程只读、每列默认 20 行抽样、主键分页、分批限速低峰执行、报告只放掩码样例、IPv4 特殊脱敏规则与日志脱敏口径。
- 【质量门禁】建立 P0 规则扫描（禁 emoji 功能图标、禁紫粉渐变、禁硬编码色值）、代码组织门禁与 RoleVerdict 结构化裁决流程。

### 📚 Docs 文档更新

- 重写 `01-项目产品说明书PRD.md`（706 行）与 `02-架构设计文档.md`（1754 行，23 章），去掉「草案／待评审」与「部分内容由人工智能生成」注脚。
- 新增 `08-开发计划与任务拆解.md`：3 个里程碑、16 项工作分解、依赖关键路径、质量门禁、未决项影响与完成定义。
- 补齐文档集索引与互引，统一 `docs/` 目录顺序标号中文命名。

### 🔧 Dependencies 依赖更新

- 锁定并记录：Go 1.25.10+、Oracle `sijms/go-ora/v2`、达梦 `gitee.com/chunanyong/dm`、`modernc.org/sqlite`、`BurntSushi/toml`、TypeScript 7.0+、Next.js 16.2+ App Router、React 19.2+、ECharts 6.0.0、`@tanstack/react-table` 8.21.3、`lucide-react@1.72.0`。
- 标注待验证：`openGauss` 驱动、国密 GCM-SIV 导出签名、excelize 与 Go 最低版本 tag、Zustand 精确版本；Go 工具链不因依赖提升到 1.26。

### 🗑 Deprecated 废弃功能

- 废弃「内嵌 GoDLP 引擎」与「仅达梦 DM8 单库」的旧路线描述。
- 废弃旧版三份 YAML 配置（`configs/instances.yaml`／`scan.yaml`／`rules.yaml`）作为统一入口的做法，改为 `dbdlp.toml`（命令行 ＞ 配置文件 ＞ 默认值）。

---

### 待用户裁定

1. 架构文档第 13.2 节端点表格按行数统计为 32 条，架构师回传口径为 33 条，已列入规格契约门禁核对项。

---

