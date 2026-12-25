# dbdlp — 数据库敏感数据发现平台

只读模式的数据库敏感数据扫描与识别工具（CLI / Web 控制台），不侵入业务库，构建「采集 → 识别 → 台账 → 报告」的合规闭环。

[![Go](https://img.shields.io/badge/Go-1.26-00ADD8)](https://go.dev) [![Next.js](https://img.shields.io/badge/Next.js-16-black)](https://nextjs.org) [![Version](https://img.shields.io/badge/version-2026.12.24.6-blue)](CHANGELOG.md)

仓库：GitHub [bliubiu/dbdlp](https://github.com/bliubiu/dbdlp) ｜ Gitee [bliub/dbdlp](https://gitee.com/bliub/dbdlp)

## 功能特性

- **多数据源只读接入**：Oracle（`sijms/go-ora`）、达梦 DM8（`chunanyong/dm`）、MySQL（`go-sql-driver/mysql`）、PostgreSQL（`pgx v5`）、SQLite（目标方言，用于测试与本地验证）。只读三防线：只读账号 + `ReadOnlyConn`（无 Exec）+ SQL 白名单守卫（占位符绑定，禁拼接）。
- **敏感识别引擎**（自研四层流水线）：字节扫描 → 正则 → 校验器 → 自定义 YAML 规则。内置 16 类规则（身份证 / 手机号 / 银行卡 / 统一社会信用代码 / 邮箱 / IPv4 / IPv6 / MAC / 护照 / 车牌 / 邮编 / 固话 / 姓名 / 公司名 / 地址 / 域名）＋ 12 种校验器（加权模11、Luhn、GB32100 模31、域名/邮箱/IPv4/IPv6/MAC 等）；支持不改代码新增企业自定义规则并单独启停；字段级入账门槛（聚合命中率低于 95% 视为列内噪声，不进台账）。
- **扫描调度**：每列默认 20 行主键范围分页抽样（无深偏移 `OFFSET`）、checkpoint 断点续扫、单表失败不阻断、失败重试（`retry`）、断点续跑（`resume`）、批次限速与低峰窗口。
- **风险分级与复核**：高风险须「校验通过＋列名吻合」；仅格式命中进 `pending_review` 人工复核；置信度三级（高/中/低）；复核三结论（确认敏感 / 误报 / 待确认），台账支持行内快捷改判与服务端白名单排序。
- **报告**：Excel 两 Sheet（概览 / 字段台账，`excelize`）/ HTML 八章节审计报告（结论先行：扫描概况、风险汇总、高/中/待复核字段、加密脱敏现状、整改建议、附录）/ JSON 明细；Web 端报告预览与下载同源（`reports/{id}/preview` 返回报告原文）；**三处脱敏缺一不可**——SQL 字面量、运行日志、报告文件；`127.0.0.1`/`localhost` 保留完整。
- **任务与报告管理**：扫描任务删除（级联清理元数据、台账、命中、复核、断点与磁盘报告）、报告删除（清理产物并回收磁盘文件）、报告重新导出。
- **安全**：数据源凭据 `ENC(base64)` 加密落库（AES-256-GCM 主选 / SM4-GCM-SIV 国密，算法标签自动路由），密钥 32 字节存 `.dbdlp/key`（0600）；控制台 bcrypt 登录、连续失败锁定、操作审计留痕；任务完成 Webhook 通知（默认关闭，按需开启）。
- **Web 控制台**：Next.js 16 App Router 静态导出，Go 进程同端口托管；15 个路由页面——登录 / 改密 / 总览 / 数据源（列表 / 新增 / 编辑 / 导入）/ 任务（列表 / 详情）/ 结果台账（列表 / 详情）/ 报告（列表 / 预览）/ 规则 / 配置，ECharts ＋ TanStack Table ＋ Zustand。
- **单文件部署**：前端静态产物经 `go:embed` 打进二进制；磁盘存在 `web/out` 时优先读磁盘（不重编译即可更新前端），缺失时回退内嵌资源，`serve` 模式下二进制＋配置目录即可运行。发布构建一键脚本：`scripts/build-release.ps1`（PowerShell）/ `scripts/build-release.sh`（Bash），产出 `dbdlp-{平台}-{架构}` 与 `.sha256` 校验文件。

## 架构

四层 DDD ＋ 整洁架构，依赖只向内：`interfaces（cli/http）→ application 用例 → domain 端口`，infrastructure 实现 domain 端口（依赖倒置注入）。详见 [docs/02-架构设计文档.md](docs/02-架构设计文档.md)。

## 快速开始

```sh
# 构建（Go 1.26+，CGO_ENABLED=0 可交叉编译）
go build -o dbdlp.exe ./cmd/dbdlp

# 初始化工作区（自动生成 32 字节密钥与本地存储）
./dbdlp.exe init

# 登记数据源（先连接测试，通过后才加密落库；dialect 支持 oracle|dameng|mysql|postgres|sqlite）
./dbdlp.exe datasource add --name ORA-PROD-01 --dialect oracle \
  --host <主机> --port 1521 --service <服务名> \
  --username <只读账号> --password <口令> --include-schemas <模式>

# 只读扫描并导出报告（excel/html/json 可多选）
./dbdlp.exe scan --datasource <数据源ID> --report excel,html,json

# 启动控制台（REST API + 前端静态资源同端口；无 web/out 时自动使用内嵌资源）
./dbdlp.exe serve --listen 127.0.0.1:8080
```

### 命令行子命令

| 命令 | 说明 |
|---|---|
| `init` | 初始化工作区：生成 32 字节密钥与本地存储 |
| `datasource add` | 新增数据源（先连接测试，通过后才加密落库） |
| `datasource test` | 仅测试数据源连通性（不落库） |
| `datasource import` | 批量导入数据源（JSON 数组，逐项连接测试，部分成功） |
| `scan` | 执行只读敏感数据扫描，可同时导出报告 |
| `report` | 基于已存台账重新导出报告（excel / html / json） |
| `retry` | 重试扫描失败的对象（已成功的表不重复扫描） |
| `resume` | 从断点继续未完成的表（已完成的表不重复扫描） |
| `serve` | 启动 Web 控制台与 HTTP API |
| `version` | 输出版本信息（CalVer 与 SemVer） |

控制台账号：全新环境首次启动自动创建默认账号 `admin` / `admin`，首次登录必须修改初始密码，改密成功后会话立即失效，需用新密码重新登录才能访问控制台。如需自定义初始管理员，可在首次启动前设置环境变量 `DBDLP_ADMIN_USER` 与 `DBDLP_ADMIN_PASSWORD`（该方式创建的账号不强制改密）；账号已存在时不会覆盖其口令。

### 配置文件

运行配置文件 `dbdlp.toml`（命令行参数 ＞ 配置文件 ＞ 默认值），包含 `[log]`（级别 / 目录 / 控制台输出 / 保留天数）、`[storage]`（SQLite 路径）、`[scan]`（抽样行数 / 批大小 / 并发度 / 批次间隔 / 超时 / 低峰窗口）、`[report]`（输出目录）、`[web]`（监听地址 / 会话有效期）、`[notify]`（Webhook 告警，默认关闭）。规则以数据库 `rule_definition` 表为运行期唯一真源，可在控制台「规则管理」新增/调整/启停/删除，`configs/rules.yaml` 仅作导入/导出物料载体（非必须文件，修改后需通过规则页「导入物料」合并进数据库才生效）。

## 测试

```sh
go test ./...
```

端到端测试数据集见 [testdata/README.md](testdata/README.md)：覆盖 Oracle / 达梦 / MySQL / PostgreSQL 四库脚本与 openDLP 正负样本集（`baseline` / `golden`）。列级金标准校验见 [docs/14-数据集金标准与端到端校验指南.md](docs/14-数据集金标准与端到端校验指南.md)，历史端到端结论见 [docs/10-端到端验证测试报告.md](docs/10-端到端验证测试报告.md)。

## 仓库与协作

本仓库同时托管在 GitHub 与 Gitee。**Issue 与 Pull Request 统一在 Gitee 进行，代码与分支同时推送到两个仓库**：

| 用途 | 地址 |
|---|---|
| 主协作入口（Issue / PR） | https://gitee.com/bliub/dbdlp |
| 镜像仓库 | https://github.com/bliubiu/dbdlp |

本地 `origin` 已配置双推送地址，常用命令：

```sh
git push                        # origin 双推：GitHub + Gitee
git push -u origin feat/xxx     # 特性分支同样双推（Gitee 端用于发起 PR）
git pull gitee main             # 在 Gitee 合并 PR 后，先拉取 Gitee 的 main
git push origin main            # 再把 main 同步到 GitHub 与 Gitee
```

日常流程：Gitee 提 Issue → 本地切分支（`feat/xxx`、`fix/xxx`）→ 提交并推送分支 → Gitee 发起 Pull Request（关联 `Closes #编号`）→ 合并后按上述命令同步 `main`。Issue 与 PR 模板位于 `.gitee/`。

## 文档索引

| 文档 | 内容 |
|---|---|
| [docs/01-项目产品说明书PRD.md](docs/01-项目产品说明书PRD.md) | 产品需求 |
| [docs/02-架构设计文档.md](docs/02-架构设计文档.md) | 架构与契约 |
| [docs/03-规格契约Spec.md](docs/03-规格契约Spec.md) | 规格契约与端到端验收流程 |
| [docs/04-前端控制台与报告设计规格.md](docs/04-前端控制台与报告设计规格.md) | 前端与报告可视化设计 |
| [docs/05-敏感识别规则与算法规格.md](docs/05-敏感识别规则与算法规格.md) | 规则与算法 |
| [docs/06-数据源接入与配置管理手册.md](docs/06-数据源接入与配置管理手册.md) | 数据源接入 |
| [docs/07-测试设计与验收规格.md](docs/07-测试设计与验收规格.md) | 测试设计与正负样本集 |
| [docs/08-开发计划与任务拆解.md](docs/08-开发计划与任务拆解.md) | 里程碑与任务 |
| [docs/09-部署运维与安全手册.md](docs/09-部署运维与安全手册.md) | 部署运维 |
| [docs/10-端到端验证测试报告.md](docs/10-端到端验证测试报告.md) | 端到端验证结论 |
| [docs/11-前端设计复核报告.md](docs/11-前端设计复核报告.md) | 前端设计系统复核 |
| [docs/12-规则基线评测记录.md](docs/12-规则基线评测记录.md) | 规则召回与误报基线 |
| [docs/13-项目质量审查报告.md](docs/13-项目质量审查报告.md) | 项目质量审查 |
| [docs/14-数据集金标准与端到端校验指南.md](docs/14-数据集金标准与端到端校验指南.md) | 金标准与可机读验收 |

版本历史见 [CHANGELOG.md](CHANGELOG.md)（CalVer：`YYYY.MMDD.MICRO`，当前版本 `2026.12.24.6` / SemVer `0.8.16`）。

## 安全与合规约束

- 全程只读：被监控库零写入，写操作被拒并记中文 WARN。
- 禁止明文：日志/报告/SQL 字面量三处脱敏，禁止记录密码、完整身份证号、手机号。
- 密钥获取失败直接报错终止，绝不回退默认密钥或全零密钥。
- 所有错误信息与日志统一中文、UTF-8 编码。

## 参考项目

- [bytedance/godlp](https://github.com/bytedance/godlp)
- [hitsz-ids/openDLP](https://github.com/hitsz-ids/openDLP)
- DBMasker（Apache 2.0）