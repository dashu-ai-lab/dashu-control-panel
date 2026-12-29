# 控制面 API 接口协议 V1.0.10 · 目标契约（评审稿）

**基准日期：2026-12-20。** 对齐总体 V3.5、控制面专项 V1.3、客户端 V1.1、平台工程规范 V1.3、错误码 V1.2。本文定义桌面目标 `/api/v2`；现有 `/api/v1` 仅作为既有本机联调过渡，行为不变，不是已发布兼容基线，不新增别名或 V1 功能；首次发布验收前核对消费者迁移并关闭发布入口的草案路由。领域 `/internal/v1` 保持各自版本。治理服务、权限、审批、审计、Worker 的既有接口只通过适配器使用。本协议不是生产已实现清单；带“下游缺口”的操作须由权威服务补齐或确认已有等价API后才能冻结。未核实的域接口、源Schema及SLA不冒充已交付。

## 1. 共同协议及安全边界

- 控制面仅编排与实时聚合；不建业务数据库、业务表、全局幂等表、全局事件收件箱，不持有任何下游数据库凭据。持久操作、幂等、回执、租约、审批、权限、额度均由权威域保存。开发使用调用者定义的小粒度 interface 和 Mock；真实适配器遵循领域已发布版本，不把桌面路径直接当成领域接口。
- HTTPS/JSON，外部版本 `/api/v2`，请求字段 snake_case，时间 UTC RFC3339；ID为不透明字符串，禁止从前缀判断审批种类或任务种类；整数限制为 JS 安全整数，额度为十进制定点字符串，单位独立；拒绝未知写字段。所有业务 JSON 顶层严格 `code,message,data` 三字段必填、无额外字段；成功 `0,success`，失败六位登记数字、data=null，HTTP状态真实。异步查询成功时业务失败码放在data中，不改变HTTP 200。请求追踪使用 X-Request-ID。HEAD/204/304无正文；第三方原生协议、文件和流单独定义。
- 除登录前 GET /environment 外，每个接口必须校验可信用户/租户/环境/设备、受众、时效及对象+动作+项目+数据范围，按源ACL再次裁剪；UI能力不是授权。401001/401002按已确认事实区分；所有Bearer认证的401须返回WWW-Authenticate响应头：无凭据时为Bearer，确认令牌无效或过期时可返回Bearer error="invalid_token"，不得泄露凭据或内部校验细节；401的三字段业务正文不变（HEAD除外）。授权依赖不可用503002而非403。服务身份使用独立受众的短期委托，不接受客户端声明的角色、员工ID或授权结论。权限撤销后旧目录/委托不得继续敏感调用。生产环境不向未受管设备下发敏感数据。所有敏感写先由责任域持久登记审计意图，无法确认时阻断。
- **建议开发基线（待下游SLA确认）**：入口同步读取/命令受理总预算10秒，单次下游使用剩余预算；预览建议30秒有效，最大请求64 KiB，列表limit默认50、1–100，游标最长2048字符，建议有效10分钟。游标绑定租户、员工、环境、筛选和稳定排序键，权威域按游标分页，默认按稳定ID升序，事件按sequence升序；无下一页null，不能以固定null模拟分页。引用列表单请求最多100项，正文指令最多4096字符，文件仅用引用。配额、租约实际时长以权威回执为准，任何改变须版本评审。时间窗口查询最多31天、左闭右开。仅无副作用读允许有界重试；写未知按原标识查证。
- 写命令 Idempotency-Key 必填；目标保留基线为自首次持久受理起至少7天，且覆盖公布的最长重试窗口，未决记录不得淘汰；各权威域须在冻结前公布并验证实际时长（不足基线须重新评审）。键域为租户+原环境+可信调用者+操作+目标；权威服务保存规范化请求摘要与稳定回执，重放重新鉴权，同键同参同结果（成果票据失效例外见§3.4），同键异参409002，进程重启不丢失。客户端从首次发送计时，在已确认的保留窗口内方可按原键恢复；窗口未知或届满且结果未确认时只查原操作或人工查证，禁止自动换键或盲目重放；权威域不得把仍未决的原键当新命令执行。不可在控制面内存承诺生产幂等。若已分配且授权可见，须在失败响应头 X-Operation-ID 返回原操作ID；若未得到ID，仅在确认保留窗口内按原环境、原请求、原键恢复，由原域返回同一回执或查证状态。禁止失败data内携带ID。客户端以原始环境代次隔离迟到响应，未知写不得切换环境重发。
- 草稿/治理竞争修改使用强ETag与If-Match；缺必须头按400002（本版不自行定义428），不匹配412001；审批、密封、发布时仍复核业务状态和版本。发布预览代次必填，库存/权威状态变化使旧确认无效。HTTP 405按《接口与事件设计规范》§2.1的协议层例外处理：控制面API入口路由层发现路径匹配但方法不支持时，在业务处理及下游调用前返回405，无正文，必带Allow（实际支持的方法，GET支持HEAD时包含HEAD）、X-Request-ID及Cache-Control: no-store；未知路径不是405。网关若提前拦截须保持相同语义，不伪造业务拒绝。客户端按HTTP和Allow处理，不尝试解析三字段正文。OpenAPI根级x-method-not-allowed描述该未声明方法的行为，不将405误列为合法方法的业务错误。不自行登记405/428编号；正式冻结仍须验证网关与控制面入口的405行为一致。所有业务响应Cache-Control: no-store；必要的运行目录缓存另由其独立契约管控。
- 201 Location指向本协议可读对象；202 Location指向操作查询，data必须含operation_id和status。任务、操作ID独立。允许同步记录取消/核对请求后返回200及真实状态；不把受理当最终成功。对发布仅在确认审批消费并持久受理后202；消费未知返回非成功+可见原ID（若已分配）。异步操作失败/未知不可直接重发；回执逐目标独立读取，必需目标全核验后才激活。预发和生产软件部署/回滚由具名人工独立触发，审批回调、Agent、CI机器身份均不能替代。
- 目标领域服务：取消综合 Governance 后端，控制面按操作直连任务中心、资源中心、发布服务、计量服务、集成服务及知识访问。OpenAPI `x-target-domain-service` / `x-target-private-operation` 是目标路由归属，不表示已部署；公开 URI、业务字段及错误码不因拆分变化。
- 首批技术联调按总体 V3.5 §14.2：先 P0-BG（BACKGROUND、单模型、runtime_resources=[]），再独立验 P0-LOCAL；Worker 主动直连任务中心 领取、续租和上报，不经 BFF，不与本机共用租约。P1-MCP 不阻塞前两批。员工自然语言办公、资源负责人审批与双端治理样板分别验收；标准流程使用独立的大树 Workflow Engine，不依赖 Dify。资源中心为唯一贡献/登记入口，平台管理仅治理并跳转登记；SERVICE/CODE 分别登记，流程定义与业务模板分别归其权威。六类基础资源先验；MODEL、AGENT、KNOWLEDGE_BASE 同属首期九类，须各自通过实际适配、授权、锁版和发布读回后才开放。不接受 WORKER 或独立 Prompt/词库登记，不另建市场 API。

- **Web 管理端（候选接入，未实施）**：企业 Web 管理端复用现有管理类 `/api/v2`，浏览器身份路由与内部会话核验见《身份认证服务 API 契约》§1A。管理域名同源 HTTPS，启用的 Web 路由仅接受对应 Cookie 会话，桌面入口继续使用 Bearer；同一请求不混用两种凭证。Identity 权威验证会话，状态变更强制同源 Origin 与会话绑定 CSRF；缺失或无效会话返回 401（Cookie 不附 Bearer 挑战），已确认拒绝返回 403，依赖故障返回 503。Web 不访问内部或技术后端接口，不换取 LOCAL、Worker 或其他执行凭证；现有业务路径、幂等、ETag 和授权契约不变。Cookie 不替代设备合规证明；要求受管设备的操作在 Web 没有获准的设备合规事实时不开放。
- **当前身份响应**：`GET /api/v2/me` 路径与 `Actor` 既有必填字段不变，两端统一返回 `employee_id`、`tenant_id`、`environment_ref`、`display_name`、`expires_at`、`policy_revision`、`capabilities`。`display_name` 来自可信身份资料，缺省时用稳定员工标识展示；`expires_at` 为当前凭证/会话有效截止。`policy_revision` 来自权限权威，不用试点配置或默认常量代替；权威确认无入口能力返回 `capabilities: []`，无法取得权威结果返回 `503002`，不伪装成无权限。能力项只用于界面显隐，业务操作按本人、当前组织和对象范围重新验权。试点仅按配置为部分员工投影字段的做法不作为正式契约。

### 1.1 条件命令、追踪及受理门禁

- 路由：网关与控制面使用同一规范路径判定和身份绑定；不自动重定向、补尾斜杠、改大小写或重复解码。非规范路径（如末尾斜杠、重复分隔符、点段或编码分隔符）返回 400/400003；格式合规但未知路径返回 404/404001；仅规范路径匹配而方法不支持返回 405。非法编码在入口拒绝；请求号和 no-store 均保留，HEAD 无正文。
- 修订号：聚合资源详情不用 HTTP ETag 表示局部治理字段。编辑和移交回执使用 X-Governance-Revision，首次执行用 If-Governance-Revision 与资源域治理修订原子比较；移交还必须匹配审批锁定的基线。缺必填头 400002，格式错误 400003，不匹配 412001。额度用 Balance.config_revision 和申请的 baseline_config_revision，余额变动不影响该值。真正返回 ETag 的接口仍用表示校验，不复用局部治理修订。
- 排障：运维从现有环境级网关/控制面结构化日志按 X-Request-ID 查询，再依原操作、尝试和调用 ID 进入原领域只读查询。日志与关联记录最低保留 7 天，未决域记录持续保留；接口不暴露排障索引。仅获授权的对应环境运维/当班人员按职责访问，跨租户、环境需独立授权并审计。日志系统及实际保留策略由可观测性负责人确认，未达到不得冻结。同步日志包含 trace_id/span_id、服务、环境、状态和耗时；异步消息用独立元数据携带请求号和 traceparent，无载体的外部回调由适配器通过已验证的业务引用关联。
- 顺序：校验身份及当前对象/动作权限，校验头和输入格式，按原作用域原子查询或占用幂等记录，再执行业务。规范化摘要包括规范化目标、请求业务字段及原始 If-Match / If-Governance-Revision 值（按接口适用），不包含追踪头、令牌或幂等键。授权通过后，已受理的同键同参返回原 HTTP 受理回执及原 Location/ETag（如有），或按现有失败契约返回原操作的待核对信息；不得再比对新 ETag、状态、代次或预览时效。同键异参 409002。只有首次执行才比较当前 ETag 和业务前置，并在权威域的同一并发边界内提交；不能确定是否受理时禁止创建第二条操作。对象状态变化不能替代当前鉴权；撤权不返回原回执。成果票据另按 §3.4。
- 追踪：公开入口生成 X-Request-ID 并重建来自桌面的 Trace Context；只接续经过服务间身份认证的合法上游 traceparent。外部 tracestate、baggage 不透传。入口、控制面和每个逻辑下游调用建立独立 Span；异步执行与原受理上下文建立关联，不为回调盲信外部上下文。未采样也需在受限结构化日志和权威域记录中保留 request_id 与可用的 operation_id、attempt_id、invocation_id 和审计引用；凭请求号可查权威状态及相应回执或预算分录。审计 API 的 trace_id 是业务审计链标识，不等同于 W3C Trace ID；两者关联仅用于受权排障，不记录令牌、幂等原键、材料正文或票据。
- 发布：先按共同顺序在线验权并恢复同键原回执，只有首次比较当前代次与前置。发布域持久登记 AUTHORIZING 和受理审计意图，用稳定消费 ID 请求审批域确认消费。确认后原子复核发布代次及阻断、持久写入 QUEUED 和受理回执，才返回 202。消费或入队结果不明，返回非成功并在有权时附原操作 ID，只查证或恢复原操作；明确代次失效/阻断则拒绝启动、记录终止原因。禁止重新消费、换键或自动改代次。每次副作用之前登记独立执行审计意图并复核权限、代次和阻断。所有必需目标独立读回后，实际激活前再在线复核权限，结合代次、阻断与授权证据的并发门禁提交生效版本指针；撤权或无法确认不激活。未确认运行入口拒绝时，只能显示“阻断待核对”。

- 预览与审批读回：发布域无业务状态变更、无审批和外部副作用的只读预览可在共享短TTL权威记录保留原确认输入和原绝对expires_at，按preview_digest找回并绑定可信调用者、租户及环境；不是待发布计划，不在BFF建表或新增长期计划权威表。同键已持久受理且重新验权通过后优先恢复原回执，首次才验原预览时效、输入摘要、代次及当前证据。审批输入投影独立于原Approval，按当前对象权限返回不可变锁定输入及同源强ETag；来源未确认、权限缺失不返回猜测内容。
- 创作台：目标显式映射 Workflow Definition §2.1–2.11，生产接线与权限权威待核验。目前受管本地试点仍仅列表、草稿读、条件保存三操作；其他端口未接时失败关闭。W1 此处公开候选只提供 RELEASE 校验及 RELEASE_CANDIDATE 封存，DEBUG 校验/封存/运行和节点能力发现保留 W3 候选（Definition API §2A）；复用现有校验和封存路径、增量开放 DEBUG 枚举，目录读取引擎权威 registry_revision/items/next_cursor，试运行由任务中心受理；不把浏览器管理能力当作编排权限，不附加引擎HTTP恢复入口；发布意图持久受理为 Definition 专属 ACCEPTED，发布域执行仍为专属 QUEUED。受权读回通过 Definition 操作及现有发布操作、资源版本接口，不直接访问引擎或技术后端管理接口。资源及版本接口返回 资源中心权威目录和已核验技术版本引用；运行解析返回获批的受管访问入口，不代理 Skill 包、插件、模型或 MCP 正文。Nacos AI Registry、Higress、制品库及 Definition 按类型接入，技术后端管理由资源/发布域服务身份完成，不新增独立市场目标。DIFY_STUDIO 专用深链不在目标路由内，旧本机 Demo 行为只作历史记录，不属于目标入口；WORKFLOW用量新增归因不改变历史DIFY原义。

## 2. 下游未决项与责任分工（不可视为接口已接通）

| 权威域 | 既有契约与必须补齐的能力 |
|---|---|
| 资源/发布 | 原综合服务已有登记（目标由资源中心与发布服务承接）、封存、计划、提交、操作、回执/激活；补版本列表/详情/草稿编辑、绑定版本、关系、移交、阻断、真实分页；锁定审批输入及独立目标证据；灰度通过环境+lane及独立绑定代次，不新增通用灰度引擎。资源专用表单的content_ref源Schema、版本签名和端点适配仍需确认。 |
| 任务/模板 | 复用根任务及取消续改、模板列表、退回重提；补预览、预算、真实执行位置、操作查询、任务事件、材料和成果、租约、模板确切版本及输入Schema、实例查询、材料确认、审批派发查证；后台Worker使用已有独立lease协议，不混同本机claim。 |
| 身份/权限 | 复用 identity/me、authorization/check、delegations、grants、revocations 的既有设计；总体V3.5 §4 明确按需使用 OAuth Token Exchange，原 V1.2 移至任务中心 API，已有大树工作流可信节点及本机租约委托设计，但尚未取得身份域可执行的引用兑换/续签契约和实现证据。先核实现有原生能力；缺失则在身份/授权域补齐，不新增控制面兑换、续期或发Key路由。补权限版本失效、可信设备与工作负载证明，模型入口每次在线校验。 |
| 审批/审计 | 复用独立审批创建/查阅/决议/撤回/消费及审计意图/结果/追踪；补授权列表与待办查询/计数、强ETag或等效权威版本、审批材料绑定与统一投影；不按ID前缀路由。 |
| 计量 | 复用物理invocation预占、查询、结算、零用量释放、余额、调额；补任务预算预检、个人明细/汇总与UNKNOWN事实查询。调用前逐次原子预占，无法确认最终用量继续占额，真实网关承担计量而非BFF。 |
| 集成/知识/项目/制品/办公 | 补连接维护、Git 仓库与当前提交的评审检查事实、项目真实ACL、通知回执、按版本成果访问及文档权限失效；工作流运行/取消/恢复由独立大树工作流执行域负责，非控制面任意转发。实际厂商版本、字段映射、超时/重试、SSO及Tauri SDK版本以真实联调为冻结前置条件。 |

## 3. 运行协议与事件（非控制面路由）

### 3.1 权威事件游标
GET /api/v2/tasks/{task_id}/events 定义在接口章。任务源域生成event_id、sequence（仅单任务）、task_id、attempt_id、type、occurred_at及最小摘要/成果引用；传输为轮询HTTPS JSON，调用者Bearer及源ACL，每页上限100，按sequence升序。成功翻页只传next_cursor；最后一页之后只传排他的after_sequence；二者不能同传。断线且仍持有有效进度可继续续读；游标失效、进程重启后无法确认本地进度或发现序号缺口时，重新读取权威任务快照，以snapshot_sequence作为续读下界，不用旧事件覆盖快照。已过期历史不保证补齐；同event_id去重，旧attempt不覆盖当前状态。无控制面全局事件持久化；暂不承诺SSE。

### 3.2 Harness 原生桥和运行目录
桌面受管原生桥的status/chat/stop及本地历史由锁定SDK适配器提供。请求绑定environment generation、session_id、request_id、批准配置版本；正式任务另绑定task_id、attempt_id、claim_id、epoch。增量事件含request_id、sequence、可见文本，终止以SDK真实finalResponse或error为准；中断保留部分文本并查询正式任务，客户端902004，服务端已打开流明确中断可用500003。停止是请求，不等于最终取消。调用方为桌面原生层，HTTP Header不适用；不把任意Shell、文件路径或永久凭据暴露给React。具体SDK事件名称、字段和本机IPC定义待锁定版本逐项验证，不虚构真实SDK协议。示例：原生chat→可见增量1→stop→SDK终止确认；若终止丢失，查询task而非自动重跑。

运行目录 GET /catalog 在独立受众认证服务；按主体/环境/权限版本裁剪的生效快照，支持强ETag和304（必须仍验证权限版本）；无/catalog/changes。实际网关运行 /mcp、/v1/models、/v1/chat/completions 使用已锁定原生协议，逐次检查实际权限及物理invocation_id，网关按可信用量预占/结算/保留未知。大树工作流可信节点委托须验证实际运行、节点和任务尝试证据，不由BFF代理执行。示例：目录旧ETag→权限撤回→重新鉴权403或新裁剪快照，不返回旧304。

#### 3.2.1 模型选择与运行配置锁定

- 独立运行目录 GET /catalog 的 MODEL 消费投影须给出逻辑模型 ID、显示名、确切模型版本引用、`runtime_config_ref`（id/version_id/digest）及能力和受支持执行模式；由目录/配置域解析已核验生效绑定与批准路由策略，实际内部路由、上游地址和厂商密钥不下发。目录管理发现项、资源使用申请和额度查询复用既有资源/授权/计量接口；管理目录不是模型选择清单。首批未启用 MODEL 治理时，仅提供已有受管且获授权配置；不能伪造可用模型或跳过能力开关。目录投影字段及配置版本解析是运行域待确认交付，不增控制面路由。
- `TaskInput.runtime_config_ref` 选目录基础模型；`runtime_resources` 必传，空数组是明确不选。每项只允许 SKILL/MCP/PLUGIN，带确切资源版本及摘要，同一资源不得重复选；MCP 明确非空工具键，其他类型工具键为空。任务中心 `ResolveRuntimeConfig` 是跨域目标能力（私有传输待对接）：验证可信主体、环境/泳道、项目、引擎与执行模式，核对确切封存版本、生效绑定及代次、当前授权、兼容性、依赖闭包和工具上限，返回可按引用读回的不可变合成配置。缺失依赖或分支超范围则拒绝，不能静默添加可调用工具。输入顺序无语义，按资源种类/ID及工具键稳定排序；同一权限与版本事实下相同有效输入得同一引用。预览只保留确认所需证据，不建单或预占。
- `input_digest` 绑定规范化提交输入（含基础引用和资源/工具选集）；`preview_digest` 另绑定合成配置引用和摘要、原截止、主体、环境、续改目标及确切成果版本。预览返回 `effective_runtime_config_ref`，未解析成功且有阻塞项时为null，不得据此提交。首次受理复核原预览及原合成配置，仅可持久锁定该引用，不得重新装配替换；版本或代次漂移409001，撤权403001或不可见404001，授权依赖不可用503002。已受理原键先重新鉴权后查原回执，不重新验证过期预览或装配最新版。运行阶段只可在同一锁版策略批准的等价上游范围内路由，不得透明改模型或在已出流、已有副作用后自动切换。
- `Task.runtime_profile` 来自任务中心，不接受客户端自报。开放交办与需求任务固定为MODEL、配置非空；AI研发提交也必须绑定已确认合成配置，纯非模型研发记录为NO_MODEL。标准流程根任务：已发布模板声明节点独立锁版时为TEMPLATE_NODES，明确无模型时为NO_MODEL；两者根引用必须为null，不能用来放行模型。续改变更模型、扩展资源或工具均须重新预览确认；历史尝试保留原配置。

#### 3.2.2 委托、凭据兑换、续签及撤权

| 阶段 | 责任与约束 |
|---|---|
| 桌面交互 | 原生层先用独立目录受众读取授权配置；POST /api/v2/runtime-delegations 提交 execution_subject=HARNESS、INTERACTIVE 会话及 MODEL_GATEWAY 目标的配置引用；身份域确认可信会话/设备、当前权限和环境。交互委托仅限该会话，不得代替任务型调用。 |
| 本机正式任务 | 任务中心持久受理、领取LOCAL当前租约，返回执行引导引用；原生层通过同一控制面委托接口提交 TASK 上下文（task_id、attempt_id、claim_id、epoch）及目标。身份域独立查任务中心当前状态和锁定配置；未领取、非当前尝试、已取消/取消请求、终态或旧纪元拒绝。执行引导引用不是可调用模型的凭据，不产生第二套任务租约。 |
| Worker / Workflow Engine | Worker 按独立工作负载身份和当前后台租约、尝试、锁版配置证明请求委托；Workflow Engine 按实际运行、节点、任务尝试、纪元和确切发布版本走任务中心 API §5.0 的权威授权链。两类执行端不复用桌面登录令牌或桌面委托接口；员工归因来自可信绑定，个人委托失败不得降级。 |
| 签发 | 控制面只返回 delegation_ref、实际网关 audience、environment_ref、上下文、目标、获准 model_refs、policy_revision、expires_at；引用只是身份域记录定位符，不能直接当Bearer。模型范围单一逻辑模型及版本，MCP委托单独受众及资源/工具范围；身份域绑定真实主体、租户、环境/泳道、设备或工作负载、动作、任务/会话范围及截止时间。 |
| 兑换 | 受管原生凭据代理/Worker/可信节点直连身份服务，以原引用和可信调用方证明申请对应网关短期凭据。身份域核对引用、实际受众、当前会话/租约、配置及权限版本，返回仅该受众有效的凭据或拒绝；凭据期限不得晚于委托、会话/租约、任务截止等适用上界。仅存可信原生/工作负载边界，不进React、Prompt、流程变量、URL、日志；不把SSO令牌或厂商Key透传网关。 |
| 到期与重放 | 委托签发同键重新验权、核对原绑定，仍有效返回原引用与原截止，不续期；同键异参409002，确证委托失效且仍有权409001，不返回可用引用。未知保持原键并向身份域查证；只有权威确认原委托失效且当前上下文仍可用才重新申请新键。短期凭据续签直接由身份域在线复核原委托、当前权限、有效会话/租约及锁定配置；在委托上界内签发替代凭据。委托到期须重新申请；租约续期和凭据续签独立；禁止无限延长、将旧引用转绑定或遇401自动重放未知模型请求。 |
| 逐次执行 | 执行端直接调用模型/MCP网关。网关每个新物理请求在线校验签名、实际受众、时效、当前权限修订、锁定版本/阻断、会话或任务尝试/租约及工作负载证明；撤权、结束/取消请求、旧纪元、跨环境或越范围拒绝，即使短期凭据未过期。权限/任务事实不可用失败关闭；对已开始流尝试取消并按真实使用量对账。授权/预占后、模型发出前再次复核当前门禁。 |
| 额度 | 网关产生唯一物理 invocation_id，以可信 employee_id（及独立 execution_subject_ref）、环境、项目、任务、模型等归因请求计量域原子预占所有适用硬额度；桌面、Worker、大树 Workflow Engine 代表同一员工的调用命中同一员工账户，不按渠道分池或伪装成应用。余额不足或预占/准入未知不发上游；真实用量一次结算，确定未执行才释放，未知持续占额。控制面仅查询及审批调额。 |

桌面逐轮调用由受管原生桥请求任务中心 `POST /internal/v1/interactive-runtime-config-resolutions` 解析用户本轮确认选集，绑定当前可信平台会话、原生设备及员工后返回会话专属合成引用；再按实际目标申请当前会话委托。原生会话关闭通过 `/internal/v1/interactive-runtime-sessions/{session_id}/closures` 持久围栏；平台会话撤销亦拒绝新的授权。模型与MCP分别签发并绑定同一合成配置，MCP资源ID只能收窄，不能扩张工具集合。正式任务只能使用当前尝试中保存的同一引用；后台从权威任务获取。新标准流程依据任务中心 API §5.0.3 的当前节点绑定，不复用桌面或 Worker 的领取上下文。工作流节点按实际运行、节点、尝试及纪元关联权威执行事实，不能虚构 Worker 领取或使用模板根任务的空配置。旧 DIFY_NODE 私有报文和围栏仅属历史草案，不参与新调用。工作流计量按独立 WORKFLOW 节点绑定执行，个人授权失败不得降级为应用身份。上述内部路径为本地契约评审，不增加控制面公开路径。Skill内容和插件制品按锁定版本从权威服务获取，加载及使用仍各自验权；插件不能绕过网关。

身份域既有签发设计不等于已确认引用兑换及续签可用。身份对接必须给出已发布接口及实测证据：兑换提交原引用、当前设备/工作负载证明及请求对应的网关受众；续签提交原有效委托和当前证明，仅发同范围或更窄的替代凭据，不延长委托上界。身份域拒绝受众不符、错误主体/设备、旧纪元、任务关闭或权限不明；响应丢失不得通过替换调用方或放大范围恢复。冻结前须确认认证、防重放、撤销、绝对TTL、旧凭据替换策略与故障语义。优先复用现有标准令牌兑换，缺失则仅由身份域补齐；不在控制面定义私有兑换路径、不宣称已接通。

### 3.3 外部回执及异步恢复
获准的 Git 原生事件和办公回调由实际领域适配器接收；不接收 CI 回调；校验签名/来源、租户、环境、对象和防重放；按来源+event_id去重；可靠持久接收后确认，未可靠持久化不能承诺202。回调只作观察，必须由源API独立读回。外部字段、签名算法及重试窗口以各锁定厂商契约确认，当前未冻结，不定义BFF通用回调。示例：Git 检查对应旧提交，保持待核对，不得认定当前提交通过。

### 3.4 成果票据生命周期与读取（制品域，非新增桌面接口）

- 签发：POST /api/v2/artifacts/{artifact_id}/access-tickets，仅返回指定版本、摘要与动作的短期受限票据；URL使用已配置的可信HTTPS制品访问入口。建议有效期不超过5分钟，最终TTL由制品域确认并通过expires_at告知客户端；不得以客户端时钟延长。票据、URL及凭据不得进入普通日志、共享缓存或跨环境转发。
- 实际读取：制品域对首次预览、下载、HEAD、每次Range/续传及重试校验票据完整性、截止时间、可信请求主体和全部绑定条件，并在线核对该版本的当前权限。身份缺失/无效拒绝；撤权或版本已不可访问拒绝；权限服务不可用失败关闭，不能凭缓存或票据继续放行。不得返回可脱离主体与当前授权而获取内容的对象存储预签名直链；可由制品域受控代理流式读取，控制面不代理、不落库。成功的文件/流使用制品协议，不强套JSON；失败尚未发送字节时至少以实际HTTP状态区分凭据无效/过期(401)、撤权(403或防枚举404)、依赖不可用(503)，如采用JSON使用已登记错误码；已开始的传输不得伪造HTTP状态，撤权检测到后停止继续发送并记录中断。已交付的字节不能追回；不得宣称能够撤销已下载副本。
- 重放：`409001` 是通用状态冲突，不是票据过期的专用标识；不得仅凭该码或 `message` 自动换键。客户端须有原票据的权威 `expires_at` 已届满，或制品域明确指向该票据的过期证据；未确认时保留原键核对，不自动重签。原键同参先重新鉴权；仍有效则返回原URL和原expires_at，绝不续期；确认过期且仍有权时返回HTTP 409 / 409001、data=null，禁止返回旧URL。已撤权或不可见返回403001/404001，依赖故障503002；同键异参409002，均不泄露票据。客户端仅在已明确失效、仍需访问且重新确认版本及授权后，用新键发起新签发；不把未知签发结果或普通写未知当成可换键重试。服务端保留幂等摘要及截止时间至共同保留窗口，票据本身不因幂等记录存在而继续有效。
- 首次签发已成功但响应丢失、恢复时已过期：权威 expires_at 未到达客户端时，只有制品域能按主体、原请求与幂等键确认对应签发已经到期，才能换键；查不到或证据不明确就显示待核对。此用例先验证既有域能力，不预增接口。
- 冻结验收：签发后撤权再读（含Range）、跨主体/环境/版本/动作使用、过期边界、同键有效重放不延长、同键过期返回409001、新键重新验权、权限域故障停止读取、下载中撤权检测与中断、日志和缓存不泄漏。制品域必须确认真实读取入口、身份绑定方式、TTL及流中撤权检测机制；未通过不得开放正式预览/下载。

### 3.5 各领域衔接及异常恢复

| 范围 | 权威校验及恢复 |
|---|---|
| 身份 | 桌面只申请 HARNESS 委托，交互会话与任务尝试互斥；Worker 与大树工作流可信节点按可信工作负载、真实任务/运行证明直连身份域。引用兑换、续签、失效及逐次在线校验见§3.2.2。 |
| 任务 | 预览返回 input_digest（业务输入摘要）与独立的 preview_digest（原预览确认值），原样提交后者。续改预览必须带 continuation，绑定父任务与确切成果版本；新建不得使用续改预览。任务中心按主体、租户、环境、输入、上下文和原 expires_at 核对有界权威预览记录；首次命令过期或依据变化返回 409001，已受理同键恢复不再检查预览时效。 |
| 工作流 | 退回重提是对新材料及原审批的显式人工确认；重新锁定资源、材料、当前策略和审批人。工作流域必须使旧审批不可决策、旧待办关闭后才暴露新待办；中间结果未知按原键核对，不能出现两个可决策审批。授权负责人任一批准即通过，不会签。RETURN 不是 REJECT；源域独立拒绝不得映射为退回或允许重提。若启用独立拒绝，先确认源端审批策略并版本化公布，不在本版猜测。 |
| 材料确认 | 任务中心先核验评审稿来源、版本、对应资源及范围，再在 GET 流程详情给出 review_draft；客户端提交原 submission_digest 及当前 If-Match。确认/重提以 200 返回非空 current_approval；明确版本不匹配 412001、草稿失效 409001；创建结果未知用原键恢复，不开放第二个待办。 |
| 资源 | X-Governance-Revision / If-Governance-Revision 只针对资源域治理；独立绑定和当前授权投影不改变该修订。 |
| 发布 | 计划 preview_digest 标识权威预览，绑定精确输入、目标、证据、环境、泳道、当前代次与原 expires_at。首次提交必须确认未过期且前置未变化，否则 409001 重新预览；已受理同键不再验时效。审批消费后复核发布代次与阻断，方可持久受理。 |
| 阻断 | 发布域原子登记治理锁与代次；Binding.blocked=true 必有 block_id，入口尚未独立确认时为 PENDING_CONFIRMATION，全部必需入口确认当前阻断 ID 和代次才为 CONFIRMED；未锁定时为 NOT_BLOCKED 且 block_id=null。通过 GET 同一绑定核对；200 可表示锁已登记但入口待核对，锁写入未知不返回 200。同键恢复和当前查询均不可解除锁。 |
| 办理 | 授权先查询原审批及受权的 grants（按资源/主体筛选），移交查询原审批和资源治理修订，调额查询原审批和具体账户余额。只有责任域能确认结果关联原审批/消费/操作；对象碰巧相同、无列表项或 404 均不是未执行证明。查询不能确认时按原请求原键向原域恢复，窗口不明或届满转人工；不把这些 ID 送到发布 /operations。 |
| 用量 | 应用无可信员工归因时 employee_id=null，execution_subject_ref 仍必填；本人视图不纳入无员工归因分录。调额 baseline_config_revision 取余额接口 data.config_revision（主体、周期、单位和上限），结算/预占不改变该版本；计量域在办理时原子比较配置版本并按现行额度约束变更，余额变化须如实反映。 |
| 研发 | 技术审批消费一次，生成绑定规格版本、仓库、基线及获准路径的开发准入；拆分子任务可引用同一准入，但每个子任务独立验权和幂等受理，范围不得扩大。无已确认准入时不启动编码；变更批准范围须重新评审。不得借此触发预发或生产。 |
| 协作与知识 | 办公适配层发送前核对受众、当前群可达性及允许披露的摘要/引用；入群不赋权，发送未知查原回执，不改变任务状态。知识域先建立授权且精确到版本的检索集合，再检索；不可只在召回结果上过滤，读取引用另验权。 |

## 4. 逐接口规格

下面按模块组织，每节独立Request Headers、Path、Query、Body、Response Headers、Body、错误、行为和示例。所有Schema引用精确对应同版本 OpenAPI components/schemas；共用类型定义集中在附录，字段必填、可空和长度由Schema约束。操作级别标注下游缺口与页面/时序；未标缺口也仍需要真实接口映射与联调。示例仅用于契约测试，非实际企业身份或地址。

## 身份与环境

### 01. getEnvironment · `GET /api/v2/environment`

权威：集成域；调用者：未登录桌面（公开最小元数据）；动作：`environment.read`；页面：01,24,25；时序：05,08；状态：目标·适配核验待完成。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

无。

**Query**

无。

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Environment（见Schema） | 是／不可空 | 无默认 | 最小公开元数据，不含服务凭据或内部连接。 |

`data` 类型 `Environment`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `environment_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 真实环境标识，不以客户端值替代身份 |
| `issuer` | 字符串 / uri，匹配 ^https:// | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `audience` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `api_versions` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。登录前只读；客户端使用受管信任根校验TLS、issuer、audience与环境，不信任响应自报。

**示例**

```http
GET /api/v2/environment HTTP/1.1


HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"environment_ref":"environment_ref_001","issuer":"https://example.invalid/approved","audience":"audience_001","api_versions":["api_versions_001"]}}

HTTP/1.1 503
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":503003,"message":"必需依赖不可用","data":null}
```

### 02. getMe · `GET /api/v2/me`

权威：身份/权限域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`identity.me`；页面：01,02,03,25；时序：08；状态：目标·适配核验待完成。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

无。

**Query**

无。

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Actor（见Schema） | 是／不可空 | 无默认 | 身份与权限服务验证后的当前员工及会话有效期；capabilities仅供UI显隐，不替代在线授权。 |

`data` 类型 `Actor`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `employee_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 来自可信身份源 |
| `tenant_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `environment_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 真实环境标识，不以客户端值替代身份 |
| `display_name` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `expires_at` | 字符串 / date-time | 是／不可空 | 无默认 | 权威服务端UTC有效期 |
| `policy_revision` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 权限域权威策略版本 |
| `capabilities` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。SSO授权码+PKCE由身份源完成，刷新/退出使用其原生协议；区分无效401001、确证过期401002、身份依赖503002。 仅桌面使用。Web 管理壳按补充协议候选走 admin/access，不能用 /me 代替准入。

**示例**

```http
GET /api/v2/me HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"employee_id":"employee_001","tenant_id":"tenant_001","environment_ref":"environment_ref_001","display_name":"示例名称","expires_at":"2026-12-19T12:00:00Z","policy_revision":"policy_revision_001","capabilities":["capabilities_001"]}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 03. getOverview · `GET /api/v2/admin/overview`

权威：资源/审批/发布域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`admin.overview`；页面：17；时序：—；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

无。

**Query**

无。

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Overview（见Schema） | 是／不可空 | 无默认 | 仅统计调用者有权范围；分片不可用的计数为null而非0。 |

`data` 类型 `Overview`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `resource_count` | 整数，0–9007199254740991 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `pending_review_count` | 整数，0–9007199254740991 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `pending_release_count` | 整数，0–9007199254740991 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `reconciling_count` | 整数，0–9007199254740991 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `published_count` | 整数，0–9007199254740991 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `shards` | 数组&lt;Shard（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。分片独立读取；全不可用返回503003，部分可用时仅对应计数有值。

**示例**

```http
GET /api/v2/admin/overview HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"resource_count":null,"pending_review_count":null,"pending_release_count":null,"reconciling_count":null,"published_count":null,"shards":[{"source":"source_001","status":"AVAILABLE","as_of":null,"code":0}]}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 04. delegateHarness · `POST /api/v2/runtime-delegations`

权威：身份/权限域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`runtime.delegate`；页面：02,03；时序：01,06,08,09,10；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |

**Path**

无。

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `execution_subject` | 枚举：HARNESS | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `context` | RuntimeContext（见Schema） | 是／不可空 | 无默认 | 互斥上下文；TASK必须绑定真实任务及当前尝试、领取纪元；禁止省略字段伪装成交互会话。 |
| `target` | RuntimeTarget（见Schema） | 是／不可空 | 无默认 | 单一目标网关类型，各自独立受众凭据；不能把MCP委托用于模型或反向使用。 |

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Delegation（见Schema） | 是／不可空 | 无默认 | 身份域受众限定委托引用，不是Bearer令牌；audience为身份域按可信环境及目标解析的实际网关受众。模型委托model_refs仅一个逻辑模型的确切资源版本（与配置一致），MCP为空；实际允许动作、工具/项目/数据范围由权威记录绑定。expires_at为原委托绝对截止；只通过原生安全通道兑换，不将凭据交给React。 |

`data` 类型 `Delegation`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `delegation_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `execution_subject` | 枚举：HARNESS | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `audience` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `environment_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 真实环境标识，不以客户端值替代身份 |
| `context` | RuntimeContext（见Schema） | 是／不可空 | 无默认 | 互斥上下文；TASK必须绑定真实任务及当前尝试、领取纪元；禁止省略字段伪装成交互会话。 |
| `target` | RuntimeTarget（见Schema） | 是／不可空 | 无默认 | 单一目标网关类型，各自独立受众凭据；不能把MCP委托用于模型或反向使用。 |
| `model_refs` | 数组&lt;Ref（见Schema）&gt;，≤1 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `expires_at` | 字符串 / date-time | 是／不可空 | 无默认 | 权威服务端UTC有效期 |
| `policy_revision` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 权限域权威策略版本 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。验证受管原生会话及设备；TASK须核对当前有效LOCAL任务、attempt_id、claim_id、epoch和锁定配置，INTERACTIVE不得用于正式任务；映射身份域委托签发，不转发模型/MCP、不返回实际凭据。网关实际audience由身份域解析，拒绝调用者自报受众。签发及重放遵循§3.2委托生命周期。 桌面仅可申请 HARNESS；Worker 与大树工作流可信节点使用各自工作负载身份和任务/节点证明直连身份域，不使用此桌面入口或员工登录令牌。

**示例**

```http
POST /api/v2/runtime-delegations HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001

{"execution_subject":"HARNESS","context":{"kind":"TASK","task_id":"task_001","attempt_id":"attempt_001","claim_id":"claim_001","epoch":1},"target":{"kind":"MODEL_GATEWAY","runtime_config_ref":{"id":"effective_config_001","version_id":"effective_config_v1","digest":"sha256:ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"}}}

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"delegation_ref":"delegation_model_001","execution_subject":"HARNESS","audience":"model-gateway-test","environment_ref":"test","context":{"kind":"TASK","task_id":"task_001","attempt_id":"attempt_001","claim_id":"claim_001","epoch":1},"target":{"kind":"MODEL_GATEWAY","runtime_config_ref":{"id":"effective_config_001","version_id":"effective_config_v1","digest":"sha256:ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"}},"model_refs":[{"id":"logical_model_001","version_id":"model_v3","digest":"sha256:dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"}],"expires_at":"2026-12-20T04:10:00Z","policy_revision":"policy_revision_001"}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

## 任务与成果

### 05. listTasks · `GET /api/v2/tasks`

权威：任务中心；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`task.list`；页面：02,06,07,08；时序：01,10,11；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

无。

**Query**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `project_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `status` | 枚举：QUEUED / RUNNING / WAITING_APPROVAL / WAITING_EXTERNAL / RECOVERING / CANCEL_REQUESTED / RECONCILING / SUCCEEDED / FAILED / CANCELLED | 否／不可空 | 省略不发送 | 当前权威状态，不由前端推导 |
| `kind` | 枚举：OPEN_TASK / REQUIREMENT / WORKFLOW / DEVELOPMENT | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `cursor` | 字符串，长度1–2048 | 否／不可空 | 省略不发送 | 绑定主体环境及筛选的游标 |
| `limit` | 整数，1–100 | 否／不可空 | 50 | 单页1–100，默认50 |

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | TaskList（见Schema） | 是／不可空 | 无默认 | 授权列表；无下一页为null，空items为[]。 |

`data` 类型 `TaskList`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Task（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；分页按共同游标规则；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。按源系统授权和实际状态返回，禁止控制面保存权威副本。

**示例**

```http
GET /api/v2/tasks?limit=50 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"items":[{"id":"id_001","kind":"OPEN_TASK","project_ref":null,"status":"QUEUED","stage":"示例名称","attempt_id":null,"execution_mode":"LOCAL","operation_id":"operation_001","material_refs":[{"id":"id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}],"artifact_refs":[],"snapshot_sequence":1,"updated_at":"2026-12-19T12:00:00Z","allowed_actions":["allowed_actions_001"],"runtime_profile":"MODEL","runtime_config_ref":{"id":"runtime_config_001","version_id":"runtime_config_v1","digest":"sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"}}],"next_cursor":null}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 06. previewTask · `POST /api/v2/task-drafts/preview`

权威：任务中心；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`task.preview`；页面：02,06；时序：01；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |

**Path**

无。

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `input` | TaskInput（见Schema） | 是／不可空 | 无默认 | runtime_config_ref是目录基础模型引用；runtime_resources为显式选集，空数组表示未选，禁止按latest、静默启用、替换或降级。REQUIREMENT必须关联项目。 |
| `continuation` | ContinuationContext（见Schema） | 否／不可空 | 省略不发送 | 续改预览绑定父任务和至少一个确切成果版本；首次提交必须完全匹配。 |

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | TaskPreview（见Schema） | 是／不可空 | 无默认 | 只读确认视图，无建单或预占。预期输出不是成果承诺；未接入的材料能力不得接受本机路径。未解决阻塞项不得提交，提交端仍复核摘要、授权和预算。 |

`data` 类型 `TaskPreview`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `input` | TaskInput（见Schema） | 是／不可空 | 无默认 | runtime_config_ref是目录基础模型引用；runtime_resources为显式选集，空数组表示未选，禁止按latest、静默启用、替换或降级。REQUIREMENT必须关联项目。 |
| `input_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 由权威域规范化确认输入计算的SHA-256 |
| `budget` | Budget（见Schema） | 是／不可空 | 无默认 | 任务预算预检，不替代网关物理调用原子预占；UNKNOWN不能受理。 |
| `allowed_execution_modes` | 数组&lt;枚举：LOCAL / BACKGROUND&gt;，≤2，元素唯一 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `missing_permissions` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `blocking_issues` | 数组&lt;TaskPreviewIssue（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `expected_outputs` | 数组&lt;字符串，长度1–256&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `expires_at` | 字符串 / date-time | 是／不可空 | 无默认 | 权威服务端UTC有效期 |
| `preview_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `continuation` | ContinuationContext（见Schema） 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `effective_runtime_config_ref` | RuntimeConfigRef（见Schema） 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 500 | 500002 | 托管配置错误 | 由责任服务修复 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。只读解析与预算检查，不预占或建单。 调用任务中心解析基础模型与确切Skill/MCP/插件和工具选集，复核权限、版本与预算；返回确认输入、合成引用、两个摘要和原截止。未解析成功返回空合成引用与阻塞项，禁止提交。

**示例**

```http
POST /api/v2/task-drafts/preview HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json

{"input":{"kind":"OPEN_TASK","project_ref":"project_001","instruction":"整理已授权的材料","material_refs":[{"id":"material_001","version_id":"material_v1","digest":"sha256:dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"}],"execution_mode":"LOCAL","runtime_config_ref":{"id":"runtime_config_001","version_id":"runtime_config_v1","digest":"sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"},"runtime_resources":[{"kind":"MCP","resource_ref":{"id":"res_orders","version_id":"ver_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"tool_keys":["orders.read"]}]}}

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"input":{"kind":"OPEN_TASK","project_ref":"project_001","instruction":"整理已授权的材料","material_refs":[{"id":"material_001","version_id":"material_v1","digest":"sha256:dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"}],"execution_mode":"LOCAL","runtime_config_ref":{"id":"runtime_config_001","version_id":"runtime_config_v1","digest":"sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"},"runtime_resources":[{"kind":"MCP","resource_ref":{"id":"res_orders","version_id":"ver_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"tool_keys":["orders.read"]}]},"input_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","budget":{"status":"AVAILABLE","estimated_units":"10","unit":"TOKEN"},"allowed_execution_modes":["LOCAL"],"missing_permissions":[],"blocking_issues":[],"expected_outputs":["摘要"],"expires_at":"2026-12-20T04:10:00Z","preview_digest":"sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","continuation":null,"effective_runtime_config_ref":{"id":"effective_config_001","version_id":"effective_config_v1","digest":"sha256:ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"}}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 07. startTask · `POST /api/v2/tasks`

权威：任务中心；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`task.create`；页面：02,06；时序：01,10,11；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |

**Path**

无。

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `submission` | TaskSubmit（见Schema） | 是／不可空 | 无默认 | 确认客户端原样提交预览返回的规范化输入；服务端重新计算并比对摘要。 |

**Response Headers（HTTP 202）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `Location` | 相对 /api/v2 路径 | 201/202必填 | 无 | 实际可读对象或操作 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | 对象 | 是／不可空 | 无默认 | 根任务ID与操作ID独立；返回任务定位及操作回执。 |

`data` 类型 `TaskAccepted`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `operation_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 权威域持久操作ID |
| `status` | 固定 QUEUED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `task_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 429 | 429001 | 用户并发达到限制 | 等待原任务 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 429 | 429003 | 项目周期额度耗尽 | 查看额度或申请调额 |
| 429 | 429004 | 其他额度主体耗尽 | 查看对应账户 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 500 | 500002 | 托管配置错误 | 由责任服务修复 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。重新计算预览摘要；重新校验材料、项目、预算、执行位置；无本机许可不自动后台。 普通开放任务使用 OPEN_TASK，不接受旧 OPEN。 首次受理核对原预览、规范化选集、原合成配置、当前生效及截止；持久锁定该引用。同键已受理不重验预览时效或装配最新版。

**示例**

```http
POST /api/v2/tasks HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001

{"submission":{"input":{"kind":"OPEN_TASK","project_ref":"project_001","instruction":"整理已授权的材料","material_refs":[{"id":"material_001","version_id":"material_v1","digest":"sha256:dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"}],"execution_mode":"LOCAL","runtime_config_ref":{"id":"runtime_config_001","version_id":"runtime_config_v1","digest":"sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"},"runtime_resources":[{"kind":"MCP","resource_ref":{"id":"res_orders","version_id":"ver_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"tool_keys":["orders.read"]}]},"preview_digest":"sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}}

HTTP/1.1 202
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
Location: /api/v2/task-operations/operation_001

{"code":0,"message":"success","data":{"operation_id":"operation_001","status":"QUEUED","task_id":"task_001"}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 08. getTask · `GET /api/v2/tasks/{task_id}`

权威：任务中心；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`task.read`；页面：02,06,07,08；时序：01,10,11；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `task_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Task（见Schema） | 是／不可空 | 无默认 | 任务中心权威快照；业务阶段与运行状态分开；operation_id不要求等于id。snapshot_sequence是与快照一致的最后已反映任务事件序号，无事件为0。 图2B：仅投影当前获准交付的确切成果，排队或待核对时artifact_refs为空。执行、停止、适用结算或成果证据未确认不得接纳成功；事件和操作回执不授予下载权。 |

`data` 类型 `Task`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `kind` | 枚举：OPEN_TASK / REQUIREMENT / WORKFLOW / DEVELOPMENT | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `project_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `status` | 枚举：QUEUED / RUNNING / WAITING_APPROVAL / WAITING_EXTERNAL / RECOVERING / CANCEL_REQUESTED / RECONCILING / SUCCEEDED / FAILED / CANCELLED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `stage` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `attempt_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `execution_mode` | 枚举：LOCAL / BACKGROUND | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `operation_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 权威域持久操作ID |
| `material_refs` | 数组&lt;Ref（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 锁定材料ID、版本及摘要，逐项验权 |
| `artifact_refs` | 数组&lt;Ref（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 锁定成果版本引用，逐项验权 |
| `snapshot_sequence` | 整数，0–9007199254740991 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `updated_at` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `allowed_actions` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 仅UI提示，不替代服务端授权 |
| `runtime_profile` | 枚举：MODEL / TEMPLATE_NODES / NO_MODEL | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `runtime_config_ref` | RuntimeConfigRef（见Schema） 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。读取任务中心的runtime_profile；MODEL返回已锁合成配置，TEMPLATE_NODES或NO_MODEL必须为null，按任务kind限制模式；不跟随目录当前版本。

**示例**

```http
GET /api/v2/tasks/task_001 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"id":"task_001","kind":"OPEN_TASK","project_ref":"project_001","status":"QUEUED","stage":"示例名称","attempt_id":"attempt_001","execution_mode":"LOCAL","operation_id":"operation_001","material_refs":[{"id":"material_001","version_id":"material_v1","digest":"sha256:dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"}],"artifact_refs":[],"snapshot_sequence":1,"updated_at":"2026-12-20T04:02:00Z","allowed_actions":["allowed_actions_001"],"runtime_profile":"MODEL","runtime_config_ref":{"id":"effective_config_001","version_id":"effective_config_v1","digest":"sha256:ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"}}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 09. getTaskOperation · `GET /api/v2/task-operations/{operation_id}`

权威：任务中心；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`task.operation.read`；页面：02,07,08,11；时序：01,02,10,11；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `operation_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 权威域持久操作ID |

**Query**

无。

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | TaskOperation（见Schema） | 是／不可空 | 无默认 | 任务操作权威回执；失败码仅为异步事实，不改查询HTTP状态。 |

`data` 类型 `TaskOperation`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `task_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `status` | 枚举：QUEUED / RUNNING / RECONCILING / SUCCEEDED / FAILED / CANCELLED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `failure_code` | 整数，100000–999999 或 null | 是／可空 | 无默认 | 仅 FAILED 填写已登记的任务异步错误码；其他状态为 null。 |
| `updated_at` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。按源系统授权和实际状态返回，禁止控制面保存权威副本。

**示例**

```http
GET /api/v2/task-operations/operation_001 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"id":"operation_001","task_id":"task_001","status":"QUEUED","failure_code":null,"updated_at":"2026-12-20T04:02:00Z"}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 10. listTaskMaterials · `GET /api/v2/task-materials`

权威：知识/制品/任务源；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`material.list`；页面：02,10；时序：—；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

无。

**Query**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `project_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `q` | 字符串，长度1–256 | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `cursor` | 字符串，长度1–2048 | 否／不可空 | 省略不发送 | 绑定主体环境及筛选的游标 |
| `limit` | 整数，1–100 | 否／不可空 | 50 | 单页1–100，默认50 |

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | MaterialList（见Schema） | 是／不可空 | 无默认 | 授权列表；无下一页为null，空items为[]。 |

`data` 类型 `MaterialList`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Material（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；分页按共同游标规则；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。按源系统授权和实际状态返回，禁止控制面保存权威副本。

**示例**

```http
GET /api/v2/task-materials?limit=50 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"items":[{"id":"id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","name":"示例名称","source_ref":"source_ref_001"}],"next_cursor":null}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 11. listTaskEvents · `GET /api/v2/tasks/{task_id}/events`

权威：任务中心；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`task.event.read`；页面：02,07,08,11；时序：01,02,10,11；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `task_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `after_sequence` | 整数，0–9007199254740991 | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `cursor` | 字符串，长度1–2048 | 否／不可空 | 省略不发送 | 绑定主体环境及筛选的游标 |
| `limit` | 整数，1–100 | 否／不可空 | 50 | 单页1–100，默认50 |

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | TaskEventList（见Schema） | 是／不可空 | 无默认 | 授权列表；无下一页为null，空items为[]。 |

`data` 类型 `TaskEventList`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;TaskEvent（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；分页按共同游标规则；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。after_sequence与cursor互斥，同时传返回400003。首次可从0或从任务snapshot_sequence开始；after_sequence为排他下界，翻页只传next_cursor。最后一页之后轮询用最后已应用序号；空页保留原下界。游标失效、断档或水位超前返回409001，先读任务快照，再从snapshot_sequence续读；这只恢复当前状态，不承诺补齐已过期历史。序号从1开始，事件重复按event_id去重。

**示例**

```http
GET /api/v2/tasks/task_001/events?limit=50 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"items":[{"event_id":"event_001","sequence":2,"task_id":"task_001","attempt_id":"attempt_001","type":"STARTED","occurred_at":"2026-12-20T04:02:00Z","summary":"示例说明","artifact_ref":null}],"next_cursor":null}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 12. cancelTask · `POST /api/v2/tasks/{task_id}/cancellations`

权威：任务中心；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`task.cancel`；页面：02,08；时序：01,10；状态：目标·适配核验待完成。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `task_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `reason` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 人可读操作原因，审计时最小化 |

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Task（见Schema） | 是／不可空 | 无默认 | 任务中心权威快照；业务阶段与运行状态分开；operation_id不要求等于id。snapshot_sequence是与快照一致的最后已反映任务事件序号，无事件为0。 图2B：仅投影当前获准交付的确切成果，排队或待核对时artifact_refs为空。执行、停止、适用结算或成果证据未确认不得接纳成功；事件和操作回执不授予下载权。 |

`data` 类型 `Task`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `kind` | 枚举：OPEN_TASK / REQUIREMENT / WORKFLOW / DEVELOPMENT | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `project_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `status` | 枚举：QUEUED / RUNNING / WAITING_APPROVAL / WAITING_EXTERNAL / RECOVERING / CANCEL_REQUESTED / RECONCILING / SUCCEEDED / FAILED / CANCELLED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `stage` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `attempt_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `execution_mode` | 枚举：LOCAL / BACKGROUND | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `operation_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 权威域持久操作ID |
| `material_refs` | 数组&lt;Ref（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 锁定材料ID、版本及摘要，逐项验权 |
| `artifact_refs` | 数组&lt;Ref（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 锁定成果版本引用，逐项验权 |
| `snapshot_sequence` | 整数，0–9007199254740991 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `updated_at` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `allowed_actions` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 仅UI提示，不替代服务端授权 |
| `runtime_profile` | 枚举：MODEL / TEMPLATE_NODES / NO_MODEL | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `runtime_config_ref` | RuntimeConfigRef（见Schema） 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。同步记录取消请求，返回CANCEL_REQUESTED、需权威核对的RECONCILING或已确认终态；不把断链或无Harness领取当作工作流已停止。

**示例**

```http
POST /api/v2/tasks/task_id_001/cancellations HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001

{"reason":"示例说明"}

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"id":"task_id_001","kind":"OPEN_TASK","project_ref":null,"status":"RECONCILING","stage":"CANCEL_REQUESTED","attempt_id":null,"execution_mode":"LOCAL","operation_id":"operation_001","material_refs":[{"id":"id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}],"artifact_refs":[],"snapshot_sequence":1,"updated_at":"2026-12-19T12:00:00Z","allowed_actions":["allowed_actions_001"],"runtime_profile":"MODEL","runtime_config_ref":{"id":"runtime_config_001","version_id":"runtime_config_v1","digest":"sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"}}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 13. continueTask · `POST /api/v2/tasks/{task_id}/continuations`

权威：任务中心；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`task.continue`；页面：02；时序：01；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `task_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `artifact_refs` | 数组&lt;Ref（见Schema）&gt;，1–100 | 是／不可空 | 无默认 | 锁定成果版本引用，逐项验权 |
| `submission` | TaskSubmit（见Schema） | 是／不可空 | 无默认 | 确认客户端原样提交预览返回的规范化输入；服务端重新计算并比对摘要。 |

**Response Headers（HTTP 202）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `Location` | 相对 /api/v2 路径 | 201/202必填 | 无 | 实际可读对象或操作 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | 对象 | 是／不可空 | 无默认 | 根任务ID与操作ID独立；返回任务定位及操作回执。 |

`data` 类型 `TaskAccepted`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `operation_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 权威域持久操作ID |
| `status` | 固定 QUEUED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `task_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 429 | 429003 | 项目周期额度耗尽 | 查看额度或申请调额 |
| 429 | 429004 | 其他额度主体耗尽 | 查看对应账户 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。待联签提案：普通续改锁定父任务与原成果版本并重新授权，首次创建新根、首个尝试和新操作；路径为父任务，回执为新根。原历史不变，重试才沿用原根。 首次受理另核对父任务与确切成果版本；更换模型、资源、版本或工具范围均要重新预览确认，新尝试不修改历史，同键已受理不重验预览。

**示例**

```http
POST /api/v2/tasks/task_001/continuations HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001

{"artifact_refs":[{"id":"id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}],"submission":{"input":{"kind":"OPEN_TASK","project_ref":"project_001","instruction":"整理已授权的材料","material_refs":[{"id":"material_001","version_id":"material_v1","digest":"sha256:dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"}],"execution_mode":"LOCAL","runtime_config_ref":{"id":"runtime_config_001","version_id":"runtime_config_v1","digest":"sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"},"runtime_resources":[{"kind":"MCP","resource_ref":{"id":"res_orders","version_id":"ver_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"tool_keys":["orders.read"]}]},"preview_digest":"sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}}

HTTP/1.1 202
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
Location: /api/v2/task-operations/operation_001

{"code":0,"message":"success","data":{"operation_id":"operation_001","status":"QUEUED","task_id":"task_002"}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 14. claimTask · `POST /api/v2/tasks/{task_id}/claims`

权威：任务中心；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`task.claim`；页面：02,03；时序：01；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `task_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `attempt_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Response Headers（HTTP 201）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `Location` | 相对 /api/v2 路径 | 201/202必填 | 无 | 实际可读对象或操作 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Claim（见Schema） | 是／不可空 | 无默认 | 本人受管设备当前租约；delegation_ref是短期受众限定委托引用，不是运行凭据正文。 |

`data` 类型 `Claim`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `claim_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `task_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `attempt_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `epoch` | 整数，1–9007199254740991 | 是／不可空 | 无默认 | 当前租约纪元，旧纪元无效 |
| `expires_at` | 字符串 / date-time | 是／不可空 | 无默认 | 权威服务端UTC有效期 |
| `delegation_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。仅已批准LOCAL、本机受管会话；设备ID取可信身份；任务域原子发放唯一有效租约。未知按原键恢复，已知领取ID用15复核有效性。 租约返回的delegation_ref为身份域受管执行引导引用，不是网关Bearer或额外授予模型权限；按当前租约领取后才可申请TASK网关委托。

**示例**

```http
POST /api/v2/tasks/task_001/claims HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001

{"attempt_id":"attempt_001"}

HTTP/1.1 201
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
Location: /api/v2/tasks/task_001/claims/claim_001

{"code":0,"message":"success","data":{"claim_id":"claim_001","task_id":"task_001","attempt_id":"attempt_001","epoch":1,"expires_at":"2026-12-20T04:10:00Z","delegation_ref":"delegation_001"}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 15. getClaim · `GET /api/v2/tasks/{task_id}/claims/{claim_id}`

权威：任务中心；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`task.claim.read`；页面：02,03；时序：01；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `task_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `claim_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Claim（见Schema） | 是／不可空 | 无默认 | 本人受管设备当前租约；delegation_ref是短期受众限定委托引用，不是运行凭据正文。 |

`data` 类型 `Claim`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `claim_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `task_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `attempt_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `epoch` | 整数，1–9007199254740991 | 是／不可空 | 无默认 | 当前租约纪元，旧纪元无效 |
| `expires_at` | 字符串 / date-time | 是／不可空 | 无默认 | 权威服务端UTC有效期 |
| `delegation_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。仅当前设备及可信本人会话可读；任务管理者通过任务详情查询状态，不返回其他设备委托。

**示例**

```http
GET /api/v2/tasks/task_001/claims/claim_001 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"claim_id":"claim_001","task_id":"task_001","attempt_id":"attempt_001","epoch":1,"expires_at":"2026-12-20T04:10:00Z","delegation_ref":"delegation_001"}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 16. renewClaim · `POST /api/v2/tasks/{task_id}/claims/{claim_id}/renewals`

权威：任务中心；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`task.claim.renew`；页面：02,03；时序：01；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `task_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `claim_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `epoch` | 整数，1–9007199254740991 | 是／不可空 | 无默认 | 当前租约纪元，旧纪元无效 |

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Claim（见Schema） | 是／不可空 | 无默认 | 本人受管设备当前租约；delegation_ref是短期受众限定委托引用，不是运行凭据正文。 |

`data` 类型 `Claim`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `claim_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `task_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `attempt_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `epoch` | 整数，1–9007199254740991 | 是／不可空 | 无默认 | 当前租约纪元，旧纪元无效 |
| `expires_at` | 字符串 / date-time | 是／不可空 | 无默认 | 权威服务端UTC有效期 |
| `delegation_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。服务端时间判定，旧纪元、失效租约或撤权拒绝。原键恢复后以15核对当前持有权。 租约续期不自动延长委托或网关凭据；凭据直连身份域重新核验，旧纪元均拒绝。

**示例**

```http
POST /api/v2/tasks/task_001/claims/claim_001/renewals HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001

{"epoch":1}

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"claim_id":"claim_001","task_id":"task_001","attempt_id":"attempt_001","epoch":1,"expires_at":"2026-12-20T04:10:00Z","delegation_ref":"delegation_001"}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 17. recordClaimEvent · `POST /api/v2/tasks/{task_id}/claims/{claim_id}/events`

权威：任务中心；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`task.claim.event`；页面：02,03；时序：01；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `task_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `claim_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `event` | ClaimEvent（见Schema） | 是／不可空 | 无默认 | 当前租约的启动和进度；不能代替可信终局。 |

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Task（见Schema） | 是／不可空 | 无默认 | 任务中心权威快照；业务阶段与运行状态分开；operation_id不要求等于id。snapshot_sequence是与快照一致的最后已反映任务事件序号，无事件为0。 图2B：仅投影当前获准交付的确切成果，排队或待核对时artifact_refs为空。执行、停止、适用结算或成果证据未确认不得接纳成功；事件和操作回执不授予下载权。 |

`data` 类型 `Task`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `kind` | 枚举：OPEN_TASK / REQUIREMENT / WORKFLOW / DEVELOPMENT | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `project_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `status` | 枚举：RUNNING / WAITING_APPROVAL / WAITING_EXTERNAL / RECOVERING / CANCEL_REQUESTED / RECONCILING / SUCCEEDED / FAILED / CANCELLED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `stage` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `attempt_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `execution_mode` | 固定 LOCAL | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `operation_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 权威域持久操作ID |
| `material_refs` | 数组&lt;Ref（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 锁定材料ID、版本及摘要，逐项验权 |
| `artifact_refs` | 数组&lt;Ref（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 锁定成果版本引用，逐项验权 |
| `snapshot_sequence` | 整数，0–9007199254740991 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `updated_at` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `allowed_actions` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 仅UI提示，不替代服务端授权 |
| `runtime_profile` | 枚举：MODEL / TEMPLATE_NODES / NO_MODEL | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `runtime_config_ref` | RuntimeConfigRef（见Schema） 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。当前领取先 STARTED（序号1，准备开始）后连续 PROGRESS，按纪元、序号及事件 ID 去重；断档、重复启动及旧纪元拒绝。任务流序号独立，与快照水位原子推进。原键查证，当前快照另读08。

**示例**

```http
POST /api/v2/tasks/task_001/claims/claim_001/events HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001

{"event":{"event_id":"event_001","epoch":1,"sequence":1,"type":"STARTED","summary":"示例说明"}}

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"id":"task_001","kind":"OPEN_TASK","project_ref":"project_001","status":"RUNNING","stage":"示例名称","attempt_id":"attempt_001","execution_mode":"LOCAL","operation_id":"operation_001","material_refs":[{"id":"material_001","version_id":"material_v1","digest":"sha256:dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"}],"artifact_refs":[],"snapshot_sequence":2,"updated_at":"2026-12-20T04:02:00Z","allowed_actions":["allowed_actions_001"],"runtime_profile":"MODEL","runtime_config_ref":{"id":"effective_config_001","version_id":"effective_config_v1","digest":"sha256:ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"}}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 18. completeClaim · `POST /api/v2/tasks/{task_id}/claims/{claim_id}/results`

权威：任务中心；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`task.claim.complete`；页面：02,03；时序：01；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `task_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `claim_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `epoch` | 整数，1–9007199254740991 | 是／不可空 | 无默认 | 当前租约纪元，旧纪元无效 |
| `outcome` | 枚举：SUCCEEDED / FAILED / CANCELLED | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `artifact_refs` | 数组&lt;Ref（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 锁定成果版本引用，逐项验权 |
| `failure_code` | 整数，100000–999999 | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Task（见Schema） | 是／不可空 | 无默认 | 任务中心权威快照；业务阶段与运行状态分开；operation_id不要求等于id。snapshot_sequence是与快照一致的最后已反映任务事件序号，无事件为0。 图2B：仅投影当前获准交付的确切成果，排队或待核对时artifact_refs为空。执行、停止、适用结算或成果证据未确认不得接纳成功；事件和操作回执不授予下载权。 |

`data` 类型 `Task`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `kind` | 枚举：OPEN_TASK / REQUIREMENT / WORKFLOW / DEVELOPMENT | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `project_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `status` | 枚举：RECONCILING / SUCCEEDED / FAILED / CANCELLED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `stage` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `attempt_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `execution_mode` | 固定 LOCAL | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `operation_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 权威域持久操作ID |
| `material_refs` | 数组&lt;Ref（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 锁定材料ID、版本及摘要，逐项验权 |
| `artifact_refs` | 数组&lt;Ref（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 锁定成果版本引用，逐项验权 |
| `snapshot_sequence` | 整数，0–9007199254740991 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `updated_at` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `allowed_actions` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 仅UI提示，不替代服务端授权 |
| `runtime_profile` | 枚举：MODEL / TEMPLATE_NODES / NO_MODEL | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `runtime_config_ref` | RuntimeConfigRef（见Schema） 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。旧纪元不得新写；可信停止、计量及成果保护证据齐备才接纳终态。已持久处理但事实未决返回RECONCILING且无成果，处理未知不返回200。原键仅查原决定，C03待联签：现时获准且原回执全部可见才原样返回，不依赖旧租约；部分不可见整份拒绝，当前状态另读08。

**示例**

```http
POST /api/v2/tasks/task_001/claims/claim_001/results HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001

{"epoch":1,"outcome":"SUCCEEDED","artifact_refs":[{"id":"id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}]}

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"id":"task_001","kind":"OPEN_TASK","project_ref":"project_001","status":"SUCCEEDED","stage":"示例名称","attempt_id":"attempt_001","execution_mode":"LOCAL","operation_id":"operation_001","material_refs":[{"id":"material_001","version_id":"material_v1","digest":"sha256:dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"}],"artifact_refs":[{"id":"id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}],"snapshot_sequence":3,"updated_at":"2026-12-20T04:02:00Z","allowed_actions":["allowed_actions_001"],"runtime_profile":"MODEL","runtime_config_ref":{"id":"effective_config_001","version_id":"effective_config_v1","digest":"sha256:ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"}}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 19. listTaskArtifacts · `GET /api/v2/tasks/{task_id}/artifacts`

权威：任务/制品域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`artifact.list`；页面：02,08；时序：01,12；状态：目标·下游缺口待补。

仅返回任务中心已接纳且当前获准的确切版本。历史展示、续改和签票沿用原 id/version_id/digest，不以逻辑成果的 head 替换。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `task_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `cursor` | 字符串，长度1–2048 | 否／不可空 | 省略不发送 | 绑定主体环境及筛选的游标 |
| `limit` | 整数，1–100 | 否／不可空 | 50 | 单页1–100，默认50 |

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | ArtifactList（见Schema） | 是／不可空 | 无默认 | 授权列表；无下一页为null，空items为[]。 |

`data` 类型 `ArtifactList`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Artifact（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；分页按共同游标规则；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。仅返回任务中心已接纳且当前获准的确切版本。历史展示、续改和签票沿用原 id/version_id/digest，不以逻辑成果的 head 替换。

**示例**

```http
GET /api/v2/tasks/task_id_001/artifacts?limit=50 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"items":[{"id":"id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","name":"示例名称","media_type":"示例名称","size_bytes":1}],"next_cursor":null}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 20. getArtifact · `GET /api/v2/artifacts/{artifact_id}`

权威：制品域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`artifact.read`；页面：02,08,16；时序：01,12；状态：目标·下游缺口待补。

按逻辑成果 ID 返回当前获准的 head 版本。无获准 head 时不选取其他版本；本接口不能用于回读或替换任务已接纳的历史版本。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `artifact_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Artifact（见Schema） | 是／不可空 | 无默认 | 成果版本与元数据；不返回永久或任意下载地址。 |

`data` 类型 `Artifact`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 确切不可变版本ID |
| `digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 权威版本内容SHA-256 |
| `name` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `media_type` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `size_bytes` | 整数，0–9007199254740991 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。按逻辑成果 ID 返回当前获准的 head 版本。无获准 head 时不选取其他版本；本接口不能用于回读或替换任务已接纳的历史版本。

**示例**

```http
GET /api/v2/artifacts/artifact_id_001 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"id":"artifact_id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","name":"示例名称","media_type":"示例名称","size_bytes":1}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 21. issueArtifactTicket · `POST /api/v2/artifacts/{artifact_id}/access-tickets`

权威：制品域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`artifact.access`；页面：02,08,16；时序：01,12；状态：目标·下游缺口待补。

签发及同键重放均重新校验当前身份、设备、文档级权限及确切版本/摘要。票据仍有效且仍获授权时，同键同参返回原票据及原expires_at，不延长；同键异参409002。已过期的同键同参在验权通过后返回409001，不返回旧URL或重新签发；客户端重新确认版本和权限后使用新键申请。客户端不得仅凭409001或message判断过期；只有原票据的权威expires_at已届满，或制品域明确确认该票据过期时，才可按新申请换键；否则保留原键核对。撤权403001（不可见404001），权限依赖不可用503002，均不得返回票据。实际读取及Range/续传请求由受管制品域逐次在线验权并检查票据时效与绑定；撤权或失效拒绝，不得使用可绕过验权的公开直链。文件传输及重签详见§3.4。不经过BFF转存。 成功回执的 artifact.id、version_id、digest 必须与请求路径及正文逐项一致；矛盾回执返回 502001。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `artifact_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 确切不可变版本ID |
| `digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 权威版本内容SHA-256 |
| `action` | 枚举：READ / DOWNLOAD | 是／不可空 | 无默认 | 受权限域按对象和范围核验的动作 |

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Ticket（见Schema） | 是／不可空 | 无默认 | 受限成果读取票据；绑定签发主体、受众、租户、环境、设备、项目、确切版本及摘要、READ/DOWNLOAD动作。expires_at是绝对截止时间，不是授权承诺；每次读取由制品域实时验权，撤权即拒绝新读取。不得将URL当作可转让的永久凭据。 |

`data` 类型 `Ticket`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `url` | 字符串 / uri，匹配 ^https:// | 是／不可空 | 无默认 | 受管HTTPS地址，禁止任意跳转 |
| `expires_at` | 字符串 / date-time | 是／不可空 | 无默认 | 权威服务端UTC有效期 |
| `artifact` | Ref（见Schema） | 是／不可空 | 无默认 | 不可变版本引用；由权威源校验，不能只按名称关联。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。签发及同键重放均重新校验当前身份、设备、文档级权限及确切版本/摘要。票据仍有效且仍获授权时，同键同参返回原票据及原expires_at，不延长；同键异参409002。已过期的同键同参在验权通过后返回409001，不返回旧URL或重新签发；客户端重新确认版本和权限后使用新键申请。客户端不得仅凭409001或message判断过期；只有原票据的权威expires_at已届满，或制品域明确确认该票据过期时，才可按新申请换键；否则保留原键核对。撤权403001（不可见404001），权限依赖不可用503002，均不得返回票据。实际读取及Range/续传请求由受管制品域逐次在线验权并检查票据时效与绑定；撤权或失效拒绝，不得使用可绕过验权的公开直链。文件传输及重签详见§3.4。不经过BFF转存。

**示例**

```http
POST /api/v2/artifacts/artifact_id_001/access-tickets HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001

{"version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","action":"READ"}

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"url":"https://example.invalid/approved","expires_at":"2026-12-19T12:00:00Z","artifact":{"id":"artifact_id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

## 项目与研发

### 22. listProjects · `GET /api/v2/projects`

权威：项目/研发源；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`project.list`；页面：04,05,06；时序：11,13；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

无。

**Query**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `q` | 字符串，长度1–256 | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `cursor` | 字符串，长度1–2048 | 否／不可空 | 省略不发送 | 绑定主体环境及筛选的游标 |
| `limit` | 整数，1–100 | 否／不可空 | 50 | 单页1–100，默认50 |

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | ProjectList（见Schema） | 是／不可空 | 无默认 | 授权列表；无下一页为null，空items为[]。 |

`data` 类型 `ProjectList`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Project（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；分页按共同游标规则；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。按源系统授权和实际状态返回，禁止控制面保存权威副本。

**示例**

```http
GET /api/v2/projects?limit=50 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"items":[{"id":"id_001","name":"示例名称","description":"示例说明","allowed_actions":["allowed_actions_001"]}],"next_cursor":null}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 23. getProject · `GET /api/v2/projects/{project_id}`

权威：项目/研发源；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`project.read`；页面：05,06,09,12；时序：11,13；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `project_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Project（见Schema） | 是／不可空 | 无默认 | 项目源系统的可见项目；动作提示不授予权限。 |

`data` 类型 `Project`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `name` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `description` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `allowed_actions` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 仅UI提示，不替代服务端授权 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。按源系统授权和实际状态返回，禁止控制面保存权威副本。

**示例**

```http
GET /api/v2/projects/project_id_001 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"id":"project_id_001","name":"示例名称","description":"示例说明","allowed_actions":["allowed_actions_001"]}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 24. listProjectTasks · `GET /api/v2/projects/{project_id}/tasks`

权威：任务中心；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`task.list`；页面：05,07,08；时序：11；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `project_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `status` | 枚举：QUEUED / RUNNING / WAITING_APPROVAL / WAITING_EXTERNAL / RECOVERING / CANCEL_REQUESTED / RECONCILING / SUCCEEDED / FAILED / CANCELLED | 否／不可空 | 省略不发送 | 当前权威状态，不由前端推导 |
| `cursor` | 字符串，长度1–2048 | 否／不可空 | 省略不发送 | 绑定主体环境及筛选的游标 |
| `limit` | 整数，1–100 | 否／不可空 | 50 | 单页1–100，默认50 |

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | TaskList（见Schema） | 是／不可空 | 无默认 | 授权列表；无下一页为null，空items为[]。 |

`data` 类型 `TaskList`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Task（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；分页按共同游标规则；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。按源系统授权和实际状态返回，禁止控制面保存权威副本。

**示例**

```http
GET /api/v2/projects/project_id_001/tasks?limit=50 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"items":[{"id":"id_001","kind":"OPEN_TASK","project_ref":null,"status":"QUEUED","stage":"示例名称","attempt_id":null,"execution_mode":"LOCAL","operation_id":"operation_001","material_refs":[{"id":"id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}],"artifact_refs":[],"snapshot_sequence":1,"updated_at":"2026-12-19T12:00:00Z","allowed_actions":["allowed_actions_001"],"runtime_profile":"MODEL","runtime_config_ref":{"id":"runtime_config_001","version_id":"runtime_config_v1","digest":"sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"}}],"next_cursor":null}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 25. listProjectServices · `GET /api/v2/projects/{project_id}/services`

权威：项目/资源域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`project.service.list`；页面：05,09；时序：11；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `project_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `cursor` | 字符串，长度1–2048 | 否／不可空 | 省略不发送 | 绑定主体环境及筛选的游标 |
| `limit` | 整数，1–100 | 否／不可空 | 50 | 单页1–100，默认50 |

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | ResourceList（见Schema） | 是／不可空 | 无默认 | 授权列表；无下一页为null，空items为[]。 |

`data` 类型 `ResourceList`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Resource（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；分页按共同游标规则；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。只从项目ACL及资源域当前发现/管理/消费权限投影SERVICE资源；与listResources相同的脱敏及可用性规则，不因项目成员身份授予服务访问。

**示例**

```http
GET /api/v2/projects/project_id_001/services?limit=50 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"items":[{"id":"id_001","kind":"SERVICE","key":null,"name":"示例名称","description":"示例说明","owner_ref":null,"group_ref":null,"project_ref":null,"origin_ref":null,"risk_level":null,"status":"REGISTERED","allowed_actions":["resource.access.request"],"active_version_id":null,"access_state":"REQUESTABLE","compatibility":"UNKNOWN","runtime_refs":[]}],"next_cursor":null}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 26. requestRequirementReview · `POST /api/v2/requirements/{requirement_id}/reviews`

权威：任务/审批域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`requirement.review`；页面：07；时序：11；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `requirement_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `spec` | Ref（见Schema） | 是／不可空 | 无默认 | 不可变版本引用；由权威源校验，不能只按名称关联。 |
| `evidence` | 数组&lt;Evidence（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `reason` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 人可读操作原因，审计时最小化 |

**Response Headers（HTTP 201）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `Location` | 相对 /api/v2 路径 | 201/202必填 | 无 | 实际可读对象或操作 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Approval（见Schema） | 是／不可空 | 无默认 | 审批域统一投影；按可信动作及对象类型分流，不按ID前缀。 |

`data` 类型 `Approval`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `object_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `object_version` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `input_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 由权威域规范化确认输入计算的SHA-256 |
| `action` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 受权限域按对象和范围核验的动作 |
| `status` | 枚举：PENDING / APPROVED / RETURNED / WITHDRAWN / EXPIRED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `expires_at` | 字符串 / date-time | 是／不可空 | 无默认 | 权威服务端UTC有效期 |
| `allowed_actions` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 仅UI提示，不替代服务端授权 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。绑定确切技术规格与影响清单；后续统一审批决议，禁止另设放行入口。

**示例**

```http
POST /api/v2/requirements/requirement_id_001/reviews HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001

{"spec":{"id":"id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"evidence":[{"kind":"COMMIT","ref":"ref_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}],"reason":"示例说明"}

HTTP/1.1 201
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
Location: /api/v2/approvals/id_001

{"code":0,"message":"success","data":{"id":"id_001","object_id":"object_001","object_version":"object_version_001","input_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","action":"action_001","status":"PENDING","expires_at":"2026-12-19T12:00:00Z","allowed_actions":["allowed_actions_001"]}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 27. getTraceability · `GET /api/v2/requirements/{requirement_id}/traceability`

权威：项目/研发源；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`requirement.trace`；页面：07,08,09；时序：11；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `requirement_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Traceability（见Schema） | 是／不可空 | 无默认 | 受权实时关联规格、评审、代码、测试与发布证据，证据不复制。 |

`data` 类型 `Traceability`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `requirement_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `spec` | Ref（见Schema） | 是／不可空 | 无默认 | 不可变版本引用；由权威源校验，不能只按名称关联。 |
| `evidence` | 数组&lt;Evidence（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `task_ids` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `approval_ids` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。按源系统授权和实际状态返回，禁止控制面保存权威副本。

**示例**

```http
GET /api/v2/requirements/requirement_id_001/traceability HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"requirement_id":"requirement_001","spec":{"id":"id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"evidence":[{"kind":"COMMIT","ref":"ref_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}],"task_ids":["tasks_001"],"approval_ids":["approvals_001"]}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 28. startIndexRun · `POST /api/v2/repositories/{repository_id}/index-runs`

权威：索引/任务域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`repository.index`；页面：09,21；时序：11；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `repository_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `commit_sha` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `path` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `reason` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 人可读操作原因，审计时最小化 |

**Response Headers（HTTP 202）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `Location` | 相对 /api/v2 路径 | 201/202必填 | 无 | 实际可读对象或操作 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | TaskAccepted（见Schema） | 是／不可空 | 无默认 | 根任务ID与操作ID独立；返回任务定位及操作回执。 |

`data` 类型 `TaskAccepted`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `operation_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 权威域持久操作ID |
| `status` | 枚举：QUEUED / ACCEPTED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `task_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。校验仓库路径和提交ACL；索引只读源代码，不复制Git事实。

**示例**

```http
POST /api/v2/repositories/repository_id_001/index-runs HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001

{"commit_sha":"示例名称","path":"示例名称","reason":"示例说明"}

HTTP/1.1 202
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
Location: /api/v2/task-operations/operation_001

{"code":0,"message":"success","data":{"operation_id":"operation_001","status":"QUEUED","task_id":"task_001"}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 29. startDevTask · `POST /api/v2/dev-tasks`

权威：任务中心；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`development.create`；页面：08；时序：11；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |

**Path**

无。

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `requirement_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `spec` | Ref（见Schema） | 是／不可空 | 无默认 | 不可变版本引用；由权威源校验，不能只按名称关联。 |
| `approval_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `repository_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `base_commit` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `paths` | 数组&lt;字符串，长度1–256&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `execution_mode` | 枚举：LOCAL / BACKGROUND | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `runtime_config_ref` | RuntimeConfigRef（见Schema） | 是／不可空 | 无默认 | 仅由任务中心解析的不可变引用。目录返回基础配置；解析后配置锁定基础模型、执行范围、所选资源及依赖、允许工具和绑定代次。引用不是凭据，不含上游地址或厂商Key。 |

**Response Headers（HTTP 202）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `Location` | 相对 /api/v2 路径 | 201/202必填 | 无 | 实际可读对象或操作 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | TaskAccepted（见Schema） | 是／不可空 | 无默认 | 根任务ID与操作ID独立；返回任务定位及操作回执。 |

`data` 类型 `TaskAccepted`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `operation_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 权威域持久操作ID |
| `status` | 枚举：QUEUED / ACCEPTED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `task_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。复核规格审批消费、仓库与路径范围及Git基线；任何Agent不能触发预发/生产。 消费一次技术审批建立准入；同范围子任务允许复用已确认准入，分别验权与幂等。AI研发执行同样显式确认并锁定runtime_config_ref，复核权限及当前生效版本，不得隐式切换。

**示例**

```http
POST /api/v2/dev-tasks HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001

{"requirement_id":"requirement_001","spec":{"id":"id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"approval_id":"approval_001","repository_id":"repository_001","base_commit":"示例名称","paths":["示例名称"],"execution_mode":"LOCAL","runtime_config_ref":{"id":"runtime_config_001","version_id":"runtime_config_v1","digest":"sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"}}

HTTP/1.1 202
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
Location: /api/v2/task-operations/operation_001

{"code":0,"message":"success","data":{"operation_id":"operation_001","status":"QUEUED","task_id":"task_001"}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

## 工作流与待办

### 30. listTemplates · `GET /api/v2/workflow-templates`

权威：模板/任务中心；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`template.list`；页面：10,22；时序：02；状态：目标·适配核验待完成。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

无。

**Query**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `project_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `available` | 布尔 | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `q` | 字符串，长度1–256 | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `cursor` | 字符串，长度1–2048 | 否／不可空 | 省略不发送 | 绑定主体环境及筛选的游标 |
| `limit` | 整数，1–100 | 否／不可空 | 50 | 单页1–100，默认50 |

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | TemplateList（见Schema） | 是／不可空 | 无默认 | 授权列表；无下一页为null，空items为[]。 |

`data` 类型 `TemplateList`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Template（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；分页按共同游标规则；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。员工available=true仅已发布且可发起；管理列表仍需独立授权。

**示例**

```http
GET /api/v2/workflow-templates?limit=50 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"items":[{"id":"id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","name":"示例名称","description":"示例说明"}],"next_cursor":null}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 31. getTemplateVersion · `GET /api/v2/workflow-templates/{template_id}/versions/{version_id}`

权威：模板/任务中心；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`template.read`；页面：10,22；时序：02；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `template_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 确切不可变版本ID |

**Query**

无。

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | 对象 | 是／不可空 | 无默认 | 确切版本及输入约束；不返回节点凭据。 |

`data` 类型 `TemplateVersion`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 确切不可变版本ID |
| `digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 权威版本内容SHA-256 |
| `name` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `inputs` | 数组&lt;InputField（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `approval_policy_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `execution_mode` | 枚举：LOCAL / BACKGROUND | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `launch` | TemplateLaunch（见Schema） | 否／不可空 | 省略不发送 | 待联签。仅31返回；主责服务键对应inputs，预算和期限仅不适用时为null。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 404 | 404002 | 允许披露的资源版本不存在 | 重新选择版本 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。待联签：launch 按确切发布版本和当前权限投影，缺失不开放需要该信息的发起；34 重新核验，不接受客户端回填固定配置。

**示例**

```http
GET /api/v2/workflow-templates/template_id_001/versions/version_id_001 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"id":"template_id_001","version_id":"version_id_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","name":"示例名称","inputs":[{"key":"key_001","label":"示例名称","value_type":"STRING","required":true}],"approval_policy_ref":"approval_policy_ref_001","execution_mode":"LOCAL"}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 32. recommendTemplates · `POST /api/v2/workflow-templates/recommendations`

权威：模板/任务中心；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`template.recommend`；页面：02,10；时序：02；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |

**Path**

无。

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `intent` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `project_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `material_refs` | 数组&lt;Ref（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 锁定材料ID、版本及摘要，逐项验权 |

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | TemplateList（见Schema） | 是／不可空 | 无默认 | 授权列表；无下一页为null，空items为[]。 |

`data` 类型 `TemplateList`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Template（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。只读推荐，最多100个候选；next_cursor固定null是非分页推荐结果，歧义/缺参需用户确认；只推荐当前主体有权发起的已发布模板。

**示例**

```http
POST /api/v2/workflow-templates/recommendations HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json

{"intent":"示例说明","material_refs":[{"id":"id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}]}

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"items":[{"id":"id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","name":"示例名称","description":"示例说明"}],"next_cursor":null}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 33. listFlows · `GET /api/v2/workflow-instances`

权威：模板/任务中心；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`workflow.list`；页面：05,11；时序：02；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

无。

**Query**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `project_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `template_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `cursor` | 字符串，长度1–2048 | 否／不可空 | 省略不发送 | 绑定主体环境及筛选的游标 |
| `limit` | 整数，1–100 | 否／不可空 | 50 | 单页1–100，默认50 |

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | FlowList（见Schema） | 是／不可空 | 无默认 | 授权列表；无下一页为null，空items为[]。 |

`data` 类型 `FlowList`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Flow（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；分页按共同游标规则；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。按源系统授权和实际状态返回，禁止控制面保存权威副本。

**示例**

```http
GET /api/v2/workflow-instances?limit=50 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"items":[{"id":"id_001","task_id":"task_001","template":{"id":"id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"status":"DRAFT","material_refs":[{"id":"id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}],"current_approval":null,"dispatch_status":"NOT_STARTED","dispatch_operation_id":null,"receipt_ref":null,"review_draft":null}],"next_cursor":null}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 34. startFlow · `POST /api/v2/workflow-instances`

权威：模板/任务中心；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`workflow.create`；页面：10,11；时序：02；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |

**Path**

无。

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `input` | FlowInput（见Schema） | 是／不可空 | 无默认 | 提交明确已发布模板和确认输入；任务中心锁定审批策略版本。 |

**Response Headers（HTTP 201）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `Location` | 相对 /api/v2 路径 | 201/202必填 | 无 | 实际可读对象或操作 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Flow（见Schema） | 是／不可空 | 无默认 | 审批、流程及派发分别展示；已批准不等于已派发。尚未建立审批时current_approval为null；重提替换为新申请，旧批准不放行新材料。 |

`data` 类型 `Flow`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `task_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `template` | Ref（见Schema） | 是／不可空 | 无默认 | 不可变版本引用；由权威源校验，不能只按名称关联。 |
| `status` | 枚举：DRAFT / WAITING_MATERIAL_CONFIRMATION / WAITING_APPROVAL / RETURNED / RUNNING / RECONCILING / SUCCEEDED / FAILED / CANCELLED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `material_refs` | 数组&lt;Ref（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 锁定材料ID、版本及摘要，逐项验权 |
| `current_approval` | CurrentApproval（见Schema） 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `dispatch_status` | 枚举：NOT_STARTED / PENDING / DISPATCHED / RECONCILING | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `dispatch_operation_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `receipt_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `review_draft` | ReviewDraft（见Schema） 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 429 | 429003 | 项目周期额度耗尽 | 查看额度或申请调额 |
| 429 | 429004 | 其他额度主体耗尽 | 查看对应账户 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。201只指实例已建；AI子流程/审批/派发未必执行；校验模板、Schema、材料、预算，并重新核对当前主体的流程发起权限。 待联签：按31的项目要求及主责服务输入键核验，固定配置由权威域锁定。 新模板使用大树 Workflow Engine 的确切发布定义与获批节点运行配置。客户端不覆盖模板模型或凭据，任务中心核验后锁定实际运行尝试。

**示例**

```http
POST /api/v2/workflow-instances HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001

{"input":{"template_id":"template_001","template_version_id":"template_version_001","template_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","material_refs":[{"id":"id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}],"inputs":[{"key":"key_001","value":"示例名称"}]}}

HTTP/1.1 201
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
Location: /api/v2/workflow-instances/id_001

{"code":0,"message":"success","data":{"id":"id_001","task_id":"task_001","template":{"id":"id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"status":"DRAFT","material_refs":[{"id":"id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}],"current_approval":null,"dispatch_status":"NOT_STARTED","dispatch_operation_id":null,"receipt_ref":null,"review_draft":null}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 35. getFlow · `GET /api/v2/workflow-instances/{workflow_instance_id}`

权威：模板/任务中心；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`workflow.read`；页面：11,13；时序：02；状态：目标·下游缺口待补。

待材料确认或退回且新稿准备完成时，返回任务中心的 review_draft；未完成返回 null。确认或重提前重新读取此详情与当前 ETag。 回执 id 必须等于路径对象 ID；坐标或决议不符返回 502001，不透出成功数据或 ETag。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `workflow_instance_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `ETag` | 强ETag，带双引号 | 成功必填 | 无 | 当前权威版本 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Flow（见Schema） | 是／不可空 | 无默认 | 审批、流程及派发分别展示；已批准不等于已派发。尚未建立审批时current_approval为null；重提替换为新申请，旧批准不放行新材料。 |

`data` 类型 `Flow`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `task_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `template` | Ref（见Schema） | 是／不可空 | 无默认 | 不可变版本引用；由权威源校验，不能只按名称关联。 |
| `status` | 枚举：DRAFT / WAITING_MATERIAL_CONFIRMATION / WAITING_APPROVAL / RETURNED / RUNNING / RECONCILING / SUCCEEDED / FAILED / CANCELLED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `material_refs` | 数组&lt;Ref（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 锁定材料ID、版本及摘要，逐项验权 |
| `current_approval` | CurrentApproval（见Schema） 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `dispatch_status` | 枚举：NOT_STARTED / PENDING / DISPATCHED / RECONCILING | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `dispatch_operation_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `receipt_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `review_draft` | ReviewDraft（见Schema） 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。待材料确认或退回且新稿准备完成时，返回任务中心的 review_draft；未完成返回 null。确认或重提前重新读取此详情与当前 ETag。

**示例**

```http
GET /api/v2/workflow-instances/workflow_instance_id_001 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
ETag: "rev-1"

{"code":0,"message":"success","data":{"id":"workflow_instance_id_001","task_id":"task_001","template":{"id":"id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"status":"WAITING_MATERIAL_CONFIRMATION","material_refs":[{"id":"id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}],"current_approval":null,"dispatch_status":"NOT_STARTED","dispatch_operation_id":null,"receipt_ref":null,"review_draft":{"resource_id":"resource_001","material_refs":[{"id":"id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}],"scope":{},"submission_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 36. confirmMaterials · `POST /api/v2/workflow-instances/{workflow_instance_id}/material-confirmations`

权威：模板/任务中心；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`workflow.material.confirm`；页面：11,13；时序：02；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |
| `If-Match` | 强ETag，带双引号 | 修改必填 | 无 | 不传400002，版本不符412001 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `workflow_instance_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `material_refs` | 数组&lt;Ref（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 锁定材料ID、版本及摘要，逐项验权 |
| `submission_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `reason` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 人可读操作原因，审计时最小化 |

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | ReviewConfirmation（见Schema） | 是／不可空 | 无默认 | 确认或重提成功时已持久创建唯一审批；未知不得以 200 返回空审批。 |

`data` 类型 `ReviewConfirmation`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `current_approval` | CurrentApproval（见Schema） | 是／不可空 | 无默认 | 当前材料版本的单一审批申请；任一有权资源负责人批准即通过。状态由审批服务给出，客户端不统计负责人决议。退回和拒绝按审批服务的独立规则处理。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 412 | 412001 | If-Match与当前版本不一致 | 重新读取后人工确认 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；必须携带强If-Match；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。确认确切AI送审材料、对应资源和范围；服务端核验资源属于该实例的送审范围，按资源域权威归属解析负责人并由审批服务验权。锁定资源、材料与策略版本后按同键建立一条申请，返回当前审批引用；任一有权负责人批准即通过。

**示例**

```http
POST /api/v2/workflow-instances/workflow_instance_id_001/material-confirmations HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001
If-Match: "rev-1"

{"resource_id":"resource_001","material_refs":[{"id":"id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}],"submission_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","reason":"示例说明"}

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"current_approval":{"approval_id":"approval_001","resource_id":"resource_001","material_version_id":"material_version_001","policy_version_ref":"policy_version_ref_001","status":"PENDING"}}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 37. resubmitFlow · `POST /api/v2/workflow-instances/{workflow_instance_id}/resubmissions`

权威：模板/任务中心；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`workflow.resubmit`；页面：11；时序：02；状态：目标·适配核验待完成。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |
| `If-Match` | 强ETag，带双引号 | 修改必填 | 无 | 不传400002，版本不符412001 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `workflow_instance_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `returned_approval_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `material_refs` | 数组&lt;Ref（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 锁定材料ID、版本及摘要，逐项验权 |
| `reason` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 人可读操作原因，审计时最小化 |
| `submission_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | ReviewConfirmation（见Schema） | 是／不可空 | 无默认 | 确认或重提成功时已持久创建唯一审批；未知不得以 200 返回空审批。 |

`data` 类型 `ReviewConfirmation`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `current_approval` | CurrentApproval（见Schema） | 是／不可空 | 无默认 | 当前材料版本的单一审批申请；任一有权资源负责人批准即通过。状态由审批服务给出，客户端不统计负责人决议。退回和拒绝按审批服务的独立规则处理。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 412 | 412001 | If-Match与当前版本不一致 | 重新读取后人工确认 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；必须携带强If-Match；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。退回后锁新材料版本，建立新审批，旧审批不得覆盖新决议。 重提即显式确认新材料；先关闭旧待办并使原审批不可决策，未知不开放新待办。

**示例**

```http
POST /api/v2/workflow-instances/workflow_instance_id_001/resubmissions HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001
If-Match: "rev-1"

{"returned_approval_id":"returned_approval_001","material_refs":[{"id":"id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}],"reason":"示例说明","submission_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"current_approval":{"approval_id":"approval_001","resource_id":"resource_001","material_version_id":"material_version_001","policy_version_ref":"policy_version_ref_001","status":"PENDING"}}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 38. reconcileDispatch · `POST /api/v2/workflow-instances/{workflow_instance_id}/dispatch-reconciliations`

权威：模板/任务中心；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`workflow.dispatch.reconcile`；页面：11；时序：02；状态：目标·下游缺口待补。

沿用同一派发ID，先源端读回；不可确认时保留待核对，禁止直接标成功。 核对只读原派发事实，不创建新派发。未确认保留 RECONCILING；成功回执必须保留原 operation_id，不得返回 NOT_STARTED。 回执 id 必须等于路径对象 ID；坐标或决议不符返回 502001，不透出成功数据或 ETag。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `workflow_instance_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `operation_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 权威域持久操作ID |
| `reason` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 人可读操作原因，审计时最小化 |

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Flow（见Schema） | 是／不可空 | 无默认 | 审批、流程及派发分别展示；已批准不等于已派发。尚未建立审批时current_approval为null；重提替换为新申请，旧批准不放行新材料。 |

`data` 类型 `Flow`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `task_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `template` | Ref（见Schema） | 是／不可空 | 无默认 | 不可变版本引用；由权威源校验，不能只按名称关联。 |
| `status` | 枚举：DRAFT / WAITING_MATERIAL_CONFIRMATION / WAITING_APPROVAL / RETURNED / RUNNING / RECONCILING / SUCCEEDED / FAILED / CANCELLED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `material_refs` | 数组&lt;Ref（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 锁定材料ID、版本及摘要，逐项验权 |
| `current_approval` | CurrentApproval（见Schema） 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `dispatch_status` | 枚举：NOT_STARTED / PENDING / DISPATCHED / RECONCILING | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `dispatch_operation_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `receipt_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `review_draft` | ReviewDraft（见Schema） 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。沿用同一派发ID，先源端读回；不可确认时保留待核对，禁止直接标成功。

**示例**

```http
POST /api/v2/workflow-instances/workflow_instance_id_001/dispatch-reconciliations HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001

{"operation_id":"operation_001","reason":"示例说明"}

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"id":"workflow_instance_id_001","task_id":"task_001","template":{"id":"id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"status":"RECONCILING","material_refs":[{"id":"id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}],"current_approval":null,"dispatch_status":"RECONCILING","dispatch_operation_id":"operation_001","receipt_ref":null,"review_draft":null}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 39. listTodos · `GET /api/v2/todos`

权威：任务/审批域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`todo.list`；页面：02,13；时序：02,11；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

无。

**Query**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `kind` | 枚举：APPROVAL / TASK / MATERIAL_CONFIRMATION | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `project_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `cursor` | 字符串，长度1–2048 | 否／不可空 | 省略不发送 | 绑定主体环境及筛选的游标 |
| `limit` | 整数，1–100 | 否／不可空 | 50 | 单页1–100，默认50 |

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | TodoList（见Schema） | 是／不可空 | 无默认 | 授权列表；无下一页为null，空items为[]。 |

`data` 类型 `TodoList`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Todo（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；分页按共同游标规则；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。按当前办理资格查询，与计数、详情及办理复用同一规则；不按发起人与办理人是否同部门切分。 待联签：B2审批待办返回review_target，必须与原对象、版本一致；旧项仅用于获准历史查阅。

**示例**

```http
GET /api/v2/todos?limit=50 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"items":[{"id":"id_001","kind":"APPROVAL","object_id":"object_001","object_version":"object_version_001","approval_id":null,"title":"示例名称","project_ref":null,"requester_ref":null,"status":"PENDING","due_at":null,"allowed_actions":["allowed_actions_001"]}],"next_cursor":null}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 40. getTodo · `GET /api/v2/todos/{todo_id}`

权威：任务/审批域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`todo.read`；页面：13；时序：02,11；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `todo_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Todo（见Schema） | 是／不可空 | 无默认 | 按允许办理的对象和版本定位，客户端由kind构造内部深链接，不接受任意URL。不可展示或不适用的项目/发起人引用为null；旧版失效项不得计入待我处理。 |

`data` 类型 `Todo`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `kind` | 枚举：APPROVAL / TASK / MATERIAL_CONFIRMATION | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `object_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `object_version` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `approval_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `title` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `project_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `requester_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `status` | 枚举：PENDING / COMPLETED / INVALIDATED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `due_at` | 字符串 / date-time 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `allowed_actions` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 仅UI提示，不替代服务端授权 |
| `review_target` | ReviewTarget（见Schema） | 否／不可空 | 省略不发送 | 待联签。仅B2审批待办，与待办的对象及版本逐项相等；审批ID不得为空。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。 待联签：B2审批待办返回review_target，必须与原对象、版本一致；旧项仅用于获准历史查阅。

**示例**

```http
GET /api/v2/todos/todo_id_001 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"id":"todo_id_001","kind":"APPROVAL","object_id":"object_001","object_version":"object_version_001","approval_id":null,"title":"示例名称","project_ref":null,"requester_ref":null,"status":"PENDING","due_at":null,"allowed_actions":["allowed_actions_001"]}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 41. getTodoCount · `GET /api/v2/todos/count`

权威：任务/审批域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`todo.count`；页面：02,13；时序：02,11；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

无。

**Query**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `kind` | 枚举：APPROVAL / TASK / MATERIAL_CONFIRMATION | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `project_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Count（见Schema） | 是／不可空 | 无默认 | 源查询计数及统计时点。 |

`data` 类型 `Count`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `count` | 整数，0–9007199254740991 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `as_of` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。按与列表一致的当前办理资格计数；依赖不可用不得回0。

**示例**

```http
GET /api/v2/todos/count HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"count":1,"as_of":"2026-12-19T12:00:00Z"}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 111. createDefinition · `POST /api/v2/workflow-definitions`

权威：Workflow Definition；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`create-definition`；页面：—；时序：—；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |

**Path**

无。

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `name` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `owner_ref` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `initial_dsl` | 对象 | 是／不可空 | 无默认 | 嵌套结构由 Workflow Definition 内部契约校验，控制面不改写。 |
| `layout` | 对象 | 否／不可空 | 省略不发送 | 嵌套结构由 Workflow Definition 内部契约校验，控制面不改写。 |

**Response Headers（HTTP 201）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `Location` | 相对 /api/v2 路径 | 201/202必填 | 无 | 实际可读对象或操作 |
| `ETag` | 强ETag，带双引号 | 成功必填 | 无 | 当前权威版本 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | WorkflowDefinitionCreated（见Schema） | 是／不可空 | 无默认 | 原子建立定义、初始草稿及回执；未封存和未发布。 |

`data` 类型 `WorkflowDefinitionCreated`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `draft` | WorkflowDraft（见Schema） | 是／不可空 | 无默认 | 当前草稿，布局与 DSL 分离。 |
| `operation_id` | 字符串，匹配 ^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$ | 是／不可空 | 无默认 | 权威域持久操作ID |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。映射 Definition §2.1 createWorkflowDefinition；initial_dsl省略workflow_id，服务分配，layout缺省为空对象；允许不完整草稿。Location为公开草稿URI。

**示例**

```http
POST /api/v2/workflow-definitions HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001

{"name":"示例名称","owner_ref":"employee_001","initial_dsl":{"schema_version":"1.0","inputs":{},"outputs":{},"policy":{},"nodes":[{"id":"start","type":"start","node_version":"1"},{"id":"end","type":"end","node_version":"1"}],"edges":[{"source":"start","target":"end"}]}}

HTTP/1.1 201
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
Location: /api/v2/workflow-definitions/10000000-0000-4000-8000-000000000001/draft
ETag: "rev-1"

{"code":0,"message":"success","data":{"draft":{"workflow_id":"10000000-0000-4000-8000-000000000001","name":"示例名称","owner_ref":"employee_001","status":"ACTIVE","updated_at":"2026-12-19T12:00:00Z","dsl":{"schema_version":"1.0","workflow_id":"10000000-0000-4000-8000-000000000001","inputs":{},"outputs":{},"policy":{},"nodes":[{"id":"start","type":"start","node_version":"1"},{"id":"end","type":"end","node_version":"1"}],"edges":[{"source":"start","target":"end"}]},"layout":{},"revision":"1","draft_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"operation_id":"30000000-0000-4000-8000-000000000001"}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 112. listWorkflowDefinitions · `GET /api/v2/workflow-definitions`

权威：Workflow Definition；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`list-definitions`；页面：—；时序：—；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

无。

**Query**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `owner_ref` | 字符串，长度1–256 | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `status` | 枚举：ACTIVE / ARCHIVED | 否／不可空 | 省略不发送 | 当前权威状态，不由前端推导 |
| `limit` | 整数，1–100 | 否／不可空 | 50 | 单页1–100，默认50 |
| `cursor` | 字符串，长度1–2048 | 否／不可空 | 省略不发送 | 绑定主体环境及筛选的游标 |

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | WorkflowDefinitionPage（见Schema） | 是／不可空 | 无默认 | 按 Definition 的权限、筛选及游标分页。 |

`data` 类型 `WorkflowDefinitionPage`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;WorkflowDefinitionSummary（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；分页按共同游标规则；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。仅返回当前可见的定义；status缺省ACTIVE，updated_at及workflow_id降序；游标由 Definition 校验。

**示例**

```http
GET /api/v2/workflow-definitions?limit=50 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"items":[{"workflow_id":"10000000-0000-4000-8000-000000000001","name":"示例名称","owner_ref":"employee_001","status":"ACTIVE","updated_at":"2026-12-19T12:00:00Z"}],"next_cursor":null}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 113. getWorkflowDefinition · `GET /api/v2/workflow-definitions/{workflow_id}`

权威：Workflow Definition；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`read-definition`；页面：—；时序：—；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `workflow_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | WorkflowDefinitionSummary（见Schema） | 是／不可空 | 无默认 | 当前可见的流程定义摘要。 |

`data` 类型 `WorkflowDefinitionSummary`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `workflow_id` | 字符串，匹配 ^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `name` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `owner_ref` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `status` | 枚举：ACTIVE / ARCHIVED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `updated_at` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。映射Definition §2.3，独立元数据权限；无草稿和草稿ETag。

**示例**

```http
GET /api/v2/workflow-definitions/10000000-0000-4000-8000-000000000001 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"workflow_id":"10000000-0000-4000-8000-000000000001","name":"示例名称","owner_ref":"employee_001","status":"ACTIVE","updated_at":"2026-12-19T12:00:00Z"}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 114. getWorkflowDraft · `GET /api/v2/workflow-definitions/{workflow_id}/draft`

权威：Workflow Definition；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`read-draft`；页面：—；时序：—；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `workflow_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `ETag` | 强ETag，带双引号 | 成功必填 | 无 | 当前权威版本 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | WorkflowDraft（见Schema） | 是／不可空 | 无默认 | 当前草稿，布局与 DSL 分离。 |

`data` 类型 `WorkflowDraft`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `workflow_id` | 字符串，匹配 ^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `name` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `owner_ref` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `status` | 枚举：ACTIVE / ARCHIVED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `updated_at` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `dsl` | 对象 | 是／不可空 | 无默认 | 嵌套结构由 Workflow Definition 内部契约校验，控制面不改写。 |
| `layout` | 对象 | 是／不可空 | 无默认 | 嵌套结构由 Workflow Definition 内部契约校验，控制面不改写。 |
| `revision` | 字符串，匹配 ^[1-9][0-9]*$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `draft_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。要求独立的草稿读取权限。

**示例**

```http
GET /api/v2/workflow-definitions/10000000-0000-4000-8000-000000000001/draft HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
ETag: "rev-1"

{"code":0,"message":"success","data":{"workflow_id":"10000000-0000-4000-8000-000000000001","name":"示例名称","owner_ref":"employee_001","status":"ACTIVE","updated_at":"2026-12-19T12:00:00Z","dsl":{"schema_version":"1.0","workflow_id":"10000000-0000-4000-8000-000000000001","inputs":{},"outputs":{},"policy":{},"nodes":[{"id":"start","type":"start","node_version":"1"},{"id":"end","type":"end","node_version":"1"}],"edges":[{"source":"start","target":"end"}]},"layout":{},"revision":"1","draft_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 115. replaceWorkflowDraft · `PUT /api/v2/workflow-definitions/{workflow_id}/draft`

权威：Workflow Definition；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`save`；页面：—；时序：—；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |
| `If-Match` | 强ETag，带双引号 | 修改必填 | 无 | 不传400002，版本不符412001 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `workflow_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `dsl` | 对象 | 是／不可空 | 无默认 | 嵌套结构由 Workflow Definition 内部契约校验，控制面不改写。 |
| `layout` | 对象 | 是／不可空 | 无默认 | 嵌套结构由 Workflow Definition 内部契约校验，控制面不改写。 |

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `ETag` | 强ETag，带双引号 | 成功必填 | 无 | 当前权威版本 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | WorkflowDraftReceipt（见Schema） | 是／不可空 | 无默认 | 持久保存回执；同键同请求返回原修订。 |

`data` 类型 `WorkflowDraftReceipt`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `revision` | 字符串，匹配 ^[1-9][0-9]*$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `draft_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `operation_id` | 字符串，匹配 ^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$ | 是／不可空 | 无默认 | 权威域持久操作ID |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 412 | 412001 | If-Match与当前版本不一致 | 重新读取后人工确认 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；必须携带强If-Match；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。原域原子比较强 ETag；传输结果未知时按原键恢复或查原回执，不自动换键。

**示例**

```http
PUT /api/v2/workflow-definitions/10000000-0000-4000-8000-000000000001/draft HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001
If-Match: "rev-1"

{"dsl":{"schema_version":"1.0","workflow_id":"10000000-0000-4000-8000-000000000001","inputs":{},"outputs":{},"policy":{},"nodes":[{"id":"start","type":"start","node_version":"1"},{"id":"end","type":"end","node_version":"1"}],"edges":[{"source":"start","target":"end"}]},"layout":{}}

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
ETag: "rev-1"

{"code":0,"message":"success","data":{"revision":"1","draft_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","operation_id":"30000000-0000-4000-8000-000000000001"}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 116. validateWorkflowDraft · `POST /api/v2/workflow-definitions/{workflow_id}/validations`

权威：Workflow Definition；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`validate`；页面：—；时序：—；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `workflow_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `revision` | 字符串，匹配 ^[1-9][0-9]*$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `mode` | 枚举：RELEASE | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | WorkflowValidation（见Schema） | 是／不可空 | 无默认 | 已保存当前修订的发布校验，不启动节点；图校验失败仍为200 valid=false。 |

`data` 类型 `WorkflowValidation`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `revision` | 字符串，匹配 ^[1-9][0-9]*$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `mode` | 枚举：RELEASE | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `valid` | 布尔 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `issues` | 数组&lt;WorkflowValidationIssue（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `dependency_manifest` | 数组&lt;WorkflowDependency（见Schema）&gt;，≤100 | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。映射Definition §2.6，仅校验当前已保存修订，W1公开目标限RELEASE；仅诊断无持久业务写，不运行节点。过时修订409001。

**示例**

```http
POST /api/v2/workflow-definitions/10000000-0000-4000-8000-000000000001/validations HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json

{"revision":"1","mode":"RELEASE"}

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"revision":"1","mode":"RELEASE","valid":true,"issues":[{"severity":"ERROR","path":"/nodes/0","node_id":null,"message":"示例说明"}]}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 117. createWorkflowVersion · `POST /api/v2/workflow-definitions/{workflow_id}/versions`

权威：Workflow Definition；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`seal`；页面：—；时序：—；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |
| `If-Match` | 强ETag，带双引号 | 修改必填 | 无 | 不传400002，版本不符412001 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `workflow_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `revision` | 字符串，匹配 ^[1-9][0-9]*$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `purpose` | 枚举：RELEASE_CANDIDATE | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Response Headers（HTTP 201）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `Location` | 相对 /api/v2 路径 | 201/202必填 | 无 | 实际可读对象或操作 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | WorkflowVersionCreated（见Schema） | 是／不可空 | 无默认 | 原子封存发布候选及写回执，原键重放保持原版本。 |

`data` 类型 `WorkflowVersionCreated`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `version` | WorkflowVersionSummary（见Schema） | 是／不可空 | 无默认 | 不可变封存版本摘要，非发布或授权承诺；DEBUG历史可见性由Definition在线验权。 |
| `operation_id` | 字符串，匹配 ^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$ | 是／不可空 | 无默认 | 权威域持久操作ID |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 412 | 412001 | If-Match与当前版本不一致 | 重新读取后人工确认 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；必须携带强If-Match；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。映射Definition §2.7；If-Match来自父定义草稿，不是版本列表标签；原域校验并原子封存候选、锁定依赖。W1公开目标限RELEASE_CANDIDATE；DEBUG封存/运行后续单独接线。不创建任务或发布意图。

**示例**

```http
POST /api/v2/workflow-definitions/10000000-0000-4000-8000-000000000001/versions HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001
If-Match: "rev-1"

{"revision":"1","purpose":"RELEASE_CANDIDATE"}

HTTP/1.1 201
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
Location: /api/v2/workflow-definitions/10000000-0000-4000-8000-000000000001/versions/20000000-0000-4000-8000-000000000001

{"code":0,"message":"success","data":{"version":{"workflow_id":"10000000-0000-4000-8000-000000000001","version_id":"20000000-0000-4000-8000-000000000001","version_no":"1","source_revision":"1","purpose":"RELEASE_CANDIDATE","definition_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","manifest_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","created_at":"2026-12-19T12:00:00Z"},"operation_id":"30000000-0000-4000-8000-000000000001"}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 118. listWorkflowVersions · `GET /api/v2/workflow-definitions/{workflow_id}/versions`

权威：Workflow Definition；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`list-versions`；页面：—；时序：—；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `workflow_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `purpose` | 枚举：RELEASE_CANDIDATE / DEBUG | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `limit` | 整数，1–100 | 否／不可空 | 50 | 单页1–100，默认50 |
| `cursor` | 字符串，长度1–2048 | 否／不可空 | 省略不发送 | 绑定主体环境及筛选的游标 |

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | WorkflowVersionPage（见Schema） | 是／不可空 | 无默认 | 按Definition有权版本、version_no降序及游标分页。 |

`data` 类型 `WorkflowVersionPage`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;WorkflowVersionSummary（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；分页按共同游标规则；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。映射Definition §2.8，按version_no降序，只分页返回当前可见版本，历史DEBUG有权可读，不代表开放调试。

**示例**

```http
GET /api/v2/workflow-definitions/10000000-0000-4000-8000-000000000001/versions?limit=50 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"items":[{"workflow_id":"10000000-0000-4000-8000-000000000001","version_id":"20000000-0000-4000-8000-000000000001","version_no":"1","source_revision":"1","purpose":"RELEASE_CANDIDATE","definition_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","manifest_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","created_at":"2026-12-19T12:00:00Z"}],"next_cursor":null}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 119. getWorkflowVersion · `GET /api/v2/workflow-definitions/{workflow_id}/versions/{version_id}`

权威：Workflow Definition；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`read-version`；页面：—；时序：—；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `workflow_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 确切不可变版本ID |

**Query**

无。

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | WorkflowVersion（见Schema） | 是／不可空 | 无默认 | 仅受权设计态读回指定封存版本，依赖及兼容性为原版本事实，不解析latest。 |

`data` 类型 `WorkflowVersion`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `workflow_id` | 字符串，匹配 ^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `version_id` | 字符串，匹配 ^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$ | 是／不可空 | 无默认 | 确切不可变版本ID |
| `version_no` | 字符串，匹配 ^[1-9][0-9]*$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `source_revision` | 字符串，匹配 ^[1-9][0-9]*$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `purpose` | 枚举：RELEASE_CANDIDATE / DEBUG | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `definition_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `manifest_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `created_at` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `dsl` | 对象 | 是／不可空 | 无默认 | 嵌套结构由 Workflow Definition 内部契约校验，控制面不改写。 |
| `layout` | 对象 | 否／不可空 | 省略不发送 | 嵌套结构由 Workflow Definition 内部契约校验，控制面不改写。 |
| `dependency_manifest` | 数组&lt;WorkflowDependency（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `engine_compatibility` | WorkflowEngineCompatibility（见Schema） | 是／不可空 | 无默认 | 封存时的引擎兼容约束。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 404 | 404002 | 允许披露的资源版本不存在 | 重新选择版本 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。映射Definition §2.9的BFF员工设计态读分支；父子版本匹配、独立审阅权限。非Engine派发授权或任务中心 DEBUG分支。

**示例**

```http
GET /api/v2/workflow-definitions/10000000-0000-4000-8000-000000000001/versions/20000000-0000-4000-8000-000000000001 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"workflow_id":"10000000-0000-4000-8000-000000000001","version_id":"20000000-0000-4000-8000-000000000001","version_no":"1","source_revision":"1","purpose":"RELEASE_CANDIDATE","definition_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","manifest_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","created_at":"2026-12-19T12:00:00Z","dsl":{"schema_version":"1.0","workflow_id":"10000000-0000-4000-8000-000000000001","inputs":{},"outputs":{},"policy":{},"nodes":[{"id":"start","type":"start","node_version":"1"},{"id":"end","type":"end","node_version":"1"}],"edges":[{"source":"start","target":"end"}]},"dependency_manifest":[{"resource_id":"employee_001","version":"employee_001","action":"employee_001"}],"engine_compatibility":{"dsl_schema_version":"示例名称","node_registry_revision":"示例名称","engine_contract_major":"示例名称"}}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 120. submitWorkflowPublication · `POST /api/v2/workflow-definitions/{workflow_id}/versions/{version_id}/publications`

权威：Workflow Definition；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`publish`；页面：—；时序：—；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `workflow_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 确切不可变版本ID |

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `reason` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 人可读操作原因，审计时最小化 |
| `release_target_ref` | WorkflowReleaseTargetRef（见Schema） | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Response Headers（HTTP 202）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `Location` | 相对 /api/v2 路径 | 201/202必填 | 无 | 实际可读对象或操作 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | WorkflowDefinitionAccepted（见Schema） | 是／不可空 | 无默认 | 仅Definition持久受理发布意图；不是发布域QUEUED、审批批准或环境生效。 |

`data` 类型 `WorkflowDefinitionAccepted`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `operation_id` | 字符串，匹配 ^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$ | 是／不可空 | 无默认 | 权威域持久操作ID |
| `status` | 枚举：ACCEPTED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 404 | 404002 | 允许披露的资源版本不存在 | 重新选择版本 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。映射Definition §2.10，只有RELEASE_CANDIDATE；release_target_ref由发布域验权解析为当前环境绑定及批准计划，不能传任意URL或自报生效版本。Definition先持久化意图和稳定下游键；确认本域意图受理才映射公开ACCEPTED，原state由操作GET返回；不表示发布域消费审批或QUEUED。交接未确定查原操作，无ID且保留窗口已确认按原键恢复。

**示例**

```http
POST /api/v2/workflow-definitions/10000000-0000-4000-8000-000000000001/versions/20000000-0000-4000-8000-000000000001/publications HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001

{"reason":"示例说明","release_target_ref":"wrt_001"}

HTTP/1.1 202
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
Location: /api/v2/workflow-definition-operations/30000000-0000-4000-8000-000000000001

{"code":0,"message":"success","data":{"operation_id":"30000000-0000-4000-8000-000000000001","status":"ACCEPTED"}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 121. getWorkflowDefinitionOperation · `GET /api/v2/workflow-definition-operations/{operation_id}`

权威：Workflow Definition；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`read-operation`；页面：—；时序：—；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `operation_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 权威域持久操作ID |

**Query**

无。

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | WorkflowDefinitionReceipt（见Schema） | 是／不可空 | 无默认 | 定义域操作回执。PUBLISH 仅在 CONFIRMED 返回非空 downstream_ref，表示交接确认而非发布生效；其余状态返回 null。仅发布 REJECTED 返回脱敏 failure_reason。 |

`data` 类型 `WorkflowDefinitionReceipt`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `operation_id` | 字符串，匹配 ^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$ | 是／不可空 | 无默认 | 权威域持久操作ID |
| `workflow_id` | 字符串，匹配 ^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `version_id` | 字符串，匹配 ^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$ 或 null | 是／可空 | 无默认 | 确切不可变版本ID |
| `kind` | 枚举：CREATE / SAVE / SEAL / PUBLISH / ARCHIVE | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `state` | 枚举：PENDING / CONFIRMED / REJECTED / RECONCILING | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `downstream_ref` | 字符串，长度1–256 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `created_at` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `updated_at` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `failure_reason` | 枚举：APPROVAL_REJECTED / TARGET_NOT_AVAILABLE / POLICY_DENIED / VERSION_NOT_ELIGIBLE / PUBLISH_REJECTED | 否／不可空 | 省略不发送 | 仅 PUBLISH + REJECTED 的稳定脱敏分类。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。映射Definition §2.11，按对象和范围在线验权；PUBLISH的CONFIRMED仅代表权威交接，downstream_ref须确认是原治理操作ID后复用GET /operations/{operation_id}；RECONCILING不代表成功，禁止自动换键或调用引擎恢复。

**示例**

```http
GET /api/v2/workflow-definition-operations/30000000-0000-4000-8000-000000000001 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"operation_id":"30000000-0000-4000-8000-000000000001","workflow_id":"10000000-0000-4000-8000-000000000001","version_id":"20000000-0000-4000-8000-000000000001","kind":"PUBLISH","state":"CONFIRMED","downstream_ref":"operation_001","created_at":"2026-12-19T12:00:00Z","updated_at":"2026-12-19T12:00:00Z"}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

## 资源与集成

### 42. listResources · `GET /api/v2/resources`

权威：资源域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`resource.list`；页面：14,15,17,18,21,22；时序：03,07,08,14；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

无。

**Query**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `kind` | 枚举：MCP / SKILL / PLUGIN / CODE / SERVICE / WORKFLOW / MODEL / AGENT / KNOWLEDGE_BASE | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `status` | 枚举：REGISTERED / ARCHIVED | 否／不可空 | 省略不发送 | 当前权威状态，不由前端推导 |
| `q` | 字符串，长度1–256 | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `project_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `environment_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 真实环境标识，不以客户端值替代身份 |
| `lane_key` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `available` | 布尔 | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `access_state` | 枚举：AVAILABLE / REQUESTABLE / BLOCKED / NOT_AUTHORIZED | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `compatibility` | 枚举：COMPATIBLE / ADAPTER_REQUIRED / INCOMPATIBLE / UNKNOWN | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `runtime_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `owner_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `group_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `origin_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `cursor` | 字符串，长度1–2048 | 否／不可空 | 省略不发送 | 绑定主体环境及筛选的游标 |
| `limit` | 整数，1–100 | 否／不可空 | 50 | 单页1–100，默认50 |

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | ResourceList（见Schema） | 是／不可空 | 无默认 | 授权列表；无下一页为null，空items为[]。 |

`data` 类型 `ResourceList`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Resource（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；分页按共同游标规则；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。发现、管理、消费权限分离；available=true等价于access_state=AVAILABLE，仅当前已生效、未阻断、兼容且消费获准；false为其余可见项。环境取可信会话，泳道须唯一确定，否则不判AVAILABLE。owner/group/origin/status/runtime等管理筛选须有相应管理动作，禁止借筛选推断隐藏字段；游标绑定主体、范围、条件和水位，每页重新验权。授权或发布事实不可用返回503，不伪造空列表。

**示例**

```http
GET /api/v2/resources?limit=50 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"items":[{"id":"id_001","kind":"MCP","key":null,"name":"示例名称","description":"示例说明","owner_ref":null,"group_ref":null,"project_ref":null,"origin_ref":null,"risk_level":null,"status":"REGISTERED","allowed_actions":["resource.access.request"],"active_version_id":null,"access_state":"REQUESTABLE","compatibility":"UNKNOWN","runtime_refs":[]}],"next_cursor":null}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 43. createResource · `POST /api/v2/resources`

权威：资源域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`resource.create`；页面：18,21,22；时序：03；状态：目标·适配核验待完成。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |

**Path**

无。

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `kind` | 枚举：MCP / SKILL / PLUGIN / CODE / SERVICE / WORKFLOW / MODEL / AGENT / KNOWLEDGE_BASE | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `key` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `name` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `owner_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `group_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `project_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `risk_level` | 枚举：LOW / MEDIUM / HIGH | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `initial_manifest` | ResourceManifest（见Schema） | 是／不可空 | 无默认 | 最小治理引用，不复制原生配置。details按资源kind选择分支，来源和内容摘要经资源域验证；厂商原生Schema适配仍待联调。 |

**Response Headers（HTTP 201）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `Location` | 相对 /api/v2 路径 | 201/202必填 | 无 | 实际可读对象或操作 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Resource（见Schema） | 是／不可空 | 无默认 | 首期纳管九类，按各类型已接通的适配能力开放；WORKER不作为独立资源登记。发现、管理、消费分别验权。仅发现时 key、owner_ref、group_ref、project_ref、origin_ref、risk_level、active_version_id 均为 null，runtime_refs=[]，compatibility=UNKNOWN；description 为审核过的发现摘要而非原清单；allowed_actions仅返回当前有权动作。生效版本仅在可信环境/泳道已确定且获准时返回。AVAILABLE=有消费权且已生效、未阻断、兼容；BLOCKED=有消费权但尚未满足生命周期或兼容门禁；无消费权则按可否申请分别为REQUESTABLE/NOT_AUTHORIZED。权威事实失败返回错误而非伪造状态。隐藏对象不列出。 |

`data` 类型 `Resource`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `kind` | 枚举：MCP / SKILL / PLUGIN / CODE / SERVICE / WORKFLOW / MODEL / AGENT / KNOWLEDGE_BASE | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `key` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `name` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `description` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `owner_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `group_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `project_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `origin_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `risk_level` | 枚举：LOW / MEDIUM / HIGH 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `status` | 枚举：REGISTERED / ARCHIVED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `allowed_actions` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 仅UI提示，不替代服务端授权 |
| `active_version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `access_state` | 枚举：AVAILABLE / REQUESTABLE / BLOCKED / NOT_AUTHORIZED | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `compatibility` | 枚举：COMPATIBLE / ADAPTER_REQUIRED / INCOMPATIBLE / UNKNOWN | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `runtime_refs` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。唯一登记入口；首期纳管九类，按各类型已接通的适配能力开放；WORKER不作为独立资源登记。资源域验证归属与引用ACL、kind与清单分支、来源与摘要；按租户+kind+规范稳定key唯一，原子创建REGISTERED资源和唯一初始DRAFT版本；201不表示审批、授权或生效。原键原参验权后重放，异参409002；不同键碰撞409001，不自动合并或另建。

**示例**

```http
POST /api/v2/resources HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001

{"kind":"MCP","key":"key_001","name":"示例名称","owner_ref":"owner_ref_001","risk_level":"LOW","initial_manifest":{"origin_ref":"origin_ref_001","content_ref":{"id":"id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"description":"示例说明","relations":[{"resource_id":"resource_001","version_id":"version_001","purpose":"示例名称"}],"details":{"kind":"MCP","protocol_version":"示例名称","endpoint_ref":"endpoint_ref_001","tool_keys":["tool_keys_001"]}}}

HTTP/1.1 201
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
Location: /api/v2/resources/id_001

{"code":0,"message":"success","data":{"id":"id_001","kind":"MCP","key":"key_001","name":"示例名称","description":"示例说明","owner_ref":"owner_ref_001","group_ref":null,"project_ref":null,"origin_ref":"origin_ref_001","risk_level":"LOW","status":"REGISTERED","allowed_actions":["resource.read","resource.edit"],"active_version_id":null,"access_state":"NOT_AUTHORIZED","compatibility":"UNKNOWN","runtime_refs":[]}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 44. getResource · `GET /api/v2/resources/{resource_id}`

权威：资源域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`resource.read`；页面：15,18,20,21；时序：03,07,14；状态：目标·适配核验待完成。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `environment_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 真实环境标识，不以客户端值替代身份 |
| `lane_key` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `X-Governance-Revision` | 不透明修订 ID | 写成功必填；详情仅有编辑/移交权时必填 | 无 | 资源域治理修订；不是 HTTP ETag |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Resource（见Schema） | 是／不可空 | 无默认 | 首期纳管九类，按各类型已接通的适配能力开放；WORKER不作为独立资源登记。发现、管理、消费分别验权。仅发现时 key、owner_ref、group_ref、project_ref、origin_ref、risk_level、active_version_id 均为 null，runtime_refs=[]，compatibility=UNKNOWN；description 为审核过的发现摘要而非原清单；allowed_actions仅返回当前有权动作。生效版本仅在可信环境/泳道已确定且获准时返回。AVAILABLE=有消费权且已生效、未阻断、兼容；BLOCKED=有消费权但尚未满足生命周期或兼容门禁；无消费权则按可否申请分别为REQUESTABLE/NOT_AUTHORIZED。权威事实失败返回错误而非伪造状态。隐藏对象不列出。 |

`data` 类型 `Resource`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `kind` | 枚举：MCP / SKILL / PLUGIN / CODE / SERVICE / WORKFLOW / MODEL / AGENT / KNOWLEDGE_BASE | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `key` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `name` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `description` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `owner_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `group_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `project_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `origin_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `risk_level` | 枚举：LOW / MEDIUM / HIGH 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `status` | 枚举：REGISTERED / ARCHIVED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `allowed_actions` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 仅UI提示，不替代服务端授权 |
| `active_version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `access_state` | 枚举：AVAILABLE / REQUESTABLE / BLOCKED / NOT_AUTHORIZED | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `compatibility` | 枚举：COMPATIBLE / ADAPTER_REQUIRED / INCOMPATIBLE / UNKNOWN | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `runtime_refs` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。仅有编辑或移交权限时返回 X-Governance-Revision，从资源域读取，只作编辑/移交前置条件，不是聚合响应的 HTTP 验证器；仅发现投影不返回该头。

**示例**

```http
GET /api/v2/resources/resource_id_001 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
X-Governance-Revision: gov_rev_001

{"code":0,"message":"success","data":{"id":"resource_id_001","kind":"MCP","key":"key_001","name":"示例名称","description":"示例说明","owner_ref":"owner_ref_001","group_ref":null,"project_ref":null,"origin_ref":"origin_ref_001","risk_level":"LOW","status":"REGISTERED","allowed_actions":["resource.read","resource.edit"],"active_version_id":null,"access_state":"NOT_AUTHORIZED","compatibility":"UNKNOWN","runtime_refs":[]}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 45. editResource · `PATCH /api/v2/resources/{resource_id}`

权威：资源域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`resource.edit`；页面：18,20；时序：14；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |
| `If-Governance-Revision` | 不透明修订 ID | 编辑资源或办理移交必填 | 无 | 与资源域当前修订原子比较；缺失400002，不匹配412001 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `name` | 字符串，长度1–256 | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `risk_level` | 枚举：LOW / MEDIUM / HIGH | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `X-Governance-Revision` | 不透明修订 ID | 写成功必填；详情仅有编辑/移交权时必填 | 无 | 资源域治理修订；不是 HTTP ETag |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Resource（见Schema） | 是／不可空 | 无默认 | 首期纳管九类，按各类型已接通的适配能力开放；WORKER不作为独立资源登记。发现、管理、消费分别验权。仅发现时 key、owner_ref、group_ref、project_ref、origin_ref、risk_level、active_version_id 均为 null，runtime_refs=[]，compatibility=UNKNOWN；description 为审核过的发现摘要而非原清单；allowed_actions仅返回当前有权动作。生效版本仅在可信环境/泳道已确定且获准时返回。AVAILABLE=有消费权且已生效、未阻断、兼容；BLOCKED=有消费权但尚未满足生命周期或兼容门禁；无消费权则按可否申请分别为REQUESTABLE/NOT_AUTHORIZED。权威事实失败返回错误而非伪造状态。隐藏对象不列出。 |

`data` 类型 `Resource`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `kind` | 枚举：MCP / SKILL / PLUGIN / CODE / SERVICE / WORKFLOW / MODEL / AGENT / KNOWLEDGE_BASE | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `key` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `name` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `description` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `owner_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `group_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `project_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `origin_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `risk_level` | 枚举：LOW / MEDIUM / HIGH 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `status` | 枚举：REGISTERED / ARCHIVED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `allowed_actions` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 仅UI提示，不替代服务端授权 |
| `active_version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `access_state` | 枚举：AVAILABLE / REQUESTABLE / BLOCKED / NOT_AUTHORIZED | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `compatibility` | 枚举：COMPATIBLE / ADAPTER_REQUIRED / INCOMPATIBLE / UNKNOWN | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `runtime_refs` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 412 | 412001 | If-Match与当前版本不一致 | 重新读取后人工确认 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。仅可改授权元数据；归属通过移交命令，身份键和来源不可变；风险变化使旧批准重新核查。

**示例**

```http
PATCH /api/v2/resources/resource_id_001 HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001
If-Governance-Revision: gov_rev_001

{"name":"新示例名称"}

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
X-Governance-Revision: gov_rev_002

{"code":0,"message":"success","data":{"id":"resource_id_001","kind":"MCP","key":"key_001","name":"新示例名称","description":"示例说明","owner_ref":"owner_ref_001","group_ref":null,"project_ref":null,"origin_ref":"origin_ref_001","risk_level":"LOW","status":"REGISTERED","allowed_actions":["resource.read","resource.edit"],"active_version_id":null,"access_state":"NOT_AUTHORIZED","compatibility":"UNKNOWN","runtime_refs":[]}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 46. transferResource · `POST /api/v2/resources/{resource_id}/transfers`

权威：资源域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`resource.transfer`；页面：20；时序：14；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |
| `If-Governance-Revision` | 不透明修订 ID | 编辑资源或办理移交必填 | 无 | 与资源域当前修订原子比较；缺失400002，不匹配412001 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `new_owner_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `reason` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 人可读操作原因，审计时最小化 |

**Response Headers（HTTP 201）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `Location` | 相对 /api/v2 路径 | 201/202必填 | 无 | 实际可读对象或操作 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Approval（见Schema） | 是／不可空 | 无默认 | 审批域统一投影；按可信动作及对象类型分流，不按ID前缀。 |

`data` 类型 `Approval`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `object_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `object_version` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `input_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 由权威域规范化确认输入计算的SHA-256 |
| `action` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 受权限域按对象和范围核验的动作 |
| `status` | 枚举：PENDING / APPROVED / RETURNED / WITHDRAWN / EXPIRED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `expires_at` | 字符串 / date-time | 是／不可空 | 无默认 | 权威服务端UTC有效期 |
| `allowed_actions` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 仅UI提示，不替代服务端授权 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 412 | 412001 | If-Match与当前版本不一致 | 重新读取后人工确认 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。审批锁原/新负责人和版本；不直接变更归属，旧批准和权限随生效变更重新校验。

**示例**

```http
POST /api/v2/resources/resource_id_001/transfers HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001
If-Governance-Revision: gov_rev_001

{"new_owner_ref":"new_owner_ref_001","reason":"示例说明"}

HTTP/1.1 201
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
Location: /api/v2/approvals/approval_001

{"code":0,"message":"success","data":{"id":"approval_001","object_id":"resource_id_001","object_version":"gov_rev_001","input_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","action":"resource.transfer","status":"PENDING","expires_at":"2026-12-19T12:00:00Z","allowed_actions":["approval.read"]}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 47. fulfillTransfer · `POST /api/v2/resources/{resource_id}/transfer-fulfillments`

权威：资源域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`resource.transfer.fulfill`；页面：20；时序：14；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |
| `If-Governance-Revision` | 不透明修订 ID | 编辑资源或办理移交必填 | 无 | 与资源域当前修订原子比较；缺失400002，不匹配412001 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `approval_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `input_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 由权威域规范化确认输入计算的SHA-256 |

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `X-Governance-Revision` | 不透明修订 ID | 写成功必填；详情仅有编辑/移交权时必填 | 无 | 资源域治理修订；不是 HTTP ETag |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Resource（见Schema） | 是／不可空 | 无默认 | 首期纳管九类，按各类型已接通的适配能力开放；WORKER不作为独立资源登记。发现、管理、消费分别验权。仅发现时 key、owner_ref、group_ref、project_ref、origin_ref、risk_level、active_version_id 均为 null，runtime_refs=[]，compatibility=UNKNOWN；description 为审核过的发现摘要而非原清单；allowed_actions仅返回当前有权动作。生效版本仅在可信环境/泳道已确定且获准时返回。AVAILABLE=有消费权且已生效、未阻断、兼容；BLOCKED=有消费权但尚未满足生命周期或兼容门禁；无消费权则按可否申请分别为REQUESTABLE/NOT_AUTHORIZED。权威事实失败返回错误而非伪造状态。隐藏对象不列出。 |

`data` 类型 `Resource`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `kind` | 枚举：MCP / SKILL / PLUGIN / CODE / SERVICE / WORKFLOW / MODEL / AGENT / KNOWLEDGE_BASE | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `key` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `name` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `description` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `owner_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `group_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `project_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `origin_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `risk_level` | 枚举：LOW / MEDIUM / HIGH 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `status` | 枚举：REGISTERED / ARCHIVED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `allowed_actions` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 仅UI提示，不替代服务端授权 |
| `active_version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `access_state` | 枚举：AVAILABLE / REQUESTABLE / BLOCKED / NOT_AUTHORIZED | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `compatibility` | 枚举：COMPATIBLE / ADAPTER_REQUIRED / INCOMPATIBLE / UNKNOWN | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `runtime_refs` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 412 | 412001 | If-Match与当前版本不一致 | 重新读取后人工确认 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。资源域一次消费、审计后原子更新负责人；权限域处理版本失效。 查原审批及资源治理修订；不能关联原办理时走 §3.5 原键恢复。

**示例**

```http
POST /api/v2/resources/resource_id_001/transfer-fulfillments HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001
If-Governance-Revision: gov_rev_001

{"approval_id":"approval_001","input_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
X-Governance-Revision: gov_rev_002

{"code":0,"message":"success","data":{"id":"resource_id_001","kind":"MCP","key":"key_001","name":"示例名称","description":"示例说明","owner_ref":"new_owner_ref_001","group_ref":null,"project_ref":null,"origin_ref":"origin_ref_001","risk_level":"LOW","status":"REGISTERED","allowed_actions":["resource.read","resource.edit"],"active_version_id":null,"access_state":"NOT_AUTHORIZED","compatibility":"UNKNOWN","runtime_refs":[]}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 48. listResourceVersions · `GET /api/v2/resources/{resource_id}/versions`

权威：资源域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`resource.version.list`；页面：18,21,22；时序：03；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `state` | 枚举：DRAFT / SEALED | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `cursor` | 字符串，长度1–2048 | 否／不可空 | 省略不发送 | 绑定主体环境及筛选的游标 |
| `limit` | 整数，1–100 | 否／不可空 | 50 | 单页1–100，默认50 |

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | VersionList（见Schema） | 是／不可空 | 无默认 | 授权列表；无下一页为null，空items为[]。 |

`data` 类型 `VersionList`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Version（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；分页按共同游标规则；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。按源系统授权和实际状态返回，禁止控制面保存权威副本。

**示例**

```http
GET /api/v2/resources/resource_id_001/versions?limit=50 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"items":[{"id":"id_001","resource_id":"resource_id_001","state":"DRAFT","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","manifest":{"origin_ref":"origin_ref_001","content_ref":{"id":"id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"description":"示例说明","relations":[{"resource_id":"resource_001","version_id":"version_001","purpose":"示例名称"}],"details":{"kind":"MCP","protocol_version":"示例名称","endpoint_ref":"endpoint_ref_001","tool_keys":["tool_keys_001"]}},"registration_approval_id":null}],"next_cursor":null}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 49. createResourceVersion · `POST /api/v2/resources/{resource_id}/versions`

权威：资源域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`resource.version.create`；页面：18,21,22；时序：03；状态：目标·适配核验待完成。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `base_version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `manifest` | ResourceManifest（见Schema） | 是／不可空 | 无默认 | 最小治理引用，不复制原生配置。details按资源kind选择分支，来源和内容摘要经资源域验证；厂商原生Schema适配仍待联调。 |

**Response Headers（HTTP 201）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `Location` | 相对 /api/v2 路径 | 201/202必填 | 无 | 实际可读对象或操作 |
| `ETag` | 强ETag，带双引号 | 成功必填 | 无 | 当前权威版本 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Version（见Schema） | 是／不可空 | 无默认 | 资源版本仅DRAFT/SEALED；registration_approval_id是策略需要时的独立审批引用，不复制审批状态。 |

`data` 类型 `Version`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `state` | 枚举：DRAFT / SEALED | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 权威版本内容SHA-256 |
| `manifest` | ResourceManifest（见Schema） | 是／不可空 | 无默认 | 最小治理引用，不复制原生配置。details按资源kind选择分支，来源和内容摘要经资源域验证；厂商原生Schema适配仍待联调。 |
| `registration_approval_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。按源系统授权和实际状态返回，禁止控制面保存权威副本。

**示例**

```http
POST /api/v2/resources/resource_id_001/versions HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001

{"manifest":{"origin_ref":"origin_ref_001","content_ref":{"id":"id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"description":"示例说明","relations":[{"resource_id":"resource_001","version_id":"version_001","purpose":"示例名称"}],"details":{"kind":"MCP","protocol_version":"示例名称","endpoint_ref":"endpoint_ref_001","tool_keys":["tool_keys_001"]}}}

HTTP/1.1 201
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
Location: /api/v2/resources/resource_id_001/versions/version_id_001
ETag: "rev-1"

{"code":0,"message":"success","data":{"id":"version_id_001","resource_id":"resource_id_001","state":"DRAFT","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","manifest":{"origin_ref":"origin_ref_001","content_ref":{"id":"id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"description":"示例说明","relations":[{"resource_id":"resource_001","version_id":"version_001","purpose":"示例名称"}],"details":{"kind":"MCP","protocol_version":"示例名称","endpoint_ref":"endpoint_ref_001","tool_keys":["tool_keys_001"]}},"registration_approval_id":null}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 50. getResourceVersion · `GET /api/v2/resources/{resource_id}/versions/{version_id}`

权威：资源域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`resource.version.read`；页面：18,19,21,22；时序：03；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 确切不可变版本ID |

**Query**

无。

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `ETag` | 强ETag，带双引号 | 成功必填 | 无 | 当前权威版本 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Version（见Schema） | 是／不可空 | 无默认 | 资源版本仅DRAFT/SEALED；registration_approval_id是策略需要时的独立审批引用，不复制审批状态。 |

`data` 类型 `Version`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `state` | 枚举：DRAFT / SEALED | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 权威版本内容SHA-256 |
| `manifest` | ResourceManifest（见Schema） | 是／不可空 | 无默认 | 最小治理引用，不复制原生配置。details按资源kind选择分支，来源和内容摘要经资源域验证；厂商原生Schema适配仍待联调。 |
| `registration_approval_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 404 | 404002 | 允许披露的资源版本不存在 | 重新选择版本 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。按源系统授权和实际状态返回，禁止控制面保存权威副本。

**示例**

```http
GET /api/v2/resources/resource_id_001/versions/version_id_001 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
ETag: "rev-1"

{"code":0,"message":"success","data":{"id":"version_id_001","resource_id":"resource_id_001","state":"DRAFT","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","manifest":{"origin_ref":"origin_ref_001","content_ref":{"id":"id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"description":"示例说明","relations":[{"resource_id":"resource_001","version_id":"version_001","purpose":"示例名称"}],"details":{"kind":"MCP","protocol_version":"示例名称","endpoint_ref":"endpoint_ref_001","tool_keys":["tool_keys_001"]}},"registration_approval_id":null}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 51. editResourceVersion · `PATCH /api/v2/resources/{resource_id}/versions/{version_id}`

权威：资源域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`resource.version.edit`；页面：18,21,22；时序：03；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |
| `If-Match` | 强ETag，带双引号 | 修改必填 | 无 | 不传400002，版本不符412001 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 确切不可变版本ID |

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `manifest` | ResourceManifest（见Schema） | 是／不可空 | 无默认 | 最小治理引用，不复制原生配置。details按资源kind选择分支，来源和内容摘要经资源域验证；厂商原生Schema适配仍待联调。 |

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `ETag` | 强ETag，带双引号 | 成功必填 | 无 | 当前权威版本 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Version（见Schema） | 是／不可空 | 无默认 | 资源版本仅DRAFT/SEALED；registration_approval_id是策略需要时的独立审批引用，不复制审批状态。 |

`data` 类型 `Version`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `state` | 枚举：DRAFT / SEALED | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 权威版本内容SHA-256 |
| `manifest` | ResourceManifest（见Schema） | 是／不可空 | 无默认 | 最小治理引用，不复制原生配置。details按资源kind选择分支，来源和内容摘要经资源域验证；厂商原生Schema适配仍待联调。 |
| `registration_approval_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 404 | 404002 | 允许披露的资源版本不存在 | 重新选择版本 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 412 | 412001 | If-Match与当前版本不一致 | 重新读取后人工确认 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；必须携带强If-Match；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。仅DRAFT允许替换完整治理引用，原子验证关联；SEALED拒绝409001。

**示例**

```http
PATCH /api/v2/resources/resource_id_001/versions/version_id_001 HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001
If-Match: "rev-1"

{"manifest":{"origin_ref":"origin_ref_001","content_ref":{"id":"id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"description":"示例说明","relations":[{"resource_id":"resource_001","version_id":"version_001","purpose":"示例名称"}],"details":{"kind":"MCP","protocol_version":"示例名称","endpoint_ref":"endpoint_ref_001","tool_keys":["tool_keys_001"]}}}

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
ETag: "rev-1"

{"code":0,"message":"success","data":{"id":"version_id_001","resource_id":"resource_id_001","state":"DRAFT","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","manifest":{"origin_ref":"origin_ref_001","content_ref":{"id":"id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"description":"示例说明","relations":[{"resource_id":"resource_001","version_id":"version_001","purpose":"示例名称"}],"details":{"kind":"MCP","protocol_version":"示例名称","endpoint_ref":"endpoint_ref_001","tool_keys":["tool_keys_001"]}},"registration_approval_id":null}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 52. submitResourceVersion · `POST /api/v2/resources/{resource_id}/versions/{version_id}/submissions`

权威：资源域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`resource.version.seal`；页面：18,22；时序：03；状态：目标·适配核验待完成。

封存只改变 DRAFT→SEALED。200 只返回请求路径指定的同一资源及版本，且 state 必须为 SEALED；矛盾回执返回 502001。独立登记审核按策略由资源域提交审批，封存不等于批准或激活。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |
| `If-Match` | 强ETag，带双引号 | 修改必填 | 无 | 不传400002，版本不符412001 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 确切不可变版本ID |

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `reason` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 人可读操作原因，审计时最小化 |

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `ETag` | 强ETag，带双引号 | 成功必填 | 无 | 当前权威版本 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Version（见Schema） | 是／不可空 | 无默认 | 资源版本仅DRAFT/SEALED；registration_approval_id是策略需要时的独立审批引用，不复制审批状态。 |

`data` 类型 `Version`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `state` | 固定 SEALED | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 权威版本内容SHA-256 |
| `manifest` | ResourceManifest（见Schema） | 是／不可空 | 无默认 | 最小治理引用，不复制原生配置。details按资源kind选择分支，来源和内容摘要经资源域验证；厂商原生Schema适配仍待联调。 |
| `registration_approval_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 404 | 404002 | 允许披露的资源版本不存在 | 重新选择版本 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 412 | 412001 | If-Match与当前版本不一致 | 重新读取后人工确认 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；必须携带强If-Match；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。封存只改变 DRAFT→SEALED。200 只返回请求路径指定的同一资源及版本，且 state 必须为 SEALED；矛盾回执返回 502001。独立登记审核按策略由资源域提交审批，封存不等于批准或激活。

**示例**

```http
POST /api/v2/resources/resource_id_001/versions/version_id_001/submissions HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001
If-Match: "rev-1"

{"reason":"示例说明"}

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
ETag: "rev-1"

{"code":0,"message":"success","data":{"id":"version_id_001","resource_id":"resource_id_001","state":"SEALED","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","manifest":{"origin_ref":"origin_ref_001","content_ref":{"id":"id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"description":"示例说明","relations":[{"resource_id":"resource_001","version_id":"version_001","purpose":"示例名称"}],"details":{"kind":"MCP","protocol_version":"示例名称","endpoint_ref":"endpoint_ref_001","tool_keys":["tool_keys_001"]}},"registration_approval_id":null}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 53. listRelations · `GET /api/v2/resources/{resource_id}/relations`

权威：资源域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`resource.relation.read`；页面：09,15,21；时序：11；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 确切不可变版本ID |
| `cursor` | 字符串，长度1–2048 | 否／不可空 | 省略不发送 | 绑定主体环境及筛选的游标 |
| `limit` | 整数，1–100 | 否／不可空 | 50 | 单页1–100，默认50 |

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | RelationViewList（见Schema） | 是／不可空 | 无默认 | 授权列表；无下一页为null，空items为[]。 |

`data` 类型 `RelationViewList`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;RelationView（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；分页按共同游标规则；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。双向关联按源ACL裁剪；version_id指本端版本，未传则分页查询所有有权版本；方向及本端和对端版本明确。无权对象不泄漏ID或计数。

**示例**

```http
GET /api/v2/resources/resource_id_001/relations?limit=50 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"items":[{"direction":"OUTBOUND","local_version_id":"local_version_001","resource_id":"resource_001","version_id":"version_001","purpose":"示例名称"}],"next_cursor":null}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 54. getReviewContext · `GET /api/v2/resources/{resource_id}/review-context`

权威：Git 适配（企业集成）；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`resource.review.read`；页面：09,21；时序：11；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `commit_sha` | 字符串，长度1–256，匹配 ^(?:[a-f0-9]{40}\|[a-f0-9]{64})$ | 否／不可空 | 省略不发送 | 源支持的完整十六进制提交SHA；省略则读取权威评审基准，不猜测分支。 |

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | ReviewContext（见Schema） | 是／不可空 | 无默认 | 只读 Git 的评审规则、实际提交及 Git 已展示的检查引用；不访问 CI。 |

`data` 类型 `ReviewContext`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `evidence` | 数组&lt;Evidence（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `required_checks` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `as_of` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。按源系统授权和实际状态返回，禁止控制面保存权威副本。

**示例**

```http
GET /api/v2/resources/resource_id_001/review-context?commit_sha=ffffffffffffffffffffffffffffffffffffffff HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"resource_id":"resource_id_001","evidence":[{"kind":"COMMIT","ref":"commit_ffffffffffffffffffffffffffffffffffffffff","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}],"required_checks":["review_required","test_required"],"as_of":"2026-12-20T04:02:00Z"}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 55. listConnections · `GET /api/v2/connections`

权威：集成域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`connection.list`；页面：17,18,21,24；时序：05；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

无。

**Query**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `environment_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 真实环境标识，不以客户端值替代身份 |
| `provider` | 字符串，长度1–256 | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `cursor` | 字符串，长度1–2048 | 否／不可空 | 省略不发送 | 绑定主体环境及筛选的游标 |
| `limit` | 整数，1–100 | 否／不可空 | 50 | 单页1–100，默认50 |

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | ConnectionList（见Schema） | 是／不可空 | 无默认 | 授权列表；无下一页为null，空items为[]。 |

`data` 类型 `ConnectionList`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Connection（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；分页按共同游标规则；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。按源系统授权和实际状态返回，禁止控制面保存权威副本。

**示例**

```http
GET /api/v2/connections?limit=50 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"items":[{"id":"connection_id_001","environment_ref":"test","provider":"GIT","endpoint":"https://git.example.invalid/api","purpose":"测试环境只读仓库与评审事实","enabled":true}],"next_cursor":null}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 56. createConnection · `POST /api/v2/connections`

权威：集成域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`connection.create`；页面：18,21；时序：—；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |

**Path**

无。

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `environment_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 真实环境标识，不以客户端值替代身份 |
| `provider` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `endpoint` | 字符串 / uri，匹配 ^https:// | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `purpose` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `credential_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 经授权的密钥引用，只写不回显 |

**Response Headers（HTTP 201）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `Location` | 相对 /api/v2 路径 | 201/202必填 | 无 | 实际可读对象或操作 |
| `ETag` | 强ETag，带双引号 | 成功必填 | 无 | 当前权威版本 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Connection（见Schema） | 是／不可空 | 无默认 | 已纳管连接元数据，不含密钥及可用的管理凭据。 |

`data` 类型 `Connection`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `environment_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 真实环境标识，不以客户端值替代身份 |
| `provider` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `endpoint` | 字符串 / uri，匹配 ^https:// | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `purpose` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `enabled` | 布尔 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 500 | 500002 | 托管配置错误 | 由责任服务修复 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。引用受管密钥系统已授权项；禁止API Key正文及任意URL，校验目标白名单。

**示例**

```http
POST /api/v2/connections HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001

{"environment_ref":"test","provider":"GIT","endpoint":"https://git.example.invalid/api","purpose":"测试环境只读仓库与评审事实","credential_ref":"managed_credential_001"}

HTTP/1.1 201
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
Location: /api/v2/connections/connection_id_001
ETag: "rev-1"

{"code":0,"message":"success","data":{"id":"connection_id_001","environment_ref":"test","provider":"GIT","endpoint":"https://git.example.invalid/api","purpose":"测试环境只读仓库与评审事实","enabled":true}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 57. getConnection · `GET /api/v2/connections/{connection_id}`

权威：集成域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`connection.read`；页面：18,21,24；时序：—；状态：目标·适配核验待完成。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `connection_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `ETag` | 强ETag，带双引号 | 成功必填 | 无 | 当前权威版本 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Connection（见Schema） | 是／不可空 | 无默认 | 已纳管连接元数据，不含密钥及可用的管理凭据。 |

`data` 类型 `Connection`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `environment_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 真实环境标识，不以客户端值替代身份 |
| `provider` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `endpoint` | 字符串 / uri，匹配 ^https:// | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `purpose` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `enabled` | 布尔 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。按源系统授权和实际状态返回，禁止控制面保存权威副本。

**示例**

```http
GET /api/v2/connections/connection_id_001 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
ETag: "rev-1"

{"code":0,"message":"success","data":{"id":"connection_id_001","environment_ref":"test","provider":"GIT","endpoint":"https://git.example.invalid/api","purpose":"测试环境只读仓库与评审事实","enabled":true}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 58. editConnection · `PATCH /api/v2/connections/{connection_id}`

权威：集成域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`connection.edit`；页面：18,21；时序：—；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |
| `If-Match` | 强ETag，带双引号 | 修改必填 | 无 | 不传400002，版本不符412001 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `connection_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `purpose` | 字符串，长度1–256 | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `enabled` | 布尔 | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `credential_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 经授权的密钥引用，只写不回显 |

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `ETag` | 强ETag，带双引号 | 成功必填 | 无 | 当前权威版本 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Connection（见Schema） | 是／不可空 | 无默认 | 已纳管连接元数据，不含密钥及可用的管理凭据。 |

`data` 类型 `Connection`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `environment_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 真实环境标识，不以客户端值替代身份 |
| `provider` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `endpoint` | 字符串 / uri，匹配 ^https:// | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `purpose` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `enabled` | 布尔 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 412 | 412001 | If-Match与当前版本不一致 | 重新读取后人工确认 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；必须携带强If-Match；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。环境/provider/endpoint变化创建新连接；密钥引用只写不回。

**示例**

```http
PATCH /api/v2/connections/connection_id_001 HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001
If-Match: "rev-1"

{"enabled":false}

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
ETag: "rev-1"

{"code":0,"message":"success","data":{"id":"connection_id_001","environment_ref":"test","provider":"GIT","endpoint":"https://git.example.invalid/api","purpose":"测试环境只读仓库与评审事实","enabled":false}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 59. checkConnection · `POST /api/v2/connections/{connection_id}/checks`

权威：集成域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`connection.check`；页面：18,21,24；时序：05；状态：目标·适配核验待完成。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `connection_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| 无 | — | — | — | 无字段 |

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Check（见Schema） | 是／不可空 | 无默认 | 实际连通性检查；不可用用登记码，不探测任意URL。 |

`data` 类型 `Check`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `status` | 枚举：AVAILABLE / UNAVAILABLE | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `checked_at` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `code` | 整数，0–9007199254740991 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 500 | 500002 | 托管配置错误 | 由责任服务修复 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。只探测已纳管且当前授权连接；无持久副作用，不接受URL。

**示例**

```http
POST /api/v2/connections/connection_id_001/checks HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json

{}

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"status":"AVAILABLE","checked_at":"2026-12-20T04:02:00Z","code":0}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

## 绑定与发布

### 60. listBindings · `GET /api/v2/delivery-bindings`

权威：发布域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`binding.list`；页面：09,19,21；时序：03,04,14；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

无。

**Query**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `environment_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 真实环境标识，不以客户端值替代身份 |
| `lane_key` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `cursor` | 字符串，长度1–2048 | 否／不可空 | 省略不发送 | 绑定主体环境及筛选的游标 |
| `limit` | 整数，1–100 | 否／不可空 | 50 | 单页1–100，默认50 |

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | BindingList（见Schema） | 是／不可空 | 无默认 | 授权列表；无下一页为null，空items为[]。 |

`data` 类型 `BindingList`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Binding（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；分页按共同游标规则；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。按源系统授权和实际状态返回，禁止控制面保存权威副本。

**示例**

```http
GET /api/v2/delivery-bindings?limit=50 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"items":[{"id":"binding_id_001","resource_id":"resource_001","environment_ref":"environment_ref_001","lane_key":"lane_key_001","generation":1,"active_version_id":null,"blocked":false,"block_id":null,"enforcement_status":"NOT_BLOCKED"}],"next_cursor":null}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 61. createBinding · `POST /api/v2/delivery-bindings`

权威：发布域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`binding.create`；页面：21；时序：03,04；状态：目标·适配核验待完成。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |

**Path**

无。

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `environment_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 真实环境标识，不以客户端值替代身份 |
| `lane_key` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Response Headers（HTTP 201）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `Location` | 相对 /api/v2 路径 | 201/202必填 | 无 | 实际可读对象或操作 |
| `ETag` | 强ETag，带双引号 | 成功必填 | 无 | 当前权威版本 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Binding（见Schema） | 是／不可空 | 无默认 | 发布域权威生效版本指针及持久阻断。 已锁定必有阻断ID，入口未全部确认时为PENDING_CONFIRMATION；未锁定时ID为空且为NOT_BLOCKED。 |

`data` 类型 `Binding`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `environment_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 真实环境标识，不以客户端值替代身份 |
| `lane_key` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `generation` | 整数，0–9007199254740991 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `active_version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `blocked` | 布尔 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `block_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `enforcement_status` | 枚举：NOT_BLOCKED / PENDING_CONFIRMATION / CONFIRMED | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。按源系统授权和实际状态返回，禁止控制面保存权威副本。

**示例**

```http
POST /api/v2/delivery-bindings HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001

{"resource_id":"resource_001","environment_ref":"environment_ref_001","lane_key":"lane_key_001"}

HTTP/1.1 201
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
Location: /api/v2/delivery-bindings/binding_id_001
ETag: "rev-1"

{"code":0,"message":"success","data":{"id":"binding_id_001","resource_id":"resource_001","environment_ref":"environment_ref_001","lane_key":"lane_key_001","generation":1,"active_version_id":null,"blocked":false,"block_id":null,"enforcement_status":"NOT_BLOCKED"}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 62. getBinding · `GET /api/v2/delivery-bindings/{binding_id}`

权威：发布域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`binding.read`；页面：19,21；时序：03,04,14；状态：目标·适配核验待完成。

按权威域及当前数据权限读取/办理。 回执 id 必须等于路径对象 ID；坐标或决议不符返回 502001，不透出成功数据或 ETag。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `binding_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `ETag` | 强ETag，带双引号 | 成功必填 | 无 | 当前权威版本 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Binding（见Schema） | 是／不可空 | 无默认 | 发布域权威生效版本指针及持久阻断。 已锁定必有阻断ID，入口未全部确认时为PENDING_CONFIRMATION；未锁定时ID为空且为NOT_BLOCKED。 |

`data` 类型 `Binding`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `environment_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 真实环境标识，不以客户端值替代身份 |
| `lane_key` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `generation` | 整数，0–9007199254740991 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `active_version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `blocked` | 布尔 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `block_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `enforcement_status` | 枚举：NOT_BLOCKED / PENDING_CONFIRMATION / CONFIRMED | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。按源系统授权和实际状态返回，禁止控制面保存权威副本。

**示例**

```http
GET /api/v2/delivery-bindings/binding_id_001 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
ETag: "rev-1"

{"code":0,"message":"success","data":{"id":"binding_id_001","resource_id":"resource_001","environment_ref":"environment_ref_001","lane_key":"lane_key_001","generation":2,"active_version_id":null,"blocked":true,"block_id":"block_001","enforcement_status":"PENDING_CONFIRMATION"}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 63. listBindingVersions · `GET /api/v2/delivery-bindings/{binding_id}/versions`

权威：发布域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`binding.version.list`；页面：19,21；时序：03,04；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `binding_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `cursor` | 字符串，长度1–2048 | 否／不可空 | 省略不发送 | 绑定主体环境及筛选的游标 |
| `limit` | 整数，1–100 | 否／不可空 | 50 | 单页1–100，默认50 |

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | BindingVersionList（见Schema） | 是／不可空 | 无默认 | 授权列表；无下一页为null，空items为[]。 |

`data` 类型 `BindingVersionList`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;BindingVersion（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；分页按共同游标规则；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。按源系统授权和实际状态返回，禁止控制面保存权威副本。

**示例**

```http
GET /api/v2/delivery-bindings/binding_id_001/versions?limit=50 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"items":[{"id":"binding_version_id_001","binding_id":"binding_id_001","state":"DRAFT","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","config":{"targets":[{"target_ref":"target_ref_001","connection_id":"connection_001","required":true}]}}],"next_cursor":null}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 64. createBindingVersion · `POST /api/v2/delivery-bindings/{binding_id}/versions`

权威：发布域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`binding.version.create`；页面：21；时序：03,04；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `binding_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `base_version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `config` | BindingConfig（见Schema） | 是／不可空 | 无默认 | 目标仅使用非 CI 的环境目标及入口。pipeline_ref、test_pipeline_ref、rollback_pipeline_ref 仅保留旧报文形状，目标不得写入或执行。 |

**Response Headers（HTTP 201）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `Location` | 相对 /api/v2 路径 | 201/202必填 | 无 | 实际可读对象或操作 |
| `ETag` | 强ETag，带双引号 | 成功必填 | 无 | 当前权威版本 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | BindingVersion（见Schema） | 是／不可空 | 无默认 | 绑定版本独立于生效版本指针；未确认候选不能封存。 |

`data` 类型 `BindingVersion`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `binding_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `state` | 枚举：DRAFT / SEALED | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 权威版本内容SHA-256 |
| `config` | BindingConfig（见Schema） | 是／不可空 | 无默认 | 目标仅使用非 CI 的环境目标及入口。pipeline_ref、test_pipeline_ref、rollback_pipeline_ref 仅保留旧报文形状，目标不得写入或执行。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。按源系统授权和实际状态返回，禁止控制面保存权威副本。

**示例**

```http
POST /api/v2/delivery-bindings/binding_id_001/versions HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001

{"config":{"targets":[{"target_ref":"target_ref_001","connection_id":"connection_001","required":true}]}}

HTTP/1.1 201
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
Location: /api/v2/delivery-bindings/binding_id_001/versions/binding_version_id_001
ETag: "rev-1"

{"code":0,"message":"success","data":{"id":"binding_version_id_001","binding_id":"binding_id_001","state":"DRAFT","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","config":{"targets":[{"target_ref":"target_ref_001","connection_id":"connection_001","required":true}]}}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 65. getBindingVersion · `GET /api/v2/delivery-bindings/{binding_id}/versions/{binding_version_id}`

权威：发布域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`binding.version.read`；页面：19,21；时序：03,04；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `binding_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `binding_version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `ETag` | 强ETag，带双引号 | 成功必填 | 无 | 当前权威版本 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | BindingVersion（见Schema） | 是／不可空 | 无默认 | 绑定版本独立于生效版本指针；未确认候选不能封存。 |

`data` 类型 `BindingVersion`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `binding_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `state` | 枚举：DRAFT / SEALED | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 权威版本内容SHA-256 |
| `config` | BindingConfig（见Schema） | 是／不可空 | 无默认 | 目标仅使用非 CI 的环境目标及入口。pipeline_ref、test_pipeline_ref、rollback_pipeline_ref 仅保留旧报文形状，目标不得写入或执行。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 404 | 404002 | 允许披露的资源版本不存在 | 重新选择版本 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。按源系统授权和实际状态返回，禁止控制面保存权威副本。

**示例**

```http
GET /api/v2/delivery-bindings/binding_id_001/versions/binding_version_id_001 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
ETag: "rev-1"

{"code":0,"message":"success","data":{"id":"binding_version_id_001","binding_id":"binding_id_001","state":"DRAFT","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","config":{"targets":[{"target_ref":"target_ref_001","connection_id":"connection_001","required":true}]}}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 66. editBindingVersion · `PATCH /api/v2/delivery-bindings/{binding_id}/versions/{binding_version_id}`

权威：发布域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`binding.version.edit`；页面：21；时序：03,04；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |
| `If-Match` | 强ETag，带双引号 | 修改必填 | 无 | 不传400002，版本不符412001 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `binding_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `binding_version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `config` | BindingConfig（见Schema） | 是／不可空 | 无默认 | 目标仅使用非 CI 的环境目标及入口。pipeline_ref、test_pipeline_ref、rollback_pipeline_ref 仅保留旧报文形状，目标不得写入或执行。 |

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `ETag` | 强ETag，带双引号 | 成功必填 | 无 | 当前权威版本 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | BindingVersion（见Schema） | 是／不可空 | 无默认 | 绑定版本独立于生效版本指针；未确认候选不能封存。 |

`data` 类型 `BindingVersion`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `binding_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `state` | 枚举：DRAFT / SEALED | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 权威版本内容SHA-256 |
| `config` | BindingConfig（见Schema） | 是／不可空 | 无默认 | 目标仅使用非 CI 的环境目标及入口。pipeline_ref、test_pipeline_ref、rollback_pipeline_ref 仅保留旧报文形状，目标不得写入或执行。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 404 | 404002 | 允许披露的资源版本不存在 | 重新选择版本 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 412 | 412001 | If-Match与当前版本不一致 | 重新读取后人工确认 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；必须携带强If-Match；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。仅草稿允许编辑；目标不维护流水线字段；封存由提交计划原子校验。

**示例**

```http
PATCH /api/v2/delivery-bindings/binding_id_001/versions/binding_version_id_001 HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001
If-Match: "rev-1"

{"config":{"targets":[{"target_ref":"target_ref_001","connection_id":"connection_001","required":true}]}}

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
ETag: "rev-1"

{"code":0,"message":"success","data":{"id":"binding_id_001","binding_id":"binding_id_001","state":"DRAFT","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","config":{"targets":[{"target_ref":"target_ref_001","connection_id":"connection_001","required":true}]}}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 67. listPipelineCandidates · `GET /api/v2/delivery-bindings/{binding_id}/pipeline-candidates`

权威：历史兼容；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`binding.pipeline.discover`；页面：—；时序：—；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `binding_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `q` | 字符串，长度1–256 | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `cursor` | 字符串，长度1–2048 | 否／不可空 | 省略不发送 | 绑定主体环境及筛选的游标 |
| `limit` | 整数，1–100 | 否／不可空 | 50 | 单页1–100，默认50 |

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | PipelineList（见Schema） | 是／不可空 | 无默认 | 授权列表；无下一页为null，空items为[]。 |

`data` 类型 `PipelineList`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Pipeline（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；分页按共同游标规则；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。已弃用：仅保留旧消费者线规；不接入 CI、不装配目标下游、新页面不得调用。

**示例**

```http
GET /api/v2/delivery-bindings/binding_id_001/pipeline-candidates?limit=50 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"items":[{"id":"pipeline_ref_001","name":"测试部署流水线","available":true,"ambiguous":false}],"next_cursor":null}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 68. previewPlan · `POST /api/v2/delivery-bindings/{binding_id}/plans/preview`

权威：发布域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`release.preview`；页面：19；时序：03,04,14；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `binding_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `input` | PlanInput（见Schema） | 是／不可空 | 无默认 | 发布输入；软件部署必须含不可变制品及当前评审、测试、验收证据；ENABLE必带当前block_id。 |

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Plan（见Schema） | 是／不可空 | 无默认 | 只读实时预览；input_digest覆盖确切输入、版本及摘要、目标、证据、环境泳道及代次；preview_digest绑定原预览、调用者范围及绝对截止。发布域共享短TTL权威记录可按preview_digest取回原预览，不形成待发布计划，也不在BFF留业务记录。 |

`data` 类型 `Plan`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `input` | PlanInput（见Schema） | 是／不可空 | 无默认 | 发布输入；软件部署必须含不可变制品及当前评审、测试、验收证据；ENABLE必带当前block_id。 |
| `input_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 由权威域规范化确认输入计算的SHA-256 |
| `expected_generation` | 整数，0–9007199254740991 | 是／不可空 | 无默认 | 预览的权威发布代次，不得省略或默认 |
| `resource_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `binding_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `binding_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `environment_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 真实环境标识，不以客户端值替代身份 |
| `lane_key` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `targets` | 数组&lt;Target（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `expires_at` | 字符串 / date-time | 是／不可空 | 无默认 | 权威服务端UTC有效期 |
| `preview_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 500 | 500002 | 托管配置错误 | 由责任服务修复 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。无业务写入、审批或外部副作用；发布域可记录共享短TTL预览证据供按preview_digest找回原输入和expires_at。绑定调用者及租户环境、绑定、摘要和代次；不得建待发布计划、部署或新增长期计划权威表；BFF无预览业务表。

**示例**

```http
POST /api/v2/delivery-bindings/binding_id_001/plans/preview HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json

{"input":{"action":"PUBLISH","resource_version_id":"resource_version_001","binding_version_id":"binding_version_001","evidence_refs":[{"kind":"COMMIT","ref":"ref_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}],"reason":"示例说明"}}

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"input":{"action":"PUBLISH","resource_version_id":"resource_version_001","binding_version_id":"binding_version_001","evidence_refs":[{"kind":"COMMIT","ref":"ref_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}],"reason":"示例说明"},"input_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","expected_generation":1,"resource_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","binding_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","binding_id":"binding_001","environment_ref":"environment_ref_001","lane_key":"lane_key_001","targets":[{"target_ref":"target_ref_001","connection_id":"connection_001","required":true}],"expires_at":"2026-12-19T12:00:00Z","preview_digest":"sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 69. submitPlan · `POST /api/v2/delivery-bindings/{binding_id}/submissions`

权威：发布域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`release.submit`；页面：19；时序：03,04,14；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `binding_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `submission` | PlanSubmission（见Schema） | 是／不可空 | 无默认 | 首次提交按preview_digest找回发布域原预览及原截止，核对摘要、代次和当前门禁后封存候选。已受理同键同参当前验权后优先恢复原回执。 |

**Response Headers（HTTP 201）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `Location` | 相对 /api/v2 路径 | 201/202必填 | 无 | 实际可读对象或操作 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Approval（见Schema） | 是／不可空 | 无默认 | 审批域统一投影；按可信动作及对象类型分流，不按ID前缀。 |

`data` 类型 `Approval`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `object_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `object_version` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `input_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 由权威域规范化确认输入计算的SHA-256 |
| `action` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 受权限域按对象和范围核验的动作 |
| `status` | 枚举：PENDING / APPROVED / RETURNED / WITHDRAWN / EXPIRED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `expires_at` | 字符串 / date-time | 是／不可空 | 无默认 | 权威服务端UTC有效期 |
| `allowed_actions` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 仅UI提示，不替代服务端授权 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。首次提交从发布域共享短TTL权威记录找回原preview_digest及原绝对expires_at，不重新签发；当前验权后已受理同键同参优先返回原审批回执，不再核对时效/代次。首次缺记录、过期、摘要或代次变化409001并重新预览；证据源不可用失败关闭。封存候选及锁定完整审批输入；审批不等于部署。

**示例**

```http
POST /api/v2/delivery-bindings/binding_id_001/submissions HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001

{"submission":{"input":{"action":"PUBLISH","resource_version_id":"resource_version_001","binding_version_id":"binding_version_001","evidence_refs":[{"kind":"COMMIT","ref":"ref_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}],"reason":"示例说明"},"input_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","expected_generation":1,"preview_digest":"sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}}

HTTP/1.1 201
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
Location: /api/v2/approvals/id_001

{"code":0,"message":"success","data":{"id":"id_001","object_id":"object_001","object_version":"object_version_001","input_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","action":"action_001","status":"PENDING","expires_at":"2026-12-19T12:00:00Z","allowed_actions":["allowed_actions_001"]}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 70. startPublication · `POST /api/v2/delivery-bindings/{binding_id}/operations`

权威：发布域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`release.execute`；页面：19；时序：03,04,14；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `binding_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `publication` | Publication（见Schema） | 是／不可空 | 无默认 | 消费确切审批输入；不得只传审批ID或省略代次。 |

**Response Headers（HTTP 202）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `Location` | 相对 /api/v2 路径 | 201/202必填 | 无 | 实际可读对象或操作 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | PublicationAccepted（见Schema） | 是／不可空 | 无默认 | 发布执行专用202：审批消费已确认且持久入队；原受理回执为QUEUED，当前状态另查询操作。 |

`data` 类型 `PublicationAccepted`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `operation_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 权威域持久操作ID |
| `status` | 枚举：QUEUED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 500 | 500002 | 托管配置错误 | 由责任服务修复 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。先持久登记 AUTHORIZING、受理审计意图并在线验权，再确认审批消费；原子复核代次及阻断，持久入队后才能返回 202。预发生产仅具名授权人独立触发。 按 §1.1 区分受理和执行审计；消费后门禁变化或持久化可疑时，禁止启动执行或新键消费。

**示例**

```http
POST /api/v2/delivery-bindings/binding_id_001/operations HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001

{"publication":{"approval_id":"approval_001","action":"PUBLISH","resource_version_id":"resource_version_001","binding_version_id":"binding_version_001","input_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","expected_generation":1}}

HTTP/1.1 202
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
Location: /api/v2/operations/operation_001

{"code":0,"message":"success","data":{"operation_id":"operation_001","status":"QUEUED"}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 71. listOperations · `GET /api/v2/operations`

权威：发布域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`release.operation.list`；页面：19；时序：03,04,14；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

无。

**Query**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `binding_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `status` | 枚举：AUTHORIZING / QUEUED / APPLYING / VERIFYING / RECONCILING / SUCCEEDED / FAILED | 否／不可空 | 省略不发送 | 当前权威状态，不由前端推导 |
| `cursor` | 字符串，长度1–2048 | 否／不可空 | 省略不发送 | 绑定主体环境及筛选的游标 |
| `limit` | 整数，1–100 | 否／不可空 | 50 | 单页1–100，默认50 |

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | OperationList（见Schema） | 是／不可空 | 无默认 | 授权列表；无下一页为null，空items为[]。 |

`data` 类型 `OperationList`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Operation（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；分页按共同游标规则；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。按源系统授权和实际状态返回，禁止控制面保存权威副本。

**示例**

```http
GET /api/v2/operations?limit=50 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"items":[{"id":"id_001","binding_id":"binding_001","action":"PUBLISH","resource_id":"resource_001","resource_version_id":"resource_version_001","resource_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","binding_version_id":"binding_version_001","binding_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","status":"QUEUED","expected_generation":1,"verified_generation":null,"approval_id":"approval_001","consumption_ref":"consumption_001","input_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","receipts":[{"target_ref":"target_ref_001","required":true,"status":"PENDING","apply_evidence_ref":null,"readback_evidence_ref":null,"observed_at":null}],"failure_code":null}],"next_cursor":null}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 72. getOperation · `GET /api/v2/operations/{operation_id}`

权威：发布域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`release.operation.read`；页面：19；时序：03,04,14；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `operation_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 权威域持久操作ID |

**Query**

无。

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Operation（见Schema） | 是／不可空 | 无默认 | 发布域持久操作；动作、资源与绑定版本及摘要为受理时锁定的权威事实，不从当前生效版本指针推断。AUTHORIZING/RECONCILING不是成功，证据逐目标返回；确认消费后才可QUEUED，核验生效版本指针后才有verified_generation。 图2A：成功须有非空目标回执，发布域按原操作核验必需目标集合、普通入口覆盖、代次及阻断修订。发布或回滚确认新代次，停用确认拒绝，启用确认恢复门禁及重开；部分确认保持RECONCILING。历史成功不代表当前可用，另查绑定；控制面不推导成功。 |

`data` 类型 `Operation`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `binding_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `action` | 枚举：PUBLISH / ROLLBACK / DISABLE / ENABLE | 是／不可空 | 无默认 | 受权限域按对象和范围核验的动作 |
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `resource_version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `resource_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `binding_version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `binding_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `status` | 枚举：AUTHORIZING / QUEUED / APPLYING / VERIFYING / RECONCILING / SUCCEEDED / FAILED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `expected_generation` | 整数，0–9007199254740991 | 是／不可空 | 无默认 | 预览的权威发布代次，不得省略或默认 |
| `verified_generation` | 整数，0–9007199254740991 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `approval_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `consumption_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `input_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 由权威域规范化确认输入计算的SHA-256 |
| `receipts` | 数组&lt;TargetReceipt（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `failure_code` | 整数，100000–999999 或 null | 是／可空 | 无默认 | 仅FAILED使用已登记且适用于发布动作的六位异步错误码，其他状态为null。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。返回受理锁定的版本、摘要及独立应用/读回证据；原域缺字段时失败关闭，不从当前绑定状态或通用证据推断。

**示例**

```http
GET /api/v2/operations/operation_id_001 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"id":"operation_id_001","binding_id":"binding_001","action":"PUBLISH","resource_id":"resource_001","resource_version_id":"resource_version_001","resource_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","binding_version_id":"binding_version_001","binding_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","status":"QUEUED","expected_generation":1,"verified_generation":null,"approval_id":"approval_001","consumption_ref":"consumption_001","input_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","receipts":[{"target_ref":"target_ref_001","required":true,"status":"PENDING","apply_evidence_ref":null,"readback_evidence_ref":null,"observed_at":null}],"failure_code":null}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 73. reconcileOperation · `POST /api/v2/operations/{operation_id}/reconciliations`

权威：发布域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`release.reconcile`；页面：19；时序：03,04,14；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `operation_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 权威域持久操作ID |

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `reason` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 人可读操作原因，审计时最小化 |
| `evidence_refs` | 数组&lt;Evidence（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Operation（见Schema） | 是／不可空 | 无默认 | 发布域持久操作；动作、资源与绑定版本及摘要为受理时锁定的权威事实，不从当前生效版本指针推断。AUTHORIZING/RECONCILING不是成功，证据逐目标返回；确认消费后才可QUEUED，核验生效版本指针后才有verified_generation。 图2A：成功须有非空目标回执，发布域按原操作核验必需目标集合、普通入口覆盖、代次及阻断修订。发布或回滚确认新代次，停用确认拒绝，启用确认恢复门禁及重开；部分确认保持RECONCILING。历史成功不代表当前可用，另查绑定；控制面不推导成功。 |

`data` 类型 `Operation`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `binding_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `action` | 枚举：PUBLISH / ROLLBACK / DISABLE / ENABLE | 是／不可空 | 无默认 | 受权限域按对象和范围核验的动作 |
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `resource_version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `resource_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `binding_version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `binding_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `status` | 枚举：AUTHORIZING / QUEUED / APPLYING / VERIFYING / RECONCILING / SUCCEEDED / FAILED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `expected_generation` | 整数，0–9007199254740991 | 是／不可空 | 无默认 | 预览的权威发布代次，不得省略或默认 |
| `verified_generation` | 整数，0–9007199254740991 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `approval_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `consumption_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `input_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 由权威域规范化确认输入计算的SHA-256 |
| `receipts` | 数组&lt;TargetReceipt（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `failure_code` | 整数，100000–999999 或 null | 是／可空 | 无默认 | 仅FAILED使用已登记且适用于发布动作的六位异步错误码，其他状态为null。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。同一操作ID独立读回实际目标；若本次核对尚未确认仍返回RECONCILING，不另建发布；仅证实未应用且策略允许才重试。

**示例**

```http
POST /api/v2/operations/operation_id_001/reconciliations HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001

{"reason":"示例说明","evidence_refs":[{"kind":"COMMIT","ref":"ref_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}]}

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"id":"operation_id_001","binding_id":"binding_001","action":"PUBLISH","resource_id":"resource_001","resource_version_id":"resource_version_001","resource_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","binding_version_id":"binding_version_001","binding_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","status":"QUEUED","expected_generation":1,"verified_generation":null,"approval_id":"approval_001","consumption_ref":"consumption_001","input_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","receipts":[{"target_ref":"target_ref_001","required":true,"status":"PENDING","apply_evidence_ref":null,"readback_evidence_ref":null,"observed_at":null}],"failure_code":null}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 74. blockBinding · `POST /api/v2/delivery-bindings/{binding_id}/blocks`

权威：发布域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`release.block`；页面：19；时序：14；状态：目标·下游缺口待补。

持久阻断须与发布代次原子更新，网关逐次拒绝；普通发布/回滚不得解除，ENABLE必须批准当前阻断ID。 记录锁定与运行入口确认分开；后者未知不显示已阻断。 回执 id 必须等于路径对象 ID；坐标或决议不符返回 502001，不透出成功数据或 ETag。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |
| `If-Match` | 强ETag，带双引号 | 修改必填 | 无 | 不传400002，版本不符412001 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `binding_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `reason` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 人可读操作原因，审计时最小化 |

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `ETag` | 强ETag，带双引号 | 成功必填 | 无 | 当前权威版本 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Binding（见Schema） | 是／不可空 | 无默认 | 发布域权威生效版本指针及持久阻断。 已锁定必有阻断ID，入口未全部确认时为PENDING_CONFIRMATION；未锁定时ID为空且为NOT_BLOCKED。 |

`data` 类型 `Binding`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `environment_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 真实环境标识，不以客户端值替代身份 |
| `lane_key` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `generation` | 整数，0–9007199254740991 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `active_version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `blocked` | 布尔 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `block_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `enforcement_status` | 枚举：NOT_BLOCKED / PENDING_CONFIRMATION / CONFIRMED | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 412 | 412001 | If-Match与当前版本不一致 | 重新读取后人工确认 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；必须携带强If-Match；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。持久阻断须与发布代次原子更新，网关逐次拒绝；普通发布/回滚不得解除，ENABLE必须批准当前阻断ID。 记录锁定与运行入口确认分开；后者未知不显示已阻断。

**示例**

```http
POST /api/v2/delivery-bindings/binding_id_001/blocks HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001
If-Match: "rev-1"

{"reason":"示例说明"}

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
ETag: "rev-1"

{"code":0,"message":"success","data":{"id":"binding_id_001","resource_id":"resource_001","environment_ref":"environment_ref_001","lane_key":"lane_key_001","generation":2,"active_version_id":null,"blocked":true,"block_id":"block_001","enforcement_status":"PENDING_CONFIRMATION"}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

## 审批与授权

### 75. listApprovals · `GET /api/v2/approvals`

权威：审批域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`approval.list`；页面：11,13,18,19,20；时序：02,03,07,11,14；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

无。

**Query**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `status` | 枚举：PENDING / APPROVED / RETURNED / WITHDRAWN / EXPIRED | 否／不可空 | 省略不发送 | 当前权威状态，不由前端推导 |
| `object_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `cursor` | 字符串，长度1–2048 | 否／不可空 | 省略不发送 | 绑定主体环境及筛选的游标 |
| `limit` | 整数，1–100 | 否／不可空 | 50 | 单页1–100，默认50 |

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | ApprovalList（见Schema） | 是／不可空 | 无默认 | 授权列表；无下一页为null，空items为[]。 |

`data` 类型 `ApprovalList`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Approval（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；分页按共同游标规则；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。 B2历史按原实例 object_id 分页查获准审批，再按原审批ID读取77及77A，不能使用当前申请替换。显式指定的对象或状态与任一记录不符时整页返回502001。

**示例**

```http
GET /api/v2/approvals?limit=50 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"items":[{"id":"id_001","object_id":"object_001","object_version":"object_version_001","input_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","action":"action_001","status":"PENDING","expires_at":"2026-12-19T12:00:00Z","allowed_actions":["allowed_actions_001"]}],"next_cursor":null}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 76. getApproval · `GET /api/v2/approvals/{approval_id}`

权威：审批域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`approval.read`；页面：11,13,18,19,20；时序：02,03,07,11,14；状态：目标·适配核验待完成。

按权威域及当前数据权限读取/办理。 待联签：仅获准读取原退回决议时返回 return_reason；重提后按旧审批 ID 独立验权。 回执 id 必须等于路径对象 ID；坐标或决议不符返回 502001，不透出成功数据或 ETag。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `approval_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `ETag` | 强ETag，带双引号 | 成功必填 | 无 | 当前权威版本 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | 对象 | 是／不可空 | 无默认 | 审批域统一投影；按可信动作及对象类型分流，不按ID前缀。 |

`data` 类型 `Approval`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `object_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `object_version` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `input_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 由权威域规范化确认输入计算的SHA-256 |
| `action` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 受权限域按对象和范围核验的动作 |
| `status` | 枚举：PENDING / APPROVED / RETURNED / WITHDRAWN / EXPIRED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `expires_at` | 字符串 / date-time | 是／不可空 | 无默认 | 权威服务端UTC有效期 |
| `allowed_actions` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 仅UI提示，不替代服务端授权 |
| `return_reason` | 字符串，长度1–4096 | 否／不可空 | 省略不发送 | 待联签。仅 RETURNED 且原意见获准读取时返回；其他情况省略。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。按源系统授权和实际状态返回，禁止控制面保存权威副本。

**示例**

```http
GET /api/v2/approvals/approval_id_001 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
ETag: "rev-1"

{"code":0,"message":"success","data":{"id":"approval_id_001","object_id":"object_001","object_version":"object_version_001","input_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","action":"action_001","status":"PENDING","expires_at":"2026-12-19T12:00:00Z","allowed_actions":["allowed_actions_001"]}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 77. getApprovalInputs · `GET /api/v2/approvals/{approval_id}/inputs`

权威：审批/任务/资源/发布/权限域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`approval.inputs.read`；页面：11,13,19,20；时序：02,03,07,11,14；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `approval_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

不发送 Body。
**审批输入分支**（移交及B2待联签）

审批锁定的原发布输入，不读取当前候选替代；plan内含理由、版本及摘要、代次、目标、环境泳道、证据和原预览截止；scope由权威授权确认，input_digest须与Approval及plan一致。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `kind` | 枚举：PUBLICATION | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `approval_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `object_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `object_version` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `input_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 由权威域规范化确认输入计算的SHA-256 |
| `scope` | Scope（见Schema） | 是／不可空 | 无默认 | 受限范围，以权限域决策为准 |
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `plan` | Plan（见Schema） | 是／不可空 | 无默认 | 只读实时预览；input_digest覆盖确切输入、版本及摘要、目标、证据、环境泳道及代次；preview_digest绑定原预览、调用者范围及绝对截止。发布域共享短TTL权威记录可按preview_digest取回原预览，不形成待发布计划，也不在BFF留业务记录。 |
| `release_target_ref` | WorkflowReleaseTargetRef（见Schema） | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

授权申请的确切锁定输入，与Approval及当前审批ETag绑定；resource_version_id、tool_key仅在原申请不限定时为null，不能把null推导为通配；expires_at为申请授权截止，不是审批截止。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `kind` | 枚举：RESOURCE_ACCESS | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `approval_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `object_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `object_version` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `input_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 由权威域规范化确认输入计算的SHA-256 |
| `scope` | Scope（见Schema） | 是／不可空 | 无默认 | 受限范围，以权限域决策为准 |
| `subject_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 授权申请或查询对象，不是可信调用方身份 |
| `subject_kind` | 枚举：EMPLOYEE / ORGANIZATION | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `resource_version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `grant_action` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `tool_key` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `expires_at` | 字符串 / date-time | 是／不可空 | 无默认 | 权威服务端UTC有效期 |
| `reason` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 人可读操作原因，审计时最小化 |

待联签。原资源移交快照；object_id 等于 resource_id，object_version 等于 governance_revision。新旧负责人及理由取原申请，缺失或不一致不得办理。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `kind` | 固定 RESOURCE_TRANSFER | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `approval_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `object_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `object_version` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `input_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 由权威域规范化确认输入计算的SHA-256 |
| `scope` | Scope（见Schema） | 是／不可空 | 无默认 | 受限范围，以权限域决策为准 |
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `governance_revision` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `old_owner_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `new_owner_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `reason` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 人可读操作原因，审计时最小化 |

待联签。object_id 为流程实例，object_version 为送审材料版本；原稿、引用、资源、范围、策略和摘要均取原审批。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `kind` | 固定 WORKFLOW_REVIEW | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `approval_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `object_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `object_version` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `input_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 由权威域规范化确认输入计算的SHA-256 |
| `scope` | Scope（见Schema） | 是／不可空 | 无默认 | 受限范围，以权限域决策为准 |
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `material_refs` | 数组&lt;Ref（见Schema）&gt;，1–100 | 是／不可空 | 无默认 | 锁定材料ID、版本及摘要，逐项验权 |
| `review_text` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `submission_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `policy_version_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |


**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `ETag` | 强ETag，带双引号 | 成功必填 | 无 | 当前权威版本 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | ApprovalInputs（见Schema） | 是／不可空 | 无默认 | 独立只读的审批输入投影，按可信对象及动作分支。只在获准审阅完整锁定输入时返回；无权字段不得以伪造值替代；不得包含凭据、密钥、内部URL或可执行令牌。原Approval模型不变。 |

`data` 类型 `ApprovalInputs`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `value` | 以下唯一分支：PublicationApprovalInputs（见Schema） / ResourceAccessApprovalInputs（见Schema） / ResourceTransferApprovalInputs（见Schema） / WorkflowReviewInputs（见Schema） | 是／不可空 | 无默认 | 独立只读的审批输入投影，按可信对象及动作分支。只在获准审阅完整锁定输入时返回；无权字段不得以伪造值替代；不得包含凭据、密钥、内部URL或可执行令牌。原Approval模型不变。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。已验权审批人、独立发布人（只限发布输入）或获准审阅者读取不可变锁定输入；逐项核对源对象/版本与scope披露权限，不能仅凭Approval可见或ID前缀授权。当前ETag与getApproval同源，object_version和input_digest须一致；决议用该ETag作为If-Match，发布执行使用原锁定输入和摘要。移交分支待联签，核对原新旧负责人及治理修订；范围内资源和环境须与原对象及计划一致。其他审批类型明确不支持时409001；不可见404001，权限源故障503002，锁定输入权威不可用503003；禁止回传凭据。 待联签：B2仅按原审批读取WORKFLOW_REVIEW（业务动作workflow.material.confirm）；核对实例、材料版本、摘要、资源、范围、策略及完整原稿。

**示例**

```http
GET /api/v2/approvals/approval_id_001/inputs HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
ETag: "rev-1"

{"code":0,"message":"success","data":{"kind":"PUBLICATION","approval_id":"approval_id_001","object_id":"binding_id_001","object_version":"object_version_001","input_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","scope":{"resource_id":"resource_id_001","environment_ref":"test"},"resource_id":"resource_id_001","plan":{"input":{"action":"PUBLISH","resource_version_id":"resource_version_001","binding_version_id":"binding_version_001","evidence_refs":[{"kind":"COMMIT","ref":"ref_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}],"reason":"示例说明"},"input_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","expected_generation":1,"resource_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","binding_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","binding_id":"binding_id_001","environment_ref":"test","lane_key":"lane_key_001","targets":[{"target_ref":"target_ref_001","connection_id":"connection_001","required":true}],"expires_at":"2026-12-19T12:00:00Z","preview_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 78. decideApproval · `POST /api/v2/approvals/{approval_id}/decisions`

权威：审批域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`approval.decide`；页面：13,19,20；时序：02,03,07,11,14；状态：目标·适配核验待完成。

具名审批人须在提交时重新核对当前办理资格，禁止自批或Agent代办；资源审批由对应资源的有权负责人办理，首个有效批准即通过；后续决议不能重复通过或放行；退回按独立规则处理。摘要必须一致。 回执 action 表示业务动作，不是决议动词。RETURN 返回 RETURNED；资源审批首个有效 APPROVE 返回 APPROVED。其他类型仅在权威策略仍需后续决议时可返回 PENDING，按原审批 ID 调用 77 查询，不重复提交或放行。版本和摘要必须与请求一致。 回执 id 必须等于路径对象 ID；坐标或决议不符返回 502001，不透出成功数据或 ETag。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |
| `If-Match` | 强ETag，带双引号 | 修改必填 | 无 | 不传400002，版本不符412001 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `approval_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `action` | 枚举：APPROVE / RETURN | 是／不可空 | 无默认 | 受权限域按对象和范围核验的动作 |
| `object_version` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `input_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 由权威域规范化确认输入计算的SHA-256 |
| `reason` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 人可读操作原因，审计时最小化 |

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `ETag` | 强ETag，带双引号 | 成功必填 | 无 | 当前权威版本 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Approval（见Schema） | 是／不可空 | 无默认 | 审批域统一投影；按可信动作及对象类型分流，不按ID前缀。 |

`data` 类型 `Approval`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `object_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `object_version` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `input_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 由权威域规范化确认输入计算的SHA-256 |
| `action` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 受权限域按对象和范围核验的动作 |
| `status` | 枚举：PENDING / APPROVED / RETURNED / WITHDRAWN / EXPIRED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `expires_at` | 字符串 / date-time | 是／不可空 | 无默认 | 权威服务端UTC有效期 |
| `allowed_actions` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 仅UI提示，不替代服务端授权 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 412 | 412001 | If-Match与当前版本不一致 | 重新读取后人工确认 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；必须携带强If-Match；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。具名审批人须在提交时重新核对当前办理资格，禁止自批或Agent代办；资源审批由对应资源的有权负责人办理，首个有效批准即通过；后续决议不能重复通过或放行；退回按独立规则处理。摘要必须一致。

**示例**

```http
POST /api/v2/approvals/approval_id_001/decisions HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001
If-Match: "rev-1"

{"action":"APPROVE","object_version":"object_version_001","input_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","reason":"示例说明"}

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
ETag: "rev-1"

{"code":0,"message":"success","data":{"id":"approval_id_001","object_id":"object_001","object_version":"object_version_001","input_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","action":"resource.transfer","status":"APPROVED","expires_at":"2026-12-19T12:00:00Z","allowed_actions":["approval.read"]}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 79. withdrawApproval · `POST /api/v2/approvals/{approval_id}/withdrawals`

权威：审批域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`approval.withdraw`；页面：13,19,20；时序：02,03,07；状态：目标·适配核验待完成。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |
| `If-Match` | 强ETag，带双引号 | 修改必填 | 无 | 不传400002，版本不符412001 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `approval_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `reason` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 人可读操作原因，审计时最小化 |

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `ETag` | 强ETag，带双引号 | 成功必填 | 无 | 当前权威版本 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Approval（见Schema） | 是／不可空 | 无默认 | 审批域统一投影；按可信动作及对象类型分流，不按ID前缀。 |

`data` 类型 `Approval`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `object_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `object_version` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `input_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 由权威域规范化确认输入计算的SHA-256 |
| `action` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 受权限域按对象和范围核验的动作 |
| `status` | 枚举：PENDING / APPROVED / RETURNED / WITHDRAWN / EXPIRED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `expires_at` | 字符串 / date-time | 是／不可空 | 无默认 | 权威服务端UTC有效期 |
| `allowed_actions` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 仅UI提示，不替代服务端授权 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 412 | 412001 | If-Match与当前版本不一致 | 重新读取后人工确认 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；必须携带强If-Match；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。仅未决申请且申请者或获授权人员可撤回。

**示例**

```http
POST /api/v2/approvals/approval_id_001/withdrawals HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001
If-Match: "rev-1"

{"reason":"示例说明"}

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
ETag: "rev-1"

{"code":0,"message":"success","data":{"id":"approval_id_001","object_id":"object_001","object_version":"object_version_001","input_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","action":"action_001","status":"PENDING","expires_at":"2026-12-19T12:00:00Z","allowed_actions":["allowed_actions_001"]}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 80. listRoles · `GET /api/v2/roles`

权威：权限域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`role.list`；页面：20；时序：—；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

无。

**Query**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `cursor` | 字符串，长度1–2048 | 否／不可空 | 省略不发送 | 绑定主体环境及筛选的游标 |
| `limit` | 整数，1–100 | 否／不可空 | 50 | 单页1–100，默认50 |

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | RoleList（见Schema） | 是／不可空 | 无默认 | 授权列表；无下一页为null，空items为[]。 |

`data` 类型 `RoleList`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Role（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；分页按共同游标规则；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。按源系统授权和实际状态返回，禁止控制面保存权威副本。

**示例**

```http
GET /api/v2/roles?limit=50 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"items":[{"id":"id_001","name":"示例名称","actions":["actions_001"]}],"next_cursor":null}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 81. createRole · `POST /api/v2/roles`

权威：权限域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`role.create`；页面：20；时序：—；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |

**Path**

无。

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `name` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `actions` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Response Headers（HTTP 201）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `Location` | 相对 /api/v2 路径 | 201/202必填 | 无 | 实际可读对象或操作 |
| `ETag` | 强ETag，带双引号 | 成功必填 | 无 | 当前权威版本 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Role（见Schema） | 是／不可空 | 无默认 | 权限域角色动作清单，不能靠固定前端角色判权。 |

`data` 类型 `Role`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `name` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `actions` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。按源系统授权和实际状态返回，禁止控制面保存权威副本。

**示例**

```http
POST /api/v2/roles HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001

{"name":"示例名称","actions":["actions_001"]}

HTTP/1.1 201
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
Location: /api/v2/roles/id_001
ETag: "rev-1"

{"code":0,"message":"success","data":{"id":"id_001","name":"示例名称","actions":["actions_001"]}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 82. getRole · `GET /api/v2/roles/{role_id}`

权威：权限域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`role.read`；页面：20；时序：—；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `role_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `ETag` | 强ETag，带双引号 | 成功必填 | 无 | 当前权威版本 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Role（见Schema） | 是／不可空 | 无默认 | 权限域角色动作清单，不能靠固定前端角色判权。 |

`data` 类型 `Role`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `name` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `actions` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。按源系统授权和实际状态返回，禁止控制面保存权威副本。

**示例**

```http
GET /api/v2/roles/role_id_001 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
ETag: "rev-1"

{"code":0,"message":"success","data":{"id":"role_id_001","name":"示例名称","actions":["actions_001"]}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 83. editRole · `PATCH /api/v2/roles/{role_id}`

权威：权限域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`role.edit`；页面：20；时序：—；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |
| `If-Match` | 强ETag，带双引号 | 修改必填 | 无 | 不传400002，版本不符412001 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `role_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `name` | 字符串，长度1–256 | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `actions` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `ETag` | 强ETag，带双引号 | 成功必填 | 无 | 当前权威版本 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Role（见Schema） | 是／不可空 | 无默认 | 权限域角色动作清单，不能靠固定前端角色判权。 |

`data` 类型 `Role`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `name` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `actions` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 412 | 412001 | If-Match与当前版本不一致 | 重新读取后人工确认 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；必须携带强If-Match；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。按源系统授权和实际状态返回，禁止控制面保存权威副本。

**示例**

```http
PATCH /api/v2/roles/role_id_001 HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001
If-Match: "rev-1"

{"name":"新角色名称"}

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
ETag: "rev-1"

{"code":0,"message":"success","data":{"id":"role_id_001","name":"示例名称","actions":["actions_001"]}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 84. listRoleBindings · `GET /api/v2/role-bindings`

权威：权限域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`role.binding.list`；页面：20；时序：—；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

无。

**Query**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `role_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `subject_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 授权申请或查询对象，不是可信调用方身份 |
| `subject_kind` | 枚举：EMPLOYEE / ORGANIZATION | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `cursor` | 字符串，长度1–2048 | 否／不可空 | 省略不发送 | 绑定主体环境及筛选的游标 |
| `limit` | 整数，1–100 | 否／不可空 | 50 | 单页1–100，默认50 |

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | RoleBindingList（见Schema） | 是／不可空 | 无默认 | 授权列表；无下一页为null，空items为[]。 |

`data` 类型 `RoleBindingList`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;RoleBinding（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；分页按共同游标规则；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。按源系统授权和实际状态返回，禁止控制面保存权威副本。

**示例**

```http
GET /api/v2/role-bindings?limit=50 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"items":[{"id":"id_001","role_id":"role_001","subject_ref":"subject_ref_001","scope":{},"expires_at":"2026-12-19T12:00:00Z","status":"ACTIVE","subject_kind":"EMPLOYEE"}],"next_cursor":null}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 85. createRoleBinding · `POST /api/v2/role-bindings`

权威：权限域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`role.binding.create`；页面：20；时序：—；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |

**Path**

无。

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `role_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `subject_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 授权申请或查询对象，不是可信调用方身份 |
| `subject_kind` | 枚举：EMPLOYEE / ORGANIZATION | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `scope` | Scope（见Schema） | 是／不可空 | 无默认 | 受限范围，以权限域决策为准 |
| `expires_at` | 字符串 / date-time | 是／不可空 | 无默认 | 权威服务端UTC有效期 |
| `reason` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 人可读操作原因，审计时最小化 |

**Response Headers（HTTP 201）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `Location` | 相对 /api/v2 路径 | 201/202必填 | 无 | 实际可读对象或操作 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | RoleBinding（见Schema） | 是／不可空 | 无默认 | 角色绑定及有效期，权限域在线复核。组织绑定存组织引用，执行时验证当前成员关系，不展开成个人绑定。新记录返回明确主体类型。 |

`data` 类型 `RoleBinding`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `role_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `subject_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 授权申请或查询对象，不是可信调用方身份 |
| `subject_kind` | 枚举：EMPLOYEE / ORGANIZATION | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `scope` | Scope（见Schema） | 是／不可空 | 无默认 | 受限范围，以权限域决策为准 |
| `expires_at` | 字符串 / date-time | 是／不可空 | 无默认 | 权威服务端UTC有效期 |
| `status` | 枚举：ACTIVE / REVOKED / EXPIRED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。省略 subject_kind 按兼容的 EMPLOYEE 请求处理；ORGANIZATION 须校验权威组织引用及操作者对该范围的管理权限。

**示例**

```http
POST /api/v2/role-bindings HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001

{"role_id":"role_001","subject_ref":"subject_ref_001","scope":{},"expires_at":"2026-12-19T12:00:00Z","reason":"示例说明","subject_kind":"EMPLOYEE"}

HTTP/1.1 201
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
Location: /api/v2/role-bindings/id_001

{"code":0,"message":"success","data":{"id":"id_001","role_id":"role_001","subject_ref":"subject_ref_001","scope":{},"expires_at":"2026-12-19T12:00:00Z","status":"ACTIVE","subject_kind":"EMPLOYEE"}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 86. getRoleBinding · `GET /api/v2/role-bindings/{role_binding_id}`

权威：权限域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`role.binding.read`；页面：20；时序：—；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `role_binding_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `ETag` | 强ETag，带双引号 | 成功必填 | 无 | 当前权威版本 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | RoleBinding（见Schema） | 是／不可空 | 无默认 | 角色绑定及有效期，权限域在线复核。组织绑定存组织引用，执行时验证当前成员关系，不展开成个人绑定。新记录返回明确主体类型。 |

`data` 类型 `RoleBinding`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `role_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `subject_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 授权申请或查询对象，不是可信调用方身份 |
| `subject_kind` | 枚举：EMPLOYEE / ORGANIZATION | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `scope` | Scope（见Schema） | 是／不可空 | 无默认 | 受限范围，以权限域决策为准 |
| `expires_at` | 字符串 / date-time | 是／不可空 | 无默认 | 权威服务端UTC有效期 |
| `status` | 枚举：ACTIVE / REVOKED / EXPIRED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。按源系统授权和实际状态返回，禁止控制面保存权威副本。

**示例**

```http
GET /api/v2/role-bindings/role_binding_id_001 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
ETag: "rev-1"

{"code":0,"message":"success","data":{"id":"role_binding_id_001","role_id":"role_001","subject_ref":"subject_ref_001","scope":{},"expires_at":"2026-12-19T12:00:00Z","status":"ACTIVE","subject_kind":"EMPLOYEE"}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 87. revokeRoleBinding · `POST /api/v2/role-bindings/{role_binding_id}/revocations`

权威：权限域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`role.binding.revoke`；页面：20；时序：—；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |
| `If-Match` | 强ETag，带双引号 | 修改必填 | 无 | 不传400002，版本不符412001 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `role_binding_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `reason` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 人可读操作原因，审计时最小化 |

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | RoleBinding（见Schema） | 是／不可空 | 无默认 | 角色绑定及有效期，权限域在线复核。组织绑定存组织引用，执行时验证当前成员关系，不展开成个人绑定。新记录返回明确主体类型。 |

`data` 类型 `RoleBinding`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `role_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `subject_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 授权申请或查询对象，不是可信调用方身份 |
| `subject_kind` | 枚举：EMPLOYEE / ORGANIZATION | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `scope` | Scope（见Schema） | 是／不可空 | 无默认 | 受限范围，以权限域决策为准 |
| `expires_at` | 字符串 / date-time | 是／不可空 | 无默认 | 权威服务端UTC有效期 |
| `status` | 枚举：ACTIVE / REVOKED / EXPIRED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 412 | 412001 | If-Match与当前版本不一致 | 重新读取后人工确认 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；必须携带强If-Match；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。在线推进权威权限版本，失效旧目录/委托。

**示例**

```http
POST /api/v2/role-bindings/role_binding_id_001/revocations HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001
If-Match: "rev-1"

{"reason":"示例说明"}

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"id":"role_binding_id_001","role_id":"role_001","subject_ref":"subject_ref_001","scope":{},"expires_at":"2026-12-19T12:00:00Z","status":"ACTIVE","subject_kind":"EMPLOYEE"}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 88. requestAccess · `POST /api/v2/access-requests`

权威：权限/审批域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`grant.request`；页面：15,20；时序：07；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |

**Path**

无。

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `subject_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 授权申请或查询对象，不是可信调用方身份 |
| `subject_kind` | 枚举：EMPLOYEE / ORGANIZATION | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `resource_version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `scope` | Scope（见Schema） | 是／不可空 | 无默认 | 受限范围，以权限域决策为准 |
| `action` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 受权限域按对象和范围核验的动作 |
| `tool_key` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `expires_at` | 字符串 / date-time | 是／不可空 | 无默认 | 权威服务端UTC有效期 |
| `reason` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 人可读操作原因，审计时最小化 |

**Response Headers（HTTP 201）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `Location` | 相对 /api/v2 路径 | 201/202必填 | 无 | 实际可读对象或操作 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Approval（见Schema） | 是／不可空 | 无默认 | 审批域统一投影；按可信动作及对象类型分流，不按ID前缀。 |

`data` 类型 `Approval`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `object_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `object_version` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `input_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 由权威域规范化确认输入计算的SHA-256 |
| `action` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 受权限域按对象和范围核验的动作 |
| `status` | 枚举：PENDING / APPROVED / RETURNED / WITHDRAWN / EXPIRED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `expires_at` | 字符串 / date-time | 是／不可空 | 无默认 | 权威服务端UTC有效期 |
| `allowed_actions` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 仅UI提示，不替代服务端授权 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。subject_ref 为授权对象而非可信操作者；不传 subject_kind 按兼容的 EMPLOYEE 请求处理。ORGANIZATION 须使用同租户权威组织 ID，代表组织申请须独立授权，类型与引用都绑定审批摘要。

**示例**

```http
POST /api/v2/access-requests HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001

{"subject_ref":"subject_ref_001","resource_id":"resource_001","scope":{},"action":"action_001","expires_at":"2026-12-19T12:00:00Z","reason":"示例说明","subject_kind":"EMPLOYEE"}

HTTP/1.1 201
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
Location: /api/v2/approvals/id_001

{"code":0,"message":"success","data":{"id":"id_001","object_id":"object_001","object_version":"object_version_001","input_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","action":"action_001","status":"PENDING","expires_at":"2026-12-19T12:00:00Z","allowed_actions":["allowed_actions_001"]}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 89. listGrants · `GET /api/v2/grants`

权威：权限域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`grant.list`；页面：15,20；时序：07；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

无。

**Query**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `subject_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 授权申请或查询对象，不是可信调用方身份 |
| `subject_kind` | 枚举：EMPLOYEE / ORGANIZATION | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `status` | 枚举：ACTIVE / REVOKED / EXPIRED | 否／不可空 | 省略不发送 | 当前权威状态，不由前端推导 |
| `cursor` | 字符串，长度1–2048 | 否／不可空 | 省略不发送 | 绑定主体环境及筛选的游标 |
| `limit` | 整数，1–100 | 否／不可空 | 50 | 单页1–100，默认50 |

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | GrantList（见Schema） | 是／不可空 | 无默认 | 授权列表；无下一页为null，空items为[]。 |

`data` 类型 `GrantList`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Grant（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；分页按共同游标规则；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。按源系统授权和实际状态返回，禁止控制面保存权威副本。

**示例**

```http
GET /api/v2/grants?limit=50 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"items":[{"id":"id_001","subject_ref":"subject_ref_001","resource_id":"resource_001","resource_version_id":null,"action":"action_001","tool_key":null,"scope":{},"approval_id":"approval_001","expires_at":"2026-12-19T12:00:00Z","status":"ACTIVE","subject_kind":"EMPLOYEE"}],"next_cursor":null}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 90. fulfillAccess · `POST /api/v2/access-requests/{approval_id}/fulfillments`

权威：权限域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`grant.fulfill`；页面：15,20；时序：07；状态：目标·适配核验待完成。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `approval_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `input_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 由权威域规范化确认输入计算的SHA-256 |

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Grant（见Schema） | 是／不可空 | 无默认 | 实际授权由权限域拥有。新记录返回明确主体类型；不带类型的历史记录不得推定为组织授权。版本及工具限制不能扩大。 |

`data` 类型 `Grant`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `subject_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 授权申请或查询对象，不是可信调用方身份 |
| `subject_kind` | 枚举：EMPLOYEE / ORGANIZATION | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `resource_version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `action` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 受权限域按对象和范围核验的动作 |
| `tool_key` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `scope` | Scope（见Schema） | 是／不可空 | 无默认 | 受限范围，以权限域决策为准 |
| `approval_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `expires_at` | 字符串 / date-time | 是／不可空 | 无默认 | 权威服务端UTC有效期 |
| `status` | 枚举：ACTIVE / REVOKED / EXPIRED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。权限域按稳定消费ID占用一次批准，重复返回同一授权，不由BFF直接写grant。 查原审批与受权授权结果；不能关联原办理时走 §3.5 原键恢复。

**示例**

```http
POST /api/v2/access-requests/approval_id_001/fulfillments HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001

{"input_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"id":"approval_id_001","subject_ref":"subject_ref_001","resource_id":"resource_001","resource_version_id":null,"action":"action_001","tool_key":null,"scope":{},"approval_id":"approval_001","expires_at":"2026-12-19T12:00:00Z","status":"ACTIVE","subject_kind":"EMPLOYEE"}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 91. revokeGrant · `POST /api/v2/grants/{grant_id}/revocations`

权威：权限域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`grant.revoke`；页面：20；时序：07,14；状态：目标·适配核验待完成。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `grant_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `reason` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 人可读操作原因，审计时最小化 |

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Grant（见Schema） | 是／不可空 | 无默认 | 实际授权由权限域拥有。新记录返回明确主体类型；不带类型的历史记录不得推定为组织授权。版本及工具限制不能扩大。 |

`data` 类型 `Grant`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `subject_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 授权申请或查询对象，不是可信调用方身份 |
| `subject_kind` | 枚举：EMPLOYEE / ORGANIZATION | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `resource_version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `action` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 受权限域按对象和范围核验的动作 |
| `tool_key` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `scope` | Scope（见Schema） | 是／不可空 | 无默认 | 受限范围，以权限域决策为准 |
| `approval_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `expires_at` | 字符串 / date-time | 是／不可空 | 无默认 | 权威服务端UTC有效期 |
| `status` | 枚举：ACTIVE / REVOKED / EXPIRED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。独立撤权推进policy_revision；网关无法确认新版本时拒绝。

**示例**

```http
POST /api/v2/grants/grant_id_001/revocations HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001

{"reason":"示例说明"}

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"id":"grant_id_001","subject_ref":"subject_ref_001","resource_id":"resource_001","resource_version_id":null,"action":"action_001","tool_key":null,"scope":{},"approval_id":"approval_001","expires_at":"2026-12-19T12:00:00Z","status":"ACTIVE"}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

## 额度用量与审计

### 92. listQuotaAccounts · `GET /api/v2/quota-accounts`

权威：计量域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`quota.list`；页面：23；时序：06；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

无。

**Query**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `project_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `subject_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 授权申请或查询对象，不是可信调用方身份 |
| `cursor` | 字符串，长度1–2048 | 否／不可空 | 省略不发送 | 绑定主体环境及筛选的游标 |
| `limit` | 整数，1–100 | 否／不可空 | 50 | 单页1–100，默认50 |

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | QuotaList（见Schema） | 是／不可空 | 无默认 | 授权列表；无下一页为null，空items为[]。 |

`data` 类型 `QuotaList`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Quota（见Schema）&gt;，≤100，元素唯一 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；分页按共同游标规则；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。按源系统授权和实际状态返回，禁止控制面保存权威副本。

**示例**

```http
GET /api/v2/quota-accounts?limit=50 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"items":[{"id":"account_id_001","scope":{"project_ref":"project_001","environment_ref":"test"},"subject_ref":"employee_001","unit":"TOKEN","period_start":"2026-12-20T00:00:00Z","period_end":"2026-12-21T00:00:00Z","limit":"1000"}],"next_cursor":null}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 93. getQuotaBalance · `GET /api/v2/quota-accounts/{account_id}/balance`

权威：计量域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`quota.balance`；页面：23；时序：06；状态：目标·适配核验待完成。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `account_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Balance（见Schema） | 是／不可空 | 无默认 | 周期余额权威计算；未知预占仍占额。 |

`data` 类型 `Balance`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `account_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `unit` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `limit` | 字符串，匹配 ^(0\|[1-9][0-9]*)(\.[0-9]+)?$ | 是／不可空 | 无默认 | 单页1–100，默认50 |
| `settled` | 字符串，匹配 ^(0\|[1-9][0-9]*)(\.[0-9]+)?$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `reserved` | 字符串，匹配 ^(0\|[1-9][0-9]*)(\.[0-9]+)?$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `remaining` | 字符串，匹配 ^(0\|[1-9][0-9]*)(\.[0-9]+)?$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `as_of` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `config_revision` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。data.config_revision 表示账户配置版本，不随预占、结算变更；不是余额响应 ETag。 单账户余额不分页，按当前对象权限读取，as_of 为读取水位。

**示例**

```http
GET /api/v2/quota-accounts/account_id_001/balance HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"account_id":"account_id_001","unit":"TOKEN","limit":"1000","settled":"0","reserved":"100","remaining":"900","as_of":"2026-12-20T04:02:00Z","config_revision":"quota_config_001"}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 94. requestQuotaChange · `POST /api/v2/quota-change-requests`

权威：计量/审批域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`quota.request`；页面：23；时序：06；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |

**Path**

无。

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `account_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `scope` | Scope（见Schema） | 是／不可空 | 无默认 | 受限范围，以权限域决策为准 |
| `subject_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 授权申请或查询对象，不是可信调用方身份 |
| `unit` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `period_start` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `period_end` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `absolute_limit` | 字符串，匹配 ^(0\|[1-9][0-9]*)(\.[0-9]+)?$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `baseline_config_revision` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `reason` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 人可读操作原因，审计时最小化 |

**Response Headers（HTTP 201）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `Location` | 相对 /api/v2 路径 | 201/202必填 | 无 | 实际可读对象或操作 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Approval（见Schema） | 是／不可空 | 无默认 | 审批域统一投影；按可信动作及对象类型分流，不按ID前缀。 |

`data` 类型 `Approval`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `object_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `object_version` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `input_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 由权威域规范化确认输入计算的SHA-256 |
| `action` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 受权限域按对象和范围核验的动作 |
| `status` | 枚举：PENDING / APPROVED / RETURNED / WITHDRAWN / EXPIRED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `expires_at` | 字符串 / date-time | 是／不可空 | 无默认 | 权威服务端UTC有效期 |
| `allowed_actions` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 仅UI提示，不替代服务端授权 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。已有账户必须提供当前配置修订号；新账户不传account_id及基线；批准绝对额度非加减量。周期为 UTC 左闭右开，起点须早于终点；按实际时点比较，不接受相等或倒序周期。

**示例**

```http
POST /api/v2/quota-change-requests HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001

{"scope":{"project_ref":"project_001","environment_ref":"test"},"subject_ref":"employee_001","unit":"TOKEN","period_start":"2026-12-20T00:00:00Z","period_end":"2026-12-21T00:00:00Z","absolute_limit":"1200","reason":"示例说明","account_id":"account_id_001","baseline_config_revision":"quota_config_001"}

HTTP/1.1 201
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
Location: /api/v2/approvals/approval_quota_001

{"code":0,"message":"success","data":{"id":"approval_quota_001","object_id":"account_id_001","object_version":"quota_config_001","input_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","action":"quota.change","status":"PENDING","expires_at":"2026-12-21T00:00:00Z","allowed_actions":["approval.read"]}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 95. fulfillQuotaChange · `POST /api/v2/quota-change-requests/{approval_id}/fulfillments`

权威：计量域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`quota.fulfill`；页面：23；时序：06；状态：目标·适配核验待完成。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `approval_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `input_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 由权威域规范化确认输入计算的SHA-256 |

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Balance（见Schema） | 是／不可空 | 无默认 | 周期余额权威计算；未知预占仍占额。 |

`data` 类型 `Balance`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `account_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `unit` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `limit` | 字符串，匹配 ^(0\|[1-9][0-9]*)(\.[0-9]+)?$ | 是／不可空 | 无默认 | 单页1–100，默认50 |
| `settled` | 字符串，匹配 ^(0\|[1-9][0-9]*)(\.[0-9]+)?$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `reserved` | 字符串，匹配 ^(0\|[1-9][0-9]*)(\.[0-9]+)?$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `remaining` | 字符串，匹配 ^(0\|[1-9][0-9]*)(\.[0-9]+)?$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `as_of` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `config_revision` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。一次性消费精确输入，原基线变化拒绝重新申请；控制面不改余额。 比较配置而非余额版本；查原审批及对应账户，不能确认时走 §3.5 原键恢复。

**示例**

```http
POST /api/v2/quota-change-requests/approval_id_001/fulfillments HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001

{"input_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"account_id":"account_id_001","unit":"TOKEN","limit":"1200","settled":"30","reserved":"100","remaining":"1070","as_of":"2026-12-20T04:02:00Z","config_revision":"quota_config_002"}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 96. getUsageSummary · `GET /api/v2/usage/summary`

权威：计量域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`usage.summary`；页面：23；时序：06；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

无。

**Query**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `from` | 字符串 / date-time | 是／不可空 | 无默认 | UTC区间起点，含 |
| `to` | 字符串 / date-time | 是／不可空 | 无默认 | UTC区间终点，不含 |
| `unit` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `project_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `subject_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 授权申请或查询对象，不是可信调用方身份 |
| `model_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `task_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `channel` | 枚举：HARNESS / DIFY / WORKER / GATEWAY / WORKFLOW | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | UsageSummary（见Schema） | 是／不可空 | 无默认 | 按同一授权范围、筛选条件及单位，以唯一 invocation_id 去重，包含未出站预占；settled 仅合计已确认结算量，reserved 包含未知占额，unknown_count 为最终用量未确定的调用数。未知不计作零，不跨单位求和；物理出站次数另凭可信出站事实统计。 |

`data` 类型 `UsageSummary`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `unit` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `settled` | 字符串，匹配 ^(0\|[1-9][0-9]*)(\.[0-9]+)?$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `reserved` | 字符串，匹配 ^(0\|[1-9][0-9]*)(\.[0-9]+)?$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `unknown_count` | 整数，0–9007199254740991 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `as_of` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。未指定主体默认本人；管理跨度需独立授权；时间区间左闭右开，最多31天；unknown_count显式表示待核对数，settled不代表最终总耗量。源不可用不得返0。 汇总不分页，按当前授权范围一次聚合，as_of 为读取水位。

**示例**

```http
GET /api/v2/usage/summary?from=2026-12-19T12%3A00%3A00Z&to=2026-12-20T12%3A00%3A00Z&unit=TOKEN HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"unit":"TOKEN","settled":"0","reserved":"100","unknown_count":1,"as_of":"2026-12-20T04:02:00Z"}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 97. listUsage · `GET /api/v2/usage/invocations`

权威：计量域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`usage.list`；页面：23；时序：06；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

无。

**Query**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `from` | 字符串 / date-time | 是／不可空 | 无默认 | UTC区间起点，含 |
| `to` | 字符串 / date-time | 是／不可空 | 无默认 | UTC区间终点，不含 |
| `project_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `subject_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 授权申请或查询对象，不是可信调用方身份 |
| `model_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `task_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `channel` | 枚举：HARNESS / DIFY / WORKER / GATEWAY / WORKFLOW | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `state` | 枚举：RESERVED / SETTLED / RELEASED / UNKNOWN | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `cursor` | 字符串，长度1–2048 | 否／不可空 | 省略不发送 | 绑定主体环境及筛选的游标 |
| `limit` | 整数，1–100 | 否／不可空 | 50 | 单页1–100，默认50 |

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | UsageList（见Schema） | 是／不可空 | 无默认 | 授权列表；无下一页为null，空items为[]。 |

`data` 类型 `UsageList`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Usage（见Schema）&gt;，≤100，元素唯一 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；分页按共同游标规则；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。最大31天，默认本人；未知用量不为零。

**示例**

```http
GET /api/v2/usage/invocations?from=2026-12-19T12%3A00%3A00Z&to=2026-12-20T12%3A00%3A00Z&limit=50 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"items":[{"invocation_id":"invocation_id_001","employee_id":"employee_001","execution_subject_ref":"device_001","task_id":"task_001","project_ref":"project_001","resource_id":"res_model","model_ref":"logical_model_001","channel":"HARNESS","environment_ref":"test","unit":"TOKEN","reserved":"100","settled":null,"state":"UNKNOWN","occurred_at":"2026-12-20T04:02:00Z"}],"next_cursor":null}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 98. getUsage · `GET /api/v2/usage/invocations/{invocation_id}`

权威：计量域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`usage.read`；页面：23；时序：06；状态：目标·适配核验待完成。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `invocation_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | UsageDetail（见Schema） | 是／不可空 | 无默认 | 按唯一 invocation_id 展示获权调用记录，目标包含未出站预占；缺少可信发生时间时基础 occurred_at 无法表达，须先会签兼容版本，不得伪造或漏计。员工归因与执行主体分别记录。RESERVED/UNKNOWN 的 settled 必须为 null；SETTLED 的 settled 为已确认用量（允许可信零），reserved 为零；RELEASED 的 settled 和 reserved 均为零。UNKNOWN 不因过期自动释放或变为零。历史模型、渠道或额度证据不足时，允许为空的字段显式返回 null，不得以零代替未知。 |

`data` 类型 `UsageDetail`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `invocation_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `employee_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 来自可信身份源 |
| `execution_subject_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `task_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `project_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `model_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `channel` | 枚举：HARNESS / DIFY / WORKER / GATEWAY / WORKFLOW 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `environment_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 真实环境标识，不以客户端值替代身份 |
| `unit` | 字符串，长度1–256 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `reserved` | 字符串，匹配 ^(0\|[1-9][0-9]*)(\.[0-9]+)?$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `settled` | 字符串，匹配 ^(0\|[1-9][0-9]*)(\.[0-9]+)?$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `state` | 枚举：RESERVED / SETTLED / RELEASED / UNKNOWN | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `occurred_at` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `measurement` | InvocationMeasurement（见Schema） | 是／不可空 | 无默认 | 使用验真的历史证据；缺失或不可见保持空，额度不代表货币。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。按原调用标识及当前数据权限只读查询。单条明细不分页，读取前后复核当前权限修订。

**示例**

```http
GET /api/v2/usage/invocations/invocation_id_001 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"invocation_id":"invocation_id_001","employee_id":"employee_001","execution_subject_ref":"device_001","task_id":"task_001","project_ref":"project_001","resource_id":"res_model","model_ref":"logical_model_001","channel":"HARNESS","environment_ref":"test","unit":"TOKEN","reserved":"100","settled":null,"state":"UNKNOWN","occurred_at":"2026-12-20T04:02:00Z","measurement":{"resource_version_id":"model_v3","provider_ref":null,"price_version":"price_001","org_ref":null,"session_id":null,"workflow_run_id":null,"node_id":null,"receipt_ref":null,"ledger_ref":null,"latency_ms":null,"result_status":"UNKNOWN","token_state":"UNKNOWN","tokens":null,"cost_state":"UNKNOWN","costs":[]}}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 99. listEmployeeUsage · `GET /api/v2/usage/employees`

权威：计量域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`usage.employees.list`；页面：23；时序：06；状态：目标·适配核验待完成。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

无。

**Query**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `from` | 字符串 / date-time | 是／不可空 | 无默认 | UTC区间起点，含 |
| `to` | 字符串 / date-time | 是／不可空 | 无默认 | UTC区间终点，不含 |
| `subject_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 授权申请或查询对象，不是可信调用方身份 |
| `project_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `provider_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `task_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `model_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `org_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `employee_query` | 字符串，长度1–256 | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `channel` | 枚举：HARNESS / DIFY / WORKER / GATEWAY / WORKFLOW | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `cursor` | 字符串，长度1–2048 | 否／不可空 | 省略不发送 | 绑定主体环境及筛选的游标 |
| `limit` | 整数，1–100 | 否／不可空 | 50 | 单页1–100，默认50 |

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | EmployeeUsageList（见Schema） | 是／不可空 | 无默认 | 员工 ID 升序，游标由计量权威签发，控制面不解释。 |

`data` 类型 `EmployeeUsageList`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;EmployeeUsage（见Schema）&gt;，≤100，元素唯一 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |
| `as_of` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；分页按共同游标规则；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。按当前授权范围汇总；报表域负责聚合与游标。

**示例**

```http
GET /api/v2/usage/employees?from=2026-12-19T12%3A00%3A00Z&to=2026-12-20T12%3A00%3A00Z&limit=50 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"items":[{"employee_id":"employee_001","display_name":null,"metrics":{"invocation_count":1,"physical_call_count":1,"unknown_count":1,"tokens":null,"token_unknown_count":1,"costs":[{"currency":"CNY","confirmed_amount":null,"estimated_amount":null}],"cost_unknown_count":1}}],"next_cursor":null,"as_of":"2026-12-19T12:00:00Z"}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 100. listAudit · `GET /api/v2/audit-events`

权威：审计域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`audit.list`；页面：23；时序：03,04,06,07,14；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

无。

**Query**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `from` | 字符串 / date-time | 是／不可空 | 无默认 | UTC区间起点，含 |
| `to` | 字符串 / date-time | 是／不可空 | 无默认 | UTC区间终点，不含 |
| `object_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `actor_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `action` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 受权限域按对象和范围核验的动作 |
| `trace_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `cursor` | 字符串，长度1–2048 | 否／不可空 | 省略不发送 | 绑定主体环境及筛选的游标 |
| `limit` | 整数，1–100 | 否／不可空 | 50 | 单页1–100，默认50 |

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | AuditList（见Schema） | 是／不可空 | 无默认 | 授权列表；无下一页为null，空items为[]。 |

`data` 类型 `AuditList`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Audit（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；分页按共同游标规则；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。最大31天，左闭右开；审计动作和源对象披露均重新核验，按权威源过滤后分页。隐匿事件不返回数量或ID；权限源失败503002，审计源失败503003/504001，不伪造空表。技术Trace不作审计来源。

**示例**

```http
GET /api/v2/audit-events?from=2026-12-19T12%3A00%3A00Z&to=2026-12-20T12%3A00%3A00Z&limit=50 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"items":[{"id":"audit_event_001","trace_id":"audit_chain_001","action":"usage.reserve","object_id":"invocation_id_001","actor_ref":"gateway_001","occurred_at":"2026-12-19T12:00:00Z","outcome":"INTENT"}],"next_cursor":null}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 101. getAuditTrace · `GET /api/v2/audit-traces/{trace_id}`

权威：审计域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`audit.trace`；页面：23；时序：03,04,06,07,14；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `trace_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `cursor` | 字符串，长度1–2048 | 否／不可空 | 省略不发送 | 绑定主体环境及筛选的游标 |
| `limit` | 整数，1–100 | 否／不可空 | 50 | 单页1–100，默认50 |

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | AuditList（见Schema） | 是／不可空 | 无默认 | 授权列表；无下一页为null，空items为[]。 |

`data` 类型 `AuditList`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Audit（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；分页按共同游标规则；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。按业务审计链读取独立审计源；不可见或不存在的链统一404001；链内逐事件和对象验权、稳定分页，不返回不可见事件数、私密正文或技术日志；源故障不返回空表。源端契约待确认。 trace_id 为业务审计链标识，不接受 W3C Trace ID 代替。

**示例**

```http
GET /api/v2/audit-traces/audit_chain_001?limit=50 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"items":[{"id":"audit_event_001","trace_id":"audit_chain_001","action":"usage.reserve","object_id":"invocation_id_001","actor_ref":"gateway_001","occurred_at":"2026-12-19T12:00:00Z","outcome":"INTENT"}],"next_cursor":null}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

## 协作与知识

### 102. listChats · `GET /api/v2/projects/{project_id}/chat-bindings`

权威：办公适配/项目源；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`project.chat.list`；页面：12；时序：13；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `project_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `cursor` | 字符串，长度1–2048 | 否／不可空 | 省略不发送 | 绑定主体环境及筛选的游标 |
| `limit` | 整数，1–100 | 否／不可空 | 50 | 单页1–100，默认50 |

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | ChatBindingList（见Schema） | 是／不可空 | 无默认 | 授权列表；无下一页为null，空items为[]。 |

`data` 类型 `ChatBindingList`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;ChatBinding（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；分页按共同游标规则；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。按源系统授权和实际状态返回，禁止控制面保存权威副本。

**示例**

```http
GET /api/v2/projects/project_id_001/chat-bindings?limit=50 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"items":[{"id":"id_001","project_id":"project_001","conversation_ref":"conversation_ref_001","provider":"示例名称"}],"next_cursor":null}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 103. bindChat · `POST /api/v2/projects/{project_id}/chat-bindings`

权威：办公适配/项目源；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`project.chat.bind`；页面：12；时序：13；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `project_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `provider` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `conversation_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `reason` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 人可读操作原因，审计时最小化 |

**Response Headers（HTTP 201）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `Location` | 相对 /api/v2 路径 | 201/202必填 | 无 | 实际可读对象或操作 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | ChatBinding（见Schema） | 是／不可空 | 无默认 | 统一办公适配层确认的稳定群引用。 |

`data` 类型 `ChatBinding`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `project_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `conversation_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `provider` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。仅已声明能力和已存在获准群；若需新建群由适配层独立能力确认，不接受任意外部地址。

**示例**

```http
POST /api/v2/projects/project_id_001/chat-bindings HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001

{"provider":"示例名称","conversation_ref":"conversation_ref_001","reason":"示例说明"}

HTTP/1.1 201
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
Location: /api/v2/projects/project_001/chat-bindings/id_001

{"code":0,"message":"success","data":{"id":"id_001","project_id":"project_001","conversation_ref":"conversation_ref_001","provider":"示例名称"}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 104. getChatBinding · `GET /api/v2/projects/{project_id}/chat-bindings/{chat_binding_id}`

权威：办公适配/项目源；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`project.chat.read`；页面：12；时序：13；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `project_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `chat_binding_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | ChatBinding（见Schema） | 是／不可空 | 无默认 | 统一办公适配层确认的稳定群引用。 |

`data` 类型 `ChatBinding`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `project_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `conversation_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `provider` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。按源系统授权和实际状态返回，禁止控制面保存权威副本。

**示例**

```http
GET /api/v2/projects/project_id_001/chat-bindings/chat_binding_id_001 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"id":"chat_binding_id_001","project_id":"project_001","conversation_ref":"conversation_ref_001","provider":"示例名称"}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 105. recordDecision · `POST /api/v2/projects/{project_id}/decisions`

权威：办公适配/项目源；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`project.decision.record`；页面：12；时序：13；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `project_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `evidence_ref` | Ref（见Schema） | 是／不可空 | 无默认 | 不可变版本引用；由权威源校验，不能只按名称关联。 |
| `summary` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Response Headers（HTTP 201）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `Location` | 相对 /api/v2 路径 | 201/202必填 | 无 | 实际可读对象或操作 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Decision（见Schema） | 是／不可空 | 无默认 | 经人工确认的项目决议，引用源证据。 |

`data` 类型 `Decision`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `project_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `evidence_ref` | Ref（见Schema） | 是／不可空 | 无默认 | 不可变版本引用；由权威源校验，不能只按名称关联。 |
| `summary` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。由具名人确认候选决议，群文字/AI摘要不自动成为正式审批。

**示例**

```http
POST /api/v2/projects/project_id_001/decisions HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001

{"evidence_ref":{"id":"id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"summary":"示例说明"}

HTTP/1.1 201
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
Location: /api/v2/projects/project_001/decisions/id_001

{"code":0,"message":"success","data":{"id":"id_001","project_id":"project_001","evidence_ref":{"id":"id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"summary":"示例说明"}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 106. getDecision · `GET /api/v2/projects/{project_id}/decisions/{decision_id}`

权威：办公适配/项目源；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`project.decision.read`；页面：12；时序：13；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `project_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `decision_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Decision（见Schema） | 是／不可空 | 无默认 | 经人工确认的项目决议，引用源证据。 |

`data` 类型 `Decision`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `project_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `evidence_ref` | Ref（见Schema） | 是／不可空 | 无默认 | 不可变版本引用；由权威源校验，不能只按名称关联。 |
| `summary` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。按源系统授权和实际状态返回，禁止控制面保存权威副本。

**示例**

```http
GET /api/v2/projects/project_id_001/decisions/decision_id_001 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"id":"decision_id_001","project_id":"project_001","evidence_ref":{"id":"id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"summary":"示例说明"}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 107. notifyTask · `POST /api/v2/tasks/{task_id}/notifications`

权威：办公适配/项目源；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`task.notify`；页面：12；时序：13；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |
| `Idempotency-Key` | 16–128字符、ASCII | 写必填 | 无 | 原域持久幂等，建议至少7天，未决不得淘汰 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `task_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `chat_binding_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `summary` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `artifact_refs` | 数组&lt;Ref（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 锁定成果版本引用，逐项验权 |

**Response Headers（HTTP 201）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |
| `Location` | 相对 /api/v2 路径 | 201/202必填 | 无 | 实际可读对象或操作 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Notification（见Schema） | 是／不可空 | 无默认 | 消息派发回执不决定任务状态。 |

`data` 类型 `Notification`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `task_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `status` | 枚举：PENDING / DELIVERED / RECONCILING / FAILED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `receipt_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 409 | 409001 | 当前业务状态或确认输入不允许操作 | 重新读取并确认 |
| 409 | 409002 | 同一幂等键对应的请求内容不一致 | 查证原操作，不换键盲重试 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503001 | 所需数据库确认不可用 | 责任域恢复，原写查证 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：有副作用，由权威域持久幂等；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。持久发送记录，不保证送达；只发已授权摘要和链接，真实回执由办公适配层确认。 办公适配域发送前校验受众、摘要和引用授权。

**示例**

```http
POST /api/v2/tasks/task_id_001/notifications HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json
Idempotency-Key: demo-command-000001

{"chat_binding_id":"chat_binding_001","summary":"示例说明","artifact_refs":[{"id":"id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}]}

HTTP/1.1 201
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json
Location: /api/v2/tasks/task_001/notifications/id_001

{"code":0,"message":"success","data":{"id":"id_001","task_id":"task_001","status":"PENDING","receipt_ref":null}}

HTTP/1.1 409
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":409002,"message":"同一幂等键对应的请求内容不一致","data":null}
```

### 108. getNotification · `GET /api/v2/tasks/{task_id}/notifications/{notification_id}`

权威：办公适配/项目源；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`task.notification.read`；页面：12；时序：13；状态：目标·下游缺口待补。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `task_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `notification_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Notification（见Schema） | 是／不可空 | 无默认 | 消息派发回执不决定任务状态。 |

`data` 类型 `Notification`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `task_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `status` | 枚举：PENDING / DELIVERED / RECONCILING / FAILED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `receipt_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。按源系统授权和实际状态返回，禁止控制面保存权威副本。

**示例**

```http
GET /api/v2/tasks/task_id_001/notifications/notification_id_001 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"id":"notification_id_001","task_id":"task_001","status":"PENDING","receipt_ref":null}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 109. retrieveKnowledge · `POST /api/v2/knowledge/retrievals`

权威：知识访问域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`knowledge.retrieve`；页面：16；时序：12；状态：目标·适配核验待完成。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |
| `Content-Type` | application/json | 有Body必填 | 无 | JSON请求 |

**Path**

无。

**Query**

无。

**Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `resource_ids` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，1–16，元素唯一 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `query` | 字符串，长度1–2000 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `project_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `limit` | 整数，1–50 | 否／不可空 | 10 | 单页1–100，默认50 |

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | CitationList（见Schema） | 是／不可空 | 无默认 | 有限Top-K结果；无分页，next_cursor固定null，空结果items为空数组。 |

`data` 类型 `CitationList`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Citation（见Schema）&gt;，≤50 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。只读Top-K；资源1–16且唯一，默认10条、最多50条；不裁剪非法参数。源系统按文档和版本实时校验，不可见资源整次返回404，权限依赖不可用503002；next_cursor固定null。 在候选检索前限制到源 ACL 授权的确切文档版本。

**示例**

```http
POST /api/v2/knowledge/retrievals HTTP/1.1
Authorization: Bearer <example_access_token>
Content-Type: application/json

{"resource_ids":["resources_001"],"query":"示例说明"}

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"items":[{"id":"id_001","document":{"id":"id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"title":"示例名称","excerpt":"示例说明","source_ref":"source_ref_001","fragment_ref":"fragment_ref_001","position":"示例名称","updated_at":"2026-12-19T12:00:00Z"}],"next_cursor":null}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

### 110. readCitation · `GET /api/v2/knowledge/citations/{citation_id}`

权威：知识访问域；调用者：已认证桌面，当前主体与对象/动作/项目/环境/数据权限；动作：`knowledge.citation.read`；页面：16；时序：12；状态：目标·适配核验待完成。

**Request Headers**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `Authorization` | Bearer <access_token> | 认证后必填 | 无 | 可信身份及受众；仅公开环境接口不需要 |
| `traceparent` | W3C Trace Context | 请求可选 | 可信入口创建或接续 | 可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据 |

**Path**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `citation_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**Query**

无。

**Body**

不发送 Body。

**Response Headers（HTTP 200）**

| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |
|---|---|---|---|---|---|
| `X-Request-ID` | 字符串 | 响应必填 | 由可信入口产生 | 请求级排障索引，不是技术 Trace ID 或业务审计链 ID |
| `Cache-Control` | no-store | 响应必填 | 无 | 禁止敏感响应缓存 |

**Response Body**

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `code` | 固定 0 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |
| `message` | 固定 success | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data` | Citation（见Schema） | 是／不可空 | 无默认 | 文档级许可引用；每次读取重新验证版本及权限，原文访问沿源系统限制。 |

`data` 类型 `Citation`：

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `document` | Ref（见Schema） | 是／不可空 | 无默认 | 不可变版本引用；由权威源校验，不能只按名称关联。 |
| `title` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `excerpt` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `source_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `fragment_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `position` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `updated_at` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。

| HTTP | code | 触发条件 | 调用方动作 |
|---|---|---|---|
| 400 | 400001 | 请求结构不合法 | 修正JSON或字段类型 |
| 400 | 400002 | 缺必填参数或请求头 | 补齐必填字段 |
| 400 | 400003 | 参数值不合法 | 按约束修正 |
| 401 | 401001 | 凭据缺失或无效 | 重新登录 |
| 401 | 401002 | 凭据已确认过期 | 刷新或重新登录 |
| 403 | 403001 | 对象或动作权限不足 | 申请权限，不自动重试 |
| 404 | 404001 | 对象不存在或不可见 | 刷新可见范围 |
| 429 | 429002 | 请求频率超限 | 按Retry-After退避 |
| 500 | 500001 | 服务内部异常 | 按请求ID追查，写先核对 |
| 502 | 502001 | 上游响应不符合契约 | 停止消费并核对 |
| 503 | 503002 | 身份或权限依赖不可用 | 阻断敏感动作 |
| 503 | 503003 | 必需依赖不可用 | 等待恢复或原写查证 |
| 503 | 503004 | 服务容量耗尽 | 有界退避 |
| 504 | 504001 | 等待上游超时 | 不表示未执行，原ID查证 |

**行为与限制**：无写业务副作用；幂等键不适用；条件修改头不适用；不提供列表分页；总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。按确切文档版本重新验权；撤权或版本失效拒绝，不返回旧缓存。

**示例**

```http
GET /api/v2/knowledge/citations/citation_id_001 HTTP/1.1
Authorization: Bearer <example_access_token>

HTTP/1.1 200
X-Request-ID: req_001
Cache-Control: no-store
Content-Type: application/json

{"code":0,"message":"success","data":{"id":"citation_id_001","document":{"id":"id_001","version_id":"version_001","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"title":"示例名称","excerpt":"示例说明","source_ref":"source_ref_001","fragment_ref":"fragment_ref_001","position":"示例名称","updated_at":"2026-12-19T12:00:00Z"}}

HTTP/1.1 403
Content-Type: application/json
X-Request-ID: req_002
Cache-Control: no-store

{"code":403001,"message":"对象或动作权限不足","data":null}
```

## 5. 类型定义（与OpenAPI同源）

### `Ref`

不可变版本引用；由权威源校验，不能只按名称关联。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 确切不可变版本ID |
| `digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 权威版本内容SHA-256 |

### `Actor`

身份与权限服务验证后的当前员工及会话有效期；capabilities仅供UI显隐，不替代在线授权。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `employee_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 来自可信身份源 |
| `tenant_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `environment_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 真实环境标识，不以客户端值替代身份 |
| `display_name` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `expires_at` | 字符串 / date-time | 是／不可空 | 无默认 | 权威服务端UTC有效期 |
| `policy_revision` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 权限域权威策略版本 |
| `capabilities` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `Environment`

最小公开元数据，不含服务凭据或内部连接。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `environment_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 真实环境标识，不以客户端值替代身份 |
| `issuer` | 字符串 / uri，匹配 ^https:// | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `audience` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `api_versions` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `Shard`

来源分片；不可用时as_of为空，code为登记的服务端错误码，成功为0。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `source` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `status` | 枚举：AVAILABLE / UNAVAILABLE | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `as_of` | 字符串 / date-time 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `code` | 整数，0–9007199254740991 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |

### `Overview`

仅统计调用者有权范围；分片不可用的计数为null而非0。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `resource_count` | 整数，0–9007199254740991 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `pending_review_count` | 整数，0–9007199254740991 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `pending_release_count` | 整数，0–9007199254740991 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `reconciling_count` | 整数，0–9007199254740991 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `published_count` | 整数，0–9007199254740991 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `shards` | 数组&lt;Shard（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `Project`

项目源系统的可见项目；动作提示不授予权限。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `name` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `description` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `allowed_actions` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 仅UI提示，不替代服务端授权 |

### `Material`

材料为已验权、明确版本的源引用；不传原文或本机路径。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 确切不可变版本ID |
| `digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 权威版本内容SHA-256 |
| `name` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `source_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `Artifact`

成果版本与元数据；不返回永久或任意下载地址。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 确切不可变版本ID |
| `digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 权威版本内容SHA-256 |
| `name` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `media_type` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `size_bytes` | 整数，0–9007199254740991 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `Ticket`

受限成果读取票据；绑定签发主体、受众、租户、环境、设备、项目、确切版本及摘要、READ/DOWNLOAD动作。expires_at是绝对截止时间，不是授权承诺；每次读取由制品域实时验权，撤权即拒绝新读取。不得将URL当作可转让的永久凭据。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `url` | 字符串 / uri，匹配 ^https:// | 是／不可空 | 无默认 | 受管HTTPS地址，禁止任意跳转 |
| `expires_at` | 字符串 / date-time | 是／不可空 | 无默认 | 权威服务端UTC有效期 |
| `artifact` | Ref（见Schema） | 是／不可空 | 无默认 | 不可变版本引用；由权威源校验，不能只按名称关联。 |

### `Budget`

任务预算预检，不替代网关物理调用原子预占；UNKNOWN不能受理。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `status` | 枚举：AVAILABLE / INSUFFICIENT / UNKNOWN | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `estimated_units` | 字符串，匹配 ^(0\|[1-9][0-9]*)(\.[0-9]+)?$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `unit` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `RuntimeConfigRef`

仅由任务中心解析的不可变引用。目录返回基础配置；解析后配置锁定基础模型、执行范围、所选资源及依赖、允许工具和绑定代次。引用不是凭据，不含上游地址或厂商Key。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 确切不可变版本ID |
| `digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 权威版本内容SHA-256 |

### `RuntimeResourceSelection`

单项显式选择：资源ID、确切版本及摘要。MCP至少一个工具；Skill/插件该字段为空，其传递依赖不得扩大已选MCP工具范围。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `kind` | 枚举：SKILL / MCP / PLUGIN | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `resource_ref` | Ref（见Schema） | 是／不可空 | 无默认 | 不可变版本引用；由权威源校验，不能只按名称关联。 |
| `tool_keys` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100，元素唯一 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `TaskInput`

runtime_config_ref是目录基础模型引用；runtime_resources为显式选集，空数组表示未选，禁止按latest、静默启用、替换或降级。REQUIREMENT必须关联项目。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `kind` | 枚举：OPEN_TASK / REQUIREMENT | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `project_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `instruction` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `material_refs` | 数组&lt;Ref（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 锁定材料ID、版本及摘要，逐项验权 |
| `execution_mode` | 枚举：LOCAL / BACKGROUND | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `runtime_config_ref` | RuntimeConfigRef（见Schema） | 是／不可空 | 无默认 | 仅由任务中心解析的不可变引用。目录返回基础配置；解析后配置锁定基础模型、执行范围、所选资源及依赖、允许工具和绑定代次。引用不是凭据，不含上游地址或厂商Key。 |
| `runtime_resources` | 数组&lt;RuntimeResourceSelection（见Schema）&gt;，≤100，元素唯一 | 是／不可空 | 无默认 | 按资源 ID 唯一；不得以不同版本、摘要或类型重复选择同一资源。 |

### `TaskPreviewIssue`

客户端按kind展示阻塞原因，message只展示；无候选时choices为空。候选不是提交凭证，用户选择后更新输入并重新预览。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `kind` | 枚举：MISSING_MATERIAL / AMBIGUOUS_INTENT / UNSUPPORTED_OUTPUT | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `message` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `choices` | 数组&lt;字符串，长度1–256&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `TaskPreview`

只读确认视图，无建单或预占。预期输出不是成果承诺；未接入的材料能力不得接受本机路径。未解决阻塞项不得提交，提交端仍复核摘要、授权和预算。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `input` | TaskInput（见Schema） | 是／不可空 | 无默认 | runtime_config_ref是目录基础模型引用；runtime_resources为显式选集，空数组表示未选，禁止按latest、静默启用、替换或降级。REQUIREMENT必须关联项目。 |
| `input_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 由权威域规范化确认输入计算的SHA-256 |
| `budget` | Budget（见Schema） | 是／不可空 | 无默认 | 任务预算预检，不替代网关物理调用原子预占；UNKNOWN不能受理。 |
| `allowed_execution_modes` | 数组&lt;枚举：LOCAL / BACKGROUND&gt;，≤2，元素唯一 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `missing_permissions` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `blocking_issues` | 数组&lt;TaskPreviewIssue（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `expected_outputs` | 数组&lt;字符串，长度1–256&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `expires_at` | 字符串 / date-time | 是／不可空 | 无默认 | 权威服务端UTC有效期 |
| `preview_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `continuation` | ContinuationContext（见Schema） 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `effective_runtime_config_ref` | RuntimeConfigRef（见Schema） 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `TaskSubmit`

确认客户端原样提交预览返回的规范化输入；服务端重新计算并比对摘要。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `input` | TaskInput（见Schema） | 是／不可空 | 无默认 | runtime_config_ref是目录基础模型引用；runtime_resources为显式选集，空数组表示未选，禁止按latest、静默启用、替换或降级。REQUIREMENT必须关联项目。 |
| `preview_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `Task`

任务中心权威快照；业务阶段与运行状态分开；operation_id不要求等于id。snapshot_sequence是与快照一致的最后已反映任务事件序号，无事件为0。 图2B：仅投影当前获准交付的确切成果，排队或待核对时artifact_refs为空。执行、停止、适用结算或成果证据未确认不得接纳成功；事件和操作回执不授予下载权。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `kind` | 枚举：OPEN_TASK / REQUIREMENT / WORKFLOW / DEVELOPMENT | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `project_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `status` | 枚举：QUEUED / RUNNING / WAITING_APPROVAL / WAITING_EXTERNAL / RECOVERING / CANCEL_REQUESTED / RECONCILING / SUCCEEDED / FAILED / CANCELLED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `stage` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `attempt_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `execution_mode` | 枚举：LOCAL / BACKGROUND | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `operation_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 权威域持久操作ID |
| `material_refs` | 数组&lt;Ref（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 锁定材料ID、版本及摘要，逐项验权 |
| `artifact_refs` | 数组&lt;Ref（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 锁定成果版本引用，逐项验权 |
| `snapshot_sequence` | 整数，0–9007199254740991 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `updated_at` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `allowed_actions` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 仅UI提示，不替代服务端授权 |
| `runtime_profile` | 枚举：MODEL / TEMPLATE_NODES / NO_MODEL | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `runtime_config_ref` | RuntimeConfigRef（见Schema） 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `Accepted`

202只表示已持久受理；Location指向同一领域的操作查询。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `operation_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 权威域持久操作ID |
| `status` | 枚举：QUEUED / ACCEPTED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |

### `TaskAccepted`

根任务ID与操作ID独立；返回任务定位及操作回执。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `operation_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 权威域持久操作ID |
| `status` | 枚举：QUEUED / ACCEPTED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `task_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `TaskOperation`

任务操作权威回执；失败码仅为异步事实，不改查询HTTP状态。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `task_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `status` | 枚举：QUEUED / RUNNING / RECONCILING / SUCCEEDED / FAILED / CANCELLED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `failure_code` | 整数，100000–999999 或 null | 是／可空 | 无默认 | 仅 FAILED 填写已登记的任务异步错误码；其他状态为 null。 |
| `updated_at` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `Claim`

本人受管设备当前租约；delegation_ref是短期受众限定委托引用，不是运行凭据正文。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `claim_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `task_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `attempt_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `epoch` | 整数，1–9007199254740991 | 是／不可空 | 无默认 | 当前租约纪元，旧纪元无效 |
| `expires_at` | 字符串 / date-time | 是／不可空 | 无默认 | 权威服务端UTC有效期 |
| `delegation_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `TaskEvent`

任务域持久事件，同一任务流从 1 开始；仅返回授权摘要和引用。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `event_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `sequence` | 整数，1–9007199254740991 | 是／不可空 | 无默认 | 单聚合权威顺序 |
| `task_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `attempt_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `type` | 枚举：STARTED / PROGRESS / ARTIFACT_READY / STATE_CHANGED / CANCEL_REQUESTED | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `occurred_at` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `summary` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `artifact_ref` | Ref（见Schema） 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `ClaimEvent`

当前租约的启动和进度；不能代替可信终局。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `event_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `epoch` | 整数，1–9007199254740991 | 是／不可空 | 无默认 | 当前租约纪元，旧纪元无效 |
| `sequence` | 整数，1–9007199254740991 | 是／不可空 | 无默认 | 单聚合权威顺序 |
| `type` | 枚举：STARTED / PROGRESS | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `summary` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `Template`

已发布模板的可见摘要。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 确切不可变版本ID |
| `digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 权威版本内容SHA-256 |
| `name` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `description` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `InputField`

首版受管输入Schema支持的类型；复杂模板是否支持须由模板域验证。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `key` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `label` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `value_type` | 枚举：STRING / INTEGER / BOOLEAN / MATERIAL | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `required` | 布尔 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `TemplateVersion`

确切版本及输入约束；不返回节点凭据。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 确切不可变版本ID |
| `digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 权威版本内容SHA-256 |
| `name` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `inputs` | 数组&lt;InputField（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `approval_policy_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `execution_mode` | 枚举：LOCAL / BACKGROUND | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `InputValue`

字符串编码：STRING原值、INTEGER十进制、BOOLEAN true/false、MATERIAL为material_refs中版本ID；按模板字段校验，禁止未知或重复键。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `key` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `value` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `FlowInput`

提交明确已发布模板和确认输入；任务中心锁定审批策略版本。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `template_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `template_version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `template_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `project_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `material_refs` | 数组&lt;Ref（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 锁定材料ID、版本及摘要，逐项验权 |
| `inputs` | 数组&lt;InputValue（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `CurrentApproval`

当前材料版本的单一审批申请；任一有权资源负责人批准即通过。状态由审批服务给出，客户端不统计负责人决议。退回和拒绝按审批服务的独立规则处理。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `approval_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `material_version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `policy_version_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `status` | 枚举：PENDING / APPROVED / RETURNED / WITHDRAWN / EXPIRED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |

### `Flow`

审批、流程及派发分别展示；已批准不等于已派发。尚未建立审批时current_approval为null；重提替换为新申请，旧批准不放行新材料。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `task_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `template` | Ref（见Schema） | 是／不可空 | 无默认 | 不可变版本引用；由权威源校验，不能只按名称关联。 |
| `status` | 枚举：DRAFT / WAITING_MATERIAL_CONFIRMATION / WAITING_APPROVAL / RETURNED / RUNNING / RECONCILING / SUCCEEDED / FAILED / CANCELLED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `material_refs` | 数组&lt;Ref（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 锁定材料ID、版本及摘要，逐项验权 |
| `current_approval` | CurrentApproval（见Schema） 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `dispatch_status` | 枚举：NOT_STARTED / PENDING / DISPATCHED / RECONCILING | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `dispatch_operation_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `receipt_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `review_draft` | ReviewDraft（见Schema） 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `Approval`

审批域统一投影；按可信动作及对象类型分流，不按ID前缀。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `object_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `object_version` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `input_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 由权威域规范化确认输入计算的SHA-256 |
| `action` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 受权限域按对象和范围核验的动作 |
| `status` | 枚举：PENDING / APPROVED / RETURNED / WITHDRAWN / EXPIRED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `expires_at` | 字符串 / date-time | 是／不可空 | 无默认 | 权威服务端UTC有效期 |
| `allowed_actions` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 仅UI提示，不替代服务端授权 |

### `Todo`

按允许办理的对象和版本定位，客户端由kind构造内部深链接，不接受任意URL。不可展示或不适用的项目/发起人引用为null；旧版失效项不得计入待我处理。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `kind` | 枚举：APPROVAL / TASK / MATERIAL_CONFIRMATION | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `object_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `object_version` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `approval_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `title` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `project_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `requester_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `status` | 枚举：PENDING / COMPLETED / INVALIDATED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `due_at` | 字符串 / date-time 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `allowed_actions` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 仅UI提示，不替代服务端授权 |
| `review_target` | ReviewTarget（见Schema） | 否／不可空 | 省略不发送 | 待联签。仅B2审批待办，与待办的对象及版本逐项相等；审批ID不得为空。 |

### `Resource`

首期纳管九类，按各类型已接通的适配能力开放；WORKER不作为独立资源登记。发现、管理、消费分别验权。仅发现时 key、owner_ref、group_ref、project_ref、origin_ref、risk_level、active_version_id 均为 null，runtime_refs=[]，compatibility=UNKNOWN；description 为审核过的发现摘要而非原清单；allowed_actions仅返回当前有权动作。生效版本仅在可信环境/泳道已确定且获准时返回。AVAILABLE=有消费权且已生效、未阻断、兼容；BLOCKED=有消费权但尚未满足生命周期或兼容门禁；无消费权则按可否申请分别为REQUESTABLE/NOT_AUTHORIZED。权威事实失败返回错误而非伪造状态。隐藏对象不列出。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `kind` | 枚举：MCP / SKILL / PLUGIN / CODE / SERVICE / WORKFLOW / MODEL / AGENT / KNOWLEDGE_BASE | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `key` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `name` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `description` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `owner_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `group_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `project_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `origin_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `risk_level` | 枚举：LOW / MEDIUM / HIGH 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `status` | 枚举：REGISTERED / ARCHIVED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `allowed_actions` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 仅UI提示，不替代服务端授权 |
| `active_version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `access_state` | 枚举：AVAILABLE / REQUESTABLE / BLOCKED / NOT_AUTHORIZED | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `compatibility` | 枚举：COMPATIBLE / ADAPTER_REQUIRED / INCOMPATIBLE / UNKNOWN | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `runtime_refs` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `RelationView`

相对于路径资源的方向及本端版本；两端及关联版本均须可读，不以关联授予权限。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `direction` | 枚举：OUTBOUND / INBOUND | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `local_version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 确切不可变版本ID |
| `purpose` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `Relation`

关联对象版本和用途，SERVICE/CODE分别为独立资源。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 确切不可变版本ID |
| `purpose` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `MCPDetails`

受管MCP服务入口及工具清单稳定标识，统一登记，工具分别授权。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `kind` | 枚举：MCP | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `protocol_version` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `endpoint_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `tool_keys` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `SkillDetails`

不可变技能包、目标运行时及依赖；原始包留制品库。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `kind` | 枚举：SKILL | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `package_ref` | Ref（见Schema） | 是／不可空 | 无默认 | 不可变版本引用；由权威源校验，不能只按名称关联。 |
| `runtime_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `dependency_refs` | 数组&lt;Ref（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `PluginDetails`

插件制品与宿主接口版本，不等同Skill。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `kind` | 枚举：PLUGIN | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `package_ref` | Ref（见Schema） | 是／不可空 | 无默认 | 不可变版本引用；由权威源校验，不能只按名称关联。 |
| `host_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `interface_version` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `dependency_refs` | 数组&lt;Ref（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `CodeDetails`

代码仓库、路径、提交和业务功能说明；仅人工确认后保存外部评审规则引用。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `kind` | 枚举：CODE | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `repository_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `path` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `commit_sha` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `function_description` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `review_binding_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `ServiceDetails`

逻辑服务及独立CODE资源关系；非 CI 的环境目标由发布绑定维护，不放入服务版本。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `kind` | 枚举：SERVICE | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `service_key` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `function_description` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `code_relations` | 数组&lt;Relation（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `WorkflowDetails`

Definition确切封存版本及模板Schema引用（历史Dify定义仍按原义引用）；审批策略归审批域，定义和DSL不转存。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `kind` | 枚举：WORKFLOW | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `definition_ref` | Ref（见Schema） | 是／不可空 | 无默认 | 不可变版本引用；由权威源校验，不能只按名称关联。 |
| `input_schema_ref` | Ref（见Schema） | 是／不可空 | 无默认 | 不可变版本引用；由权威源校验，不能只按名称关联。 |
| `approval_policy_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `dependency_refs` | 数组&lt;Ref（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `ModelDetails`

首期范围、按类型验收后开放：受管模型逻辑ID、各环境路由引用及计量策略，不接收API Key。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `kind` | 枚举：MODEL | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `logical_model_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `capabilities` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `route_refs` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data_class` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `quota_policy_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `AgentDetails`

首期范围、按类型验收后开放：受管入口、输入输出约束和依赖/权限/预算上界。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `kind` | 枚举：AGENT | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `entry_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `protocol` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `io_schema_ref` | Ref（见Schema） | 是／不可空 | 无默认 | 不可变版本引用；由权威源校验，不能只按名称关联。 |
| `dependency_refs` | 数组&lt;Ref（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `permission_bound_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `budget_policy_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `KnowledgeDetails`

首期范围、按类型验收后开放：源数据集、环境、文档范围/等级与策略，不保存原文。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `kind` | 枚举：KNOWLEDGE_BASE | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `source_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `dataset_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `environment_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 真实环境标识，不以客户端值替代身份 |
| `data_scope_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `data_class` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `policy_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `ResourceDetails`

按kind选择唯一分支，须与资源登记kind一致。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `value` | 以下唯一分支：MCPDetails（见Schema） / SkillDetails（见Schema） / PluginDetails（见Schema） / CodeDetails（见Schema） / ServiceDetails（见Schema） / WorkflowDetails（见Schema） / ModelDetails（见Schema） / AgentDetails（见Schema） / KnowledgeDetails（见Schema） | 是／不可空 | 无默认 | 按kind选择唯一分支，须与资源登记kind一致。 |

### `ResourceManifest`

最小治理引用，不复制原生配置。details按资源kind选择分支，来源和内容摘要经资源域验证；厂商原生Schema适配仍待联调。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `origin_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `content_ref` | Ref（见Schema） | 是／不可空 | 无默认 | 不可变版本引用；由权威源校验，不能只按名称关联。 |
| `description` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `relations` | 数组&lt;Relation（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `details` | ResourceDetails（见Schema） | 是／不可空 | 无默认 | 按kind选择唯一分支，须与资源登记kind一致。 |

### `Version`

资源版本仅DRAFT/SEALED；registration_approval_id是策略需要时的独立审批引用，不复制审批状态。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `state` | 枚举：DRAFT / SEALED | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 权威版本内容SHA-256 |
| `manifest` | ResourceManifest（见Schema） | 是／不可空 | 无默认 | 最小治理引用，不复制原生配置。details按资源kind选择分支，来源和内容摘要经资源域验证；厂商原生Schema适配仍待联调。 |
| `registration_approval_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `Connection`

已纳管连接元数据，不含密钥及可用的管理凭据。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `environment_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 真实环境标识，不以客户端值替代身份 |
| `provider` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `endpoint` | 字符串 / uri，匹配 ^https:// | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `purpose` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `enabled` | 布尔 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `Check`

实际连通性检查；不可用用登记码，不探测任意URL。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `status` | 枚举：AVAILABLE / UNAVAILABLE | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `checked_at` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `code` | 整数，0–9007199254740991 | 是／不可空 | 无默认 | 登记数字错误码，成功0 |

### `Binding`

发布域权威生效版本指针及持久阻断。 已锁定必有阻断ID，入口未全部确认时为PENDING_CONFIRMATION；未锁定时ID为空且为NOT_BLOCKED。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `environment_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 真实环境标识，不以客户端值替代身份 |
| `lane_key` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `generation` | 整数，0–9007199254740991 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `active_version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `blocked` | 布尔 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `block_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `enforcement_status` | 枚举：NOT_BLOCKED / PENDING_CONFIRMATION / CONFIRMED | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `Target`

真实纳管目标；required决定激活时必须读回。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `target_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `connection_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `required` | 布尔 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `BindingConfig`

目标仅使用非 CI 的环境目标及入口。pipeline_ref、test_pipeline_ref、rollback_pipeline_ref 仅保留旧报文形状，目标不得写入或执行。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `targets` | 数组&lt;Target（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `pipeline_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `test_pipeline_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `rollback_pipeline_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `entry_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `BindingVersion`

绑定版本独立于生效版本指针；未确认候选不能封存。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `binding_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `state` | 枚举：DRAFT / SEALED | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 权威版本内容SHA-256 |
| `config` | BindingConfig（见Schema） | 是／不可空 | 无默认 | 目标仅使用非 CI 的环境目标及入口。pipeline_ref、test_pipeline_ref、rollback_pipeline_ref 仅保留旧报文形状，目标不得写入或执行。 |

### `Pipeline`

已弃用的历史候选报文，仅兼容旧消费者；不代表目标提供 CI 查询。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `name` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `available` | 布尔 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `ambiguous` | 布尔 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `Evidence`

权威来源证据引用，执行前独立读回；UI或模型自报不算证据。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `kind` | 枚举：COMMIT / REVIEW / TEST / ACCEPTANCE / ARTIFACT / DEPLOYMENT / INDEX | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 权威版本内容SHA-256 |

### `PlanInput`

发布输入；软件部署必须含不可变制品及当前评审、测试、验收证据；ENABLE必带当前block_id。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `action` | 枚举：PUBLISH / ROLLBACK / DISABLE / ENABLE | 是／不可空 | 无默认 | 受权限域按对象和范围核验的动作 |
| `resource_version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `binding_version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `artifact_ref` | Ref（见Schema） | 否／不可空 | 省略不发送 | 不可变版本引用；由权威源校验，不能只按名称关联。 |
| `evidence_refs` | 数组&lt;Evidence（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `block_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `reason` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 人可读操作原因，审计时最小化 |

### `Plan`

只读实时预览；input_digest覆盖确切输入、版本及摘要、目标、证据、环境泳道及代次；preview_digest绑定原预览、调用者范围及绝对截止。发布域共享短TTL权威记录可按preview_digest取回原预览，不形成待发布计划，也不在BFF留业务记录。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `input` | PlanInput（见Schema） | 是／不可空 | 无默认 | 发布输入；软件部署必须含不可变制品及当前评审、测试、验收证据；ENABLE必带当前block_id。 |
| `input_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 由权威域规范化确认输入计算的SHA-256 |
| `expected_generation` | 整数，0–9007199254740991 | 是／不可空 | 无默认 | 预览的权威发布代次，不得省略或默认 |
| `resource_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `binding_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `binding_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `environment_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 真实环境标识，不以客户端值替代身份 |
| `lane_key` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `targets` | 数组&lt;Target（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `expires_at` | 字符串 / date-time | 是／不可空 | 无默认 | 权威服务端UTC有效期 |
| `preview_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `PlanSubmission`

首次提交按preview_digest找回发布域原预览及原截止，核对摘要、代次和当前门禁后封存候选。已受理同键同参当前验权后优先恢复原回执。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `input` | PlanInput（见Schema） | 是／不可空 | 无默认 | 发布输入；软件部署必须含不可变制品及当前评审、测试、验收证据；ENABLE必带当前block_id。 |
| `input_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 由权威域规范化确认输入计算的SHA-256 |
| `expected_generation` | 整数，0–9007199254740991 | 是／不可空 | 无默认 | 预览的权威发布代次，不得省略或默认 |
| `preview_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `Publication`

消费确切审批输入；不得只传审批ID或省略代次。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `approval_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `action` | 枚举：PUBLISH / ROLLBACK / DISABLE / ENABLE | 是／不可空 | 无默认 | 受权限域按对象和范围核验的动作 |
| `resource_version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `binding_version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `input_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 由权威域规范化确认输入计算的SHA-256 |
| `expected_generation` | 整数，0–9007199254740991 | 是／不可空 | 无默认 | 预览的权威发布代次，不得省略或默认 |

### `PublicationAccepted`

发布执行专用202：审批消费已确认且持久入队；原受理回执为QUEUED，当前状态另查询操作。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `operation_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 权威域持久操作ID |
| `status` | 枚举：QUEUED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |

### `TargetReceipt`

apply_evidence_ref为应用回执；readback_evidence_ref为独立目标读回证据，observed_at为读回时点。缺失保持null，不用应用回执填充读回引用；必要目标必须全部VERIFIED且有独立读回证据才可激活。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `target_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `required` | 布尔 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `status` | 枚举：PENDING / APPLIED / VERIFIED / NOT_APPLIED / UNKNOWN / FAILED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `apply_evidence_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `readback_evidence_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `observed_at` | 字符串 / date-time 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `Operation`

发布域持久操作；动作、资源与绑定版本及摘要为受理时锁定的权威事实，不从当前生效版本指针推断。AUTHORIZING/RECONCILING不是成功，证据逐目标返回；确认消费后才可QUEUED，核验生效版本指针后才有verified_generation。 图2A：成功须有非空目标回执，发布域按原操作核验必需目标集合、普通入口覆盖、代次及阻断修订。发布或回滚确认新代次，停用确认拒绝，启用确认恢复门禁及重开；部分确认保持RECONCILING。历史成功不代表当前可用，另查绑定；控制面不推导成功。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `binding_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `action` | 枚举：PUBLISH / ROLLBACK / DISABLE / ENABLE | 是／不可空 | 无默认 | 受权限域按对象和范围核验的动作 |
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `resource_version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `resource_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `binding_version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `binding_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `status` | 枚举：AUTHORIZING / QUEUED / APPLYING / VERIFYING / RECONCILING / SUCCEEDED / FAILED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `expected_generation` | 整数，0–9007199254740991 | 是／不可空 | 无默认 | 预览的权威发布代次，不得省略或默认 |
| `verified_generation` | 整数，0–9007199254740991 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `approval_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `consumption_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `input_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 由权威域规范化确认输入计算的SHA-256 |
| `receipts` | 数组&lt;TargetReceipt（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `failure_code` | 整数，100000–999999 或 null | 是／可空 | 无默认 | 仅FAILED使用已登记且适用于发布动作的六位异步错误码，其他状态为null。 |

### `Role`

权限域角色动作清单，不能靠固定前端角色判权。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `name` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `actions` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `Scope`

范围约束；缺省不得推导为通配，由权限策略拒绝或按明示范围核验。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `project_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `environment_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 真实环境标识，不以客户端值替代身份 |
| `data_scope_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `PublicationApprovalInputs`

审批锁定的原发布输入，不读取当前候选替代；plan内含理由、版本及摘要、代次、目标、环境泳道、证据和原预览截止；scope由权威授权确认，input_digest须与Approval及plan一致。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `kind` | 枚举：PUBLICATION | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `approval_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `object_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `object_version` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `input_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 由权威域规范化确认输入计算的SHA-256 |
| `scope` | Scope（见Schema） | 是／不可空 | 无默认 | 受限范围，以权限域决策为准 |
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `plan` | Plan（见Schema） | 是／不可空 | 无默认 | 只读实时预览；input_digest覆盖确切输入、版本及摘要、目标、证据、环境泳道及代次；preview_digest绑定原预览、调用者范围及绝对截止。发布域共享短TTL权威记录可按preview_digest取回原预览，不形成待发布计划，也不在BFF留业务记录。 |
| `release_target_ref` | WorkflowReleaseTargetRef（见Schema） | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `ResourceAccessApprovalInputs`

授权申请的确切锁定输入，与Approval及当前审批ETag绑定；resource_version_id、tool_key仅在原申请不限定时为null，不能把null推导为通配；expires_at为申请授权截止，不是审批截止。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `kind` | 枚举：RESOURCE_ACCESS | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `approval_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `object_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `object_version` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `input_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 由权威域规范化确认输入计算的SHA-256 |
| `scope` | Scope（见Schema） | 是／不可空 | 无默认 | 受限范围，以权限域决策为准 |
| `subject_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 授权申请或查询对象，不是可信调用方身份 |
| `subject_kind` | 枚举：EMPLOYEE / ORGANIZATION | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `resource_version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `grant_action` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `tool_key` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `expires_at` | 字符串 / date-time | 是／不可空 | 无默认 | 权威服务端UTC有效期 |
| `reason` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 人可读操作原因，审计时最小化 |

### `WorkflowReleaseTargetRef`



| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `value` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `ResourceTransferApprovalInputs`

待联签。原资源移交快照；object_id 等于 resource_id，object_version 等于 governance_revision。新旧负责人及理由取原申请，缺失或不一致不得办理。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `kind` | 固定 RESOURCE_TRANSFER | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `approval_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `object_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `object_version` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `input_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 由权威域规范化确认输入计算的SHA-256 |
| `scope` | Scope（见Schema） | 是／不可空 | 无默认 | 受限范围，以权限域决策为准 |
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `governance_revision` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `old_owner_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `new_owner_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `reason` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 人可读操作原因，审计时最小化 |

### `WorkflowReviewInputs`

待联签。object_id 为流程实例，object_version 为送审材料版本；原稿、引用、资源、范围、策略和摘要均取原审批。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `kind` | 固定 WORKFLOW_REVIEW | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `approval_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `object_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `object_version` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `input_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 由权威域规范化确认输入计算的SHA-256 |
| `scope` | Scope（见Schema） | 是／不可空 | 无默认 | 受限范围，以权限域决策为准 |
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `material_refs` | 数组&lt;Ref（见Schema）&gt;，1–100 | 是／不可空 | 无默认 | 锁定材料ID、版本及摘要，逐项验权 |
| `review_text` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `submission_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `policy_version_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `ReviewTarget`

待联签。仅B2审批待办，与待办的对象及版本逐项相等；审批ID不得为空。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `workflow_instance_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `material_version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `TemplateLaunch`

待联签。仅31返回；主责服务键对应inputs，预算和期限仅不适用时为null。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `project_required` | 布尔 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `service_input_key` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `dependencies` | 数组&lt;Ref（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `approval_summary` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `budget` | Budget（见Schema） 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `deadline` | 字符串 / date-time 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `ApprovalInputs`

独立只读的审批输入投影，按可信对象及动作分支。只在获准审阅完整锁定输入时返回；无权字段不得以伪造值替代；不得包含凭据、密钥、内部URL或可执行令牌。原Approval模型不变。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `value` | 以下唯一分支：PublicationApprovalInputs（见Schema） / ResourceAccessApprovalInputs（见Schema） / ResourceTransferApprovalInputs（见Schema） / WorkflowReviewInputs（见Schema） | 是／不可空 | 无默认 | 独立只读的审批输入投影，按可信对象及动作分支。只在获准审阅完整锁定输入时返回；无权字段不得以伪造值替代；不得包含凭据、密钥、内部URL或可执行令牌。原Approval模型不变。 |

### `Grant`

实际授权由权限域拥有。新记录返回明确主体类型；不带类型的历史记录不得推定为组织授权。版本及工具限制不能扩大。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `subject_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 授权申请或查询对象，不是可信调用方身份 |
| `subject_kind` | 枚举：EMPLOYEE / ORGANIZATION | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `resource_version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `action` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 受权限域按对象和范围核验的动作 |
| `tool_key` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `scope` | Scope（见Schema） | 是／不可空 | 无默认 | 受限范围，以权限域决策为准 |
| `approval_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `expires_at` | 字符串 / date-time | 是／不可空 | 无默认 | 权威服务端UTC有效期 |
| `status` | 枚举：ACTIVE / REVOKED / EXPIRED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |

### `RoleBinding`

角色绑定及有效期，权限域在线复核。组织绑定存组织引用，执行时验证当前成员关系，不展开成个人绑定。新记录返回明确主体类型。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `role_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `subject_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 授权申请或查询对象，不是可信调用方身份 |
| `subject_kind` | 枚举：EMPLOYEE / ORGANIZATION | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `scope` | Scope（见Schema） | 是／不可空 | 无默认 | 受限范围，以权限域决策为准 |
| `expires_at` | 字符串 / date-time | 是／不可空 | 无默认 | 权威服务端UTC有效期 |
| `status` | 枚举：ACTIVE / REVOKED / EXPIRED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |

### `Quota`

计量域权威绝对额度配置。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `scope` | Scope（见Schema） | 是／不可空 | 无默认 | 受限范围，以权限域决策为准 |
| `subject_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 授权申请或查询对象，不是可信调用方身份 |
| `unit` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `period_start` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `period_end` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `limit` | 字符串，匹配 ^(0\|[1-9][0-9]*)(\.[0-9]+)?$ | 是／不可空 | 无默认 | 单页1–100，默认50 |

### `Balance`

周期余额权威计算；未知预占仍占额。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `account_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `unit` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `limit` | 字符串，匹配 ^(0\|[1-9][0-9]*)(\.[0-9]+)?$ | 是／不可空 | 无默认 | 单页1–100，默认50 |
| `settled` | 字符串，匹配 ^(0\|[1-9][0-9]*)(\.[0-9]+)?$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `reserved` | 字符串，匹配 ^(0\|[1-9][0-9]*)(\.[0-9]+)?$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `remaining` | 字符串，匹配 ^(0\|[1-9][0-9]*)(\.[0-9]+)?$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `as_of` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `config_revision` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**业务约束：**

- 同一账户、周期、单位和水位按定点值校验 remaining = max(0, limit - settled - reserved)；超限保留实耗，不能截断已结算量。

### `Usage`

按唯一 invocation_id 展示获权调用记录，目标包含未出站预占；缺少可信发生时间时基础 occurred_at 无法表达，须先会签兼容版本，不得伪造或漏计。员工归因与执行主体分别记录。RESERVED/UNKNOWN 的 settled 必须为 null；SETTLED 的 settled 为已确认用量（允许可信零），reserved 为零；RELEASED 的 settled 和 reserved 均为零。UNKNOWN 不因过期自动释放或变为零。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `invocation_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `employee_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 来自可信身份源 |
| `execution_subject_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `task_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `project_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `model_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `channel` | 枚举：HARNESS / DIFY / WORKER / GATEWAY / WORKFLOW | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `environment_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 真实环境标识，不以客户端值替代身份 |
| `unit` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `reserved` | 字符串，匹配 ^(0\|[1-9][0-9]*)(\.[0-9]+)?$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `settled` | 字符串，匹配 ^(0\|[1-9][0-9]*)(\.[0-9]+)?$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `state` | 枚举：RESERVED / SETTLED / RELEASED / UNKNOWN | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `occurred_at` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `UsageTokens`

已确认计量分项；未确认保留空值，缓存和推理不重复加总。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `input_tokens` | 字符串，匹配 ^(0\|[1-9][0-9]*)$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `output_tokens` | 字符串，匹配 ^(0\|[1-9][0-9]*)$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `total_tokens` | 字符串，匹配 ^(0\|[1-9][0-9]*)$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `cached_input_tokens` | 字符串，匹配 ^(0\|[1-9][0-9]*)$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `reasoning_tokens` | 字符串，匹配 ^(0\|[1-9][0-9]*)$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `UsageCost`

使用原币种；确认与估算分列。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `currency` | 字符串，匹配 ^[A-Z]{3}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `confirmed_amount` | 字符串，匹配 ^(0\|[1-9][0-9]*)(\.[0-9]+)?$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `estimated_amount` | 字符串，匹配 ^(0\|[1-9][0-9]*)(\.[0-9]+)?$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `UsageMetrics`

计量域在完整授权范围内计算；控制面不重新聚合。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `invocation_count` | 整数，0–9007199254740991 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `physical_call_count` | 整数，0–9007199254740991 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `unknown_count` | 整数，0–9007199254740991 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `tokens` | UsageTokens（见Schema） 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `token_unknown_count` | 整数，0–9007199254740991 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `costs` | 数组&lt;UsageCost（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `cost_unknown_count` | 整数，0–9007199254740991 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**业务约束：**

- physical_call_count、unknown_count、token_unknown_count 和 cost_unknown_count 分别不大于 invocation_count；由聚合契约测试验证字段间关系。
- costs 按原币种分列，同一币种最多一行；按调用和锁定分项去重，确认后仅替换该分项的估算。

### `EmployeeUsage`

按稳定员工 ID 归因，历史缺失显示名为空。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `employee_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 来自可信身份源 |
| `display_name` | 字符串，长度1–256 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `metrics` | UsageMetrics（见Schema） | 是／不可空 | 无默认 | 计量域在完整授权范围内计算；控制面不重新聚合。 |

### `EmployeeUsageList`

员工 ID 升序，游标由计量权威签发，控制面不解释。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;EmployeeUsage（见Schema）&gt;，≤100，元素唯一 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |
| `as_of` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**业务约束：**

- 同一授权范围、过滤条件及读水位下按 employee_id 校验页内与跨页唯一性，禁止同标识异值重复。

### `InvocationMeasurement`

使用验真的历史证据；缺失或不可见保持空，额度不代表货币。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `resource_version_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `provider_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `price_version` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `org_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `session_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `workflow_run_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `node_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `receipt_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `ledger_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `latency_ms` | 整数，0–9007199254740991 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `result_status` | 枚举：SUCCESS / FAILED / CANCELED / UNKNOWN | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `token_state` | 枚举：CONFIRMED / PARTIAL / UNKNOWN / NOT_APPLICABLE | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `tokens` | UsageTokens（见Schema） 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `cost_state` | 枚举：CONFIRMED / ESTIMATED / UNKNOWN / NOT_APPLICABLE | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `costs` | 数组&lt;UsageCost（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

**业务约束：**

- costs 每币种至多一行。CONFIRMED 须全部适用分项已确认；ESTIMATED 须全部适用分项仅有估算；NOT_APPLICABLE 须有明确不适用依据。
- 旧版部分确认的降级表示待会签，不得以 CONFIRMED 表示部分结果。增强版另行协商，不在本枚举中启用 PARTIAL。

### `UsageDetail`

按唯一 invocation_id 展示获权调用记录，目标包含未出站预占；缺少可信发生时间时基础 occurred_at 无法表达，须先会签兼容版本，不得伪造或漏计。员工归因与执行主体分别记录。RESERVED/UNKNOWN 的 settled 必须为 null；SETTLED 的 settled 为已确认用量（允许可信零），reserved 为零；RELEASED 的 settled 和 reserved 均为零。UNKNOWN 不因过期自动释放或变为零。历史模型、渠道或额度证据不足时，允许为空的字段显式返回 null，不得以零代替未知。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `invocation_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `employee_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 来自可信身份源 |
| `execution_subject_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `task_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `project_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `model_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `channel` | 枚举：HARNESS / DIFY / WORKER / GATEWAY / WORKFLOW 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `environment_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 真实环境标识，不以客户端值替代身份 |
| `unit` | 字符串，长度1–256 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `reserved` | 字符串，匹配 ^(0\|[1-9][0-9]*)(\.[0-9]+)?$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `settled` | 字符串，匹配 ^(0\|[1-9][0-9]*)(\.[0-9]+)?$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `state` | 枚举：RESERVED / SETTLED / RELEASED / UNKNOWN | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `occurred_at` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `measurement` | InvocationMeasurement（见Schema） | 是／不可空 | 无默认 | 使用验真的历史证据；缺失或不可见保持空，额度不代表货币。 |

**业务约束：**

- 同一调用同一水位，原始 TOKEN 的 SETTLED 且 token_state 为 CONFIRMED 时，settled 与 tokens.total_tokens 定点相等；折算量须另定单位及规则，不重复加计缓存和推理子项。

### `UsageSummary`

按同一授权范围、筛选条件及单位，以唯一 invocation_id 去重，包含未出站预占；settled 仅合计已确认结算量，reserved 包含未知占额，unknown_count 为最终用量未确定的调用数。未知不计作零，不跨单位求和；物理出站次数另凭可信出站事实统计。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `unit` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `settled` | 字符串，匹配 ^(0\|[1-9][0-9]*)(\.[0-9]+)?$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `reserved` | 字符串，匹配 ^(0\|[1-9][0-9]*)(\.[0-9]+)?$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `unknown_count` | 整数，0–9007199254740991 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `as_of` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `Audit`

独立审计权威的最小事件事实，id为审计事件标识，trace_id为业务审计链标识而非技术Trace ID。INTENT仅为意图，OBSERVED为已观察事实，UNKNOWN为待核对，不证明成功；详情须在源域独立验权。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `trace_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `action` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 受权限域按对象和范围核验的动作 |
| `object_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `actor_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `occurred_at` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `outcome` | 枚举：INTENT / OBSERVED / SUCCEEDED / FAILED / UNKNOWN | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `ChatBinding`

统一办公适配层确认的稳定群引用。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `project_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `conversation_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `provider` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `Decision`

经人工确认的项目决议，引用源证据。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `project_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `evidence_ref` | Ref（见Schema） | 是／不可空 | 无默认 | 不可变版本引用；由权威源校验，不能只按名称关联。 |
| `summary` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `Notification`

消息派发回执不决定任务状态。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `task_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `status` | 枚举：PENDING / DELIVERED / RECONCILING / FAILED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `receipt_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `Citation`

文档级许可引用；每次读取重新验证版本及权限，原文访问沿源系统限制。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 路径/对象稳定不透明ID |
| `document` | Ref（见Schema） | 是／不可空 | 无默认 | 不可变版本引用；由权威源校验，不能只按名称关联。 |
| `title` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `excerpt` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `source_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `fragment_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `position` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `updated_at` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `CitationList`

有限Top-K结果；无分页，next_cursor固定null，空结果items为空数组。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Citation（见Schema）&gt;，≤50 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

### `Traceability`

受权实时关联规格、评审、代码、测试与发布证据，证据不复制。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `requirement_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `spec` | Ref（见Schema） | 是／不可空 | 无默认 | 不可变版本引用；由权威源校验，不能只按名称关联。 |
| `evidence` | 数组&lt;Evidence（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `task_ids` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `approval_ids` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `ReviewContext`

只读 Git 的评审规则、实际提交及 Git 已展示的检查引用；不访问 CI。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `evidence` | 数组&lt;Evidence（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `required_checks` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `as_of` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `InteractiveRuntimeContext`

受管原生交互会话；会话必须由可信设备和身份服务核验，不允许作为正式任务调用或转用任务预算。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `kind` | 枚举：INTERACTIVE | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `session_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `TaskRuntimeContext`

仅桌面LOCAL当前有效领取；必须与任务中心当前任务、尝试、租约、设备及纪元一致。epoch至少1。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `kind` | 枚举：TASK | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `task_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `attempt_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `claim_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `epoch` | 整数，1–9007199254740991 | 是／不可空 | 无默认 | 当前租约纪元，旧纪元无效 |

### `RuntimeContext`

互斥上下文；TASK必须绑定真实任务及当前尝试、领取纪元；禁止省略字段伪装成交互会话。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `value` | 以下唯一分支：InteractiveRuntimeContext（见Schema） / TaskRuntimeContext（见Schema） | 是／不可空 | 无默认 | 互斥上下文；TASK必须绑定真实任务及当前尝试、领取纪元；禁止省略字段伪装成交互会话。 |

### `ModelRuntimeTarget`

只请求一个确切逻辑模型的锁版配置；权限域解析获准模型和实际受众，禁止请求任意上游。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `kind` | 枚举：MODEL_GATEWAY | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `runtime_config_ref` | RuntimeConfigRef（见Schema） | 是／不可空 | 无默认 | 仅由任务中心解析的不可变引用。目录返回基础配置；解析后配置锁定基础模型、执行范围、所选资源及依赖、允许工具和绑定代次。引用不是凭据，不含上游地址或厂商Key。 |

### `McpRuntimeTarget`

必须引用本轮或当前尝试的已解析配置；resource_ids只能收窄其中已锁定的MCP资源，确切版本及工具从配置和当前权限交集得出。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `kind` | 枚举：MCP_GATEWAY | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `runtime_config_ref` | RuntimeConfigRef（见Schema） | 是／不可空 | 无默认 | 仅由任务中心解析的不可变引用。目录返回基础配置；解析后配置锁定基础模型、执行范围、所选资源及依赖、允许工具和绑定代次。引用不是凭据，不含上游地址或厂商Key。 |
| `resource_ids` | 数组&lt;字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$&gt;，1–100，元素唯一 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `RuntimeTarget`

单一目标网关类型，各自独立受众凭据；不能把MCP委托用于模型或反向使用。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `value` | 以下唯一分支：ModelRuntimeTarget（见Schema） / McpRuntimeTarget（见Schema） | 是／不可空 | 无默认 | 单一目标网关类型，各自独立受众凭据；不能把MCP委托用于模型或反向使用。 |

### `Delegation`

身份域受众限定委托引用，不是Bearer令牌；audience为身份域按可信环境及目标解析的实际网关受众。模型委托model_refs仅一个逻辑模型的确切资源版本（与配置一致），MCP为空；实际允许动作、工具/项目/数据范围由权威记录绑定。expires_at为原委托绝对截止；只通过原生安全通道兑换，不将凭据交给React。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `delegation_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `execution_subject` | 枚举：HARNESS | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `audience` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `environment_ref` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 真实环境标识，不以客户端值替代身份 |
| `context` | RuntimeContext（见Schema） | 是／不可空 | 无默认 | 互斥上下文；TASK必须绑定真实任务及当前尝试、领取纪元；禁止省略字段伪装成交互会话。 |
| `target` | RuntimeTarget（见Schema） | 是／不可空 | 无默认 | 单一目标网关类型，各自独立受众凭据；不能把MCP委托用于模型或反向使用。 |
| `model_refs` | 数组&lt;Ref（见Schema）&gt;，≤1 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `expires_at` | 字符串 / date-time | 是／不可空 | 无默认 | 权威服务端UTC有效期 |
| `policy_revision` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 权限域权威策略版本 |

### `Count`

源查询计数及统计时点。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `count` | 整数，0–9007199254740991 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `as_of` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `WorkflowDefinitionSummary`

当前可见的流程定义摘要。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `workflow_id` | 字符串，匹配 ^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `name` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `owner_ref` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `status` | 枚举：ACTIVE / ARCHIVED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `updated_at` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `WorkflowDefinitionPage`

按 Definition 的权限、筛选及游标分页。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;WorkflowDefinitionSummary（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

### `WorkflowDraft`

当前草稿，布局与 DSL 分离。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `workflow_id` | 字符串，匹配 ^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `name` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `owner_ref` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `status` | 枚举：ACTIVE / ARCHIVED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |
| `updated_at` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `dsl` | 对象 | 是／不可空 | 无默认 | 嵌套结构由 Workflow Definition 内部契约校验，控制面不改写。 |
| `layout` | 对象 | 是／不可空 | 无默认 | 嵌套结构由 Workflow Definition 内部契约校验，控制面不改写。 |
| `revision` | 字符串，匹配 ^[1-9][0-9]*$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `draft_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `WorkflowDraftReceipt`

持久保存回执；同键同请求返回原修订。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `revision` | 字符串，匹配 ^[1-9][0-9]*$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `draft_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `operation_id` | 字符串，匹配 ^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$ | 是／不可空 | 无默认 | 权威域持久操作ID |

### `WorkflowDefinitionCreated`

原子建立定义、初始草稿及回执；未封存和未发布。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `draft` | WorkflowDraft（见Schema） | 是／不可空 | 无默认 | 当前草稿，布局与 DSL 分离。 |
| `operation_id` | 字符串，匹配 ^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$ | 是／不可空 | 无默认 | 权威域持久操作ID |

### `WorkflowValidationIssue`

图诊断，path为JSON Pointer，node_id在非节点问题时为null。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `severity` | 枚举：ERROR / WARNING | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `path` | 字符串，长度0–4096 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `node_id` | 字符串，长度1–256 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `message` | 字符串，长度1–4096 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `WorkflowDependency`

确切资源版本和动作，按类型要求的摘要必填，受Definition源契约校验；仅引用，无凭据。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `resource_id` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `version` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `action` | 字符串，长度1–256 | 是／不可空 | 无默认 | 受权限域按对象和范围核验的动作 |
| `interface_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `artifact_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `WorkflowValidation`

已保存当前修订的发布校验，不启动节点；图校验失败仍为200 valid=false。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `revision` | 字符串，匹配 ^[1-9][0-9]*$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `mode` | 枚举：RELEASE | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `valid` | 布尔 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `issues` | 数组&lt;WorkflowValidationIssue（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `dependency_manifest` | 数组&lt;WorkflowDependency（见Schema）&gt;，≤100 | 否／不可空 | 省略不发送 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `WorkflowVersionSummary`

不可变封存版本摘要，非发布或授权承诺；DEBUG历史可见性由Definition在线验权。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `workflow_id` | 字符串，匹配 ^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `version_id` | 字符串，匹配 ^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$ | 是／不可空 | 无默认 | 确切不可变版本ID |
| `version_no` | 字符串，匹配 ^[1-9][0-9]*$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `source_revision` | 字符串，匹配 ^[1-9][0-9]*$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `purpose` | 枚举：RELEASE_CANDIDATE / DEBUG | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `definition_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `manifest_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `created_at` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `WorkflowVersionPage`

按Definition有权版本、version_no降序及游标分页。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;WorkflowVersionSummary（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

### `WorkflowEngineCompatibility`

封存时的引擎兼容约束。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `dsl_schema_version` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `node_registry_revision` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `engine_contract_major` | 字符串，长度1–256 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |

### `WorkflowVersion`

仅受权设计态读回指定封存版本，依赖及兼容性为原版本事实，不解析latest。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `workflow_id` | 字符串，匹配 ^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `version_id` | 字符串，匹配 ^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$ | 是／不可空 | 无默认 | 确切不可变版本ID |
| `version_no` | 字符串，匹配 ^[1-9][0-9]*$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `source_revision` | 字符串，匹配 ^[1-9][0-9]*$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `purpose` | 枚举：RELEASE_CANDIDATE / DEBUG | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `definition_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `manifest_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `created_at` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `dsl` | 对象 | 是／不可空 | 无默认 | 嵌套结构由 Workflow Definition 内部契约校验，控制面不改写。 |
| `layout` | 对象 | 否／不可空 | 省略不发送 | 嵌套结构由 Workflow Definition 内部契约校验，控制面不改写。 |
| `dependency_manifest` | 数组&lt;WorkflowDependency（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `engine_compatibility` | WorkflowEngineCompatibility（见Schema） | 是／不可空 | 无默认 | 封存时的引擎兼容约束。 |

### `WorkflowVersionCreated`

原子封存发布候选及写回执，原键重放保持原版本。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `version` | WorkflowVersionSummary（见Schema） | 是／不可空 | 无默认 | 不可变封存版本摘要，非发布或授权承诺；DEBUG历史可见性由Definition在线验权。 |
| `operation_id` | 字符串，匹配 ^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$ | 是／不可空 | 无默认 | 权威域持久操作ID |

### `WorkflowDefinitionAccepted`

仅Definition持久受理发布意图；不是发布域QUEUED、审批批准或环境生效。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `operation_id` | 字符串，匹配 ^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$ | 是／不可空 | 无默认 | 权威域持久操作ID |
| `status` | 枚举：ACCEPTED | 是／不可空 | 无默认 | 当前权威状态，不由前端推导 |

### `WorkflowDefinitionReceipt`

定义域操作回执。PUBLISH 仅在 CONFIRMED 返回非空 downstream_ref，表示交接确认而非发布生效；其余状态返回 null。仅发布 REJECTED 返回脱敏 failure_reason。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `operation_id` | 字符串，匹配 ^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$ | 是／不可空 | 无默认 | 权威域持久操作ID |
| `workflow_id` | 字符串，匹配 ^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `version_id` | 字符串，匹配 ^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$ 或 null | 是／可空 | 无默认 | 确切不可变版本ID |
| `kind` | 枚举：CREATE / SAVE / SEAL / PUBLISH / ARCHIVE | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `state` | 枚举：PENDING / CONFIRMED / REJECTED / RECONCILING | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `downstream_ref` | 字符串，长度1–256 或 null | 是／可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `created_at` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `updated_at` | 字符串 / date-time | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `failure_reason` | 枚举：APPROVAL_REJECTED / TARGET_NOT_AVAILABLE / POLICY_DENIED / VERSION_NOT_ELIGIBLE / PUBLISH_REJECTED | 否／不可空 | 省略不发送 | 仅 PUBLISH + REJECTED 的稳定脱敏分类。 |

### `ContinuationContext`

续改预览绑定父任务和至少一个确切成果版本；首次提交必须完全匹配。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `parent_task_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `artifact_refs` | 数组&lt;Ref（见Schema）&gt;，1–100 | 是／不可空 | 无默认 | 锁定成果版本引用，逐项验权 |

### `ReviewDraft`

任务中心验证来源和版本后的待送审草稿；摘要由服务端签发并绑定实例、材料、资源与范围。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `resource_id` | 字符串，长度1–128，匹配 ^[A-Za-z0-9_.:-]+$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `material_refs` | 数组&lt;Ref（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 锁定材料ID、版本及摘要，逐项验权 |
| `scope` | Scope（见Schema） | 是／不可空 | 无默认 | 受限范围，以权限域决策为准 |
| `submission_digest` | 字符串，匹配 ^sha256:[a-f0-9]{64}$ | 是／不可空 | 无默认 | 按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。 |
| `review_text` | 字符串，长度1–4096 | 否／不可空 | 省略不发送 | 待联签。B2完整原稿，参与 submission_digest；仅向获准发起人提供。 |

### `ReviewConfirmation`

确认或重提成功时已持久创建唯一审批；未知不得以 200 返回空审批。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `current_approval` | CurrentApproval（见Schema） | 是／不可空 | 无默认 | 当前材料版本的单一审批申请；任一有权资源负责人批准即通过。状态由审批服务给出，客户端不统计负责人决议。退回和拒绝按审批服务的独立规则处理。 |

### `TaskList`

授权列表；无下一页为null，空items为[]。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Task（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

### `MaterialList`

授权列表；无下一页为null，空items为[]。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Material（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

### `TaskEventList`

授权列表；无下一页为null，空items为[]。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;TaskEvent（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

### `ArtifactList`

授权列表；无下一页为null，空items为[]。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Artifact（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

### `ProjectList`

授权列表；无下一页为null，空items为[]。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Project（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

### `ResourceList`

授权列表；无下一页为null，空items为[]。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Resource（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

### `TemplateList`

授权列表；无下一页为null，空items为[]。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Template（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

### `FlowList`

授权列表；无下一页为null，空items为[]。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Flow（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

### `TodoList`

授权列表；无下一页为null，空items为[]。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Todo（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

### `VersionList`

授权列表；无下一页为null，空items为[]。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Version（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

### `RelationViewList`

授权列表；无下一页为null，空items为[]。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;RelationView（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

### `ConnectionList`

授权列表；无下一页为null，空items为[]。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Connection（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

### `BindingList`

授权列表；无下一页为null，空items为[]。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Binding（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

### `BindingVersionList`

授权列表；无下一页为null，空items为[]。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;BindingVersion（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

### `PipelineList`

授权列表；无下一页为null，空items为[]。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Pipeline（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

### `OperationList`

授权列表；无下一页为null，空items为[]。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Operation（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

### `ApprovalList`

授权列表；无下一页为null，空items为[]。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Approval（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

### `RoleList`

授权列表；无下一页为null，空items为[]。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Role（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

### `RoleBindingList`

授权列表；无下一页为null，空items为[]。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;RoleBinding（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

### `GrantList`

授权列表；无下一页为null，空items为[]。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Grant（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

### `QuotaList`

授权列表；无下一页为null，空items为[]。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Quota（见Schema）&gt;，≤100，元素唯一 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

**业务约束：**

- 同一授权范围、过滤条件及读水位下按 id 校验页内与跨页唯一性，禁止同标识异值重复。

### `UsageList`

授权列表；无下一页为null，空items为[]。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Usage（见Schema）&gt;，≤100，元素唯一 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

**业务约束：**

- 同一授权范围、过滤条件及读水位下按 invocation_id 校验页内与跨页唯一性，禁止同标识异值重复。

### `AuditList`

授权列表；无下一页为null，空items为[]。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;Audit（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

### `ChatBindingList`

授权列表；无下一页为null，空items为[]。

| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |
|---|---|---|---|---|
| `items` | 数组&lt;ChatBinding（见Schema）&gt;，≤100 | 是／不可空 | 无默认 | 已授权、稳定排序的结果集合 |
| `next_cursor` | 字符串，长度1–2048 或 null | 是／可空 | 无默认 | 下一页不透明游标，无下一页为null |

## 6. 追溯与冻结门禁

| 页面 | 目标操作标识 |
|---|---|
| UI-01 | getEnvironment, getMe |
| UI-02 | getMe, delegateHarness, listTasks, previewTask, startTask, getTask, getTaskOperation, listTaskMaterials, listTaskEvents, cancelTask, continueTask, claimTask, getClaim, renewClaim, recordClaimEvent, completeClaim, listTaskArtifacts, getArtifact, issueArtifactTicket, recommendTemplates, listTodos, getTodoCount |
| UI-03 | getMe, delegateHarness, claimTask, getClaim, renewClaim, recordClaimEvent, completeClaim |
| UI-04 | listProjects |
| UI-05 | listProjects, getProject, listProjectTasks, listProjectServices, listFlows |
| UI-06 | listTasks, previewTask, startTask, getTask, listProjects, getProject |
| UI-07 | listTasks, getTask, getTaskOperation, listTaskEvents, listProjectTasks, requestRequirementReview, getTraceability |
| UI-08 | listTasks, getTask, getTaskOperation, listTaskEvents, cancelTask, listTaskArtifacts, getArtifact, issueArtifactTicket, listProjectTasks, getTraceability, startDevTask |
| UI-09 | getProject, listProjectServices, getTraceability, startIndexRun, listRelations, getReviewContext, listBindings |
| UI-10 | listTaskMaterials, listTemplates, getTemplateVersion, recommendTemplates, startFlow |
| UI-11 | getTaskOperation, listTaskEvents, listFlows, startFlow, getFlow, confirmMaterials, resubmitFlow, reconcileDispatch, listApprovals, getApproval, getApprovalInputs |
| UI-12 | getProject, listChats, bindChat, getChatBinding, recordDecision, getDecision, notifyTask, getNotification |
| UI-13 | getFlow, confirmMaterials, listTodos, getTodo, getTodoCount, listApprovals, getApproval, getApprovalInputs, decideApproval, withdrawApproval |
| UI-14 | listResources |
| UI-15 | listResources, getResource, listRelations, requestAccess, listGrants, fulfillAccess |
| UI-16 | getArtifact, issueArtifactTicket, retrieveKnowledge, readCitation |
| UI-17 | getOverview, listResources, listConnections |
| UI-18 | listResources, createResource, getResource, editResource, listResourceVersions, createResourceVersion, getResourceVersion, editResourceVersion, submitResourceVersion, listConnections, createConnection, getConnection, editConnection, checkConnection, listApprovals, getApproval |
| UI-19 | getResourceVersion, listBindings, getBinding, listBindingVersions, getBindingVersion, previewPlan, submitPlan, startPublication, listOperations, getOperation, reconcileOperation, blockBinding, listApprovals, getApproval, getApprovalInputs, decideApproval, withdrawApproval |
| UI-20 | getResource, editResource, transferResource, fulfillTransfer, listApprovals, getApproval, getApprovalInputs, decideApproval, withdrawApproval, listRoles, createRole, getRole, editRole, listRoleBindings, createRoleBinding, getRoleBinding, revokeRoleBinding, requestAccess, listGrants, fulfillAccess, revokeGrant |
| UI-21 | startIndexRun, listResources, createResource, getResource, listResourceVersions, createResourceVersion, getResourceVersion, editResourceVersion, listRelations, getReviewContext, listConnections, createConnection, getConnection, editConnection, checkConnection, listBindings, createBinding, getBinding, listBindingVersions, createBindingVersion, getBindingVersion, editBindingVersion |
| UI-22 | listTemplates, getTemplateVersion, listResources, createResource, listResourceVersions, createResourceVersion, getResourceVersion, editResourceVersion, submitResourceVersion |
| UI-23 | listQuotaAccounts, getQuotaBalance, requestQuotaChange, fulfillQuotaChange, getUsageSummary, listUsage, getUsage, listEmployeeUsage, listAudit, getAuditTrace |
| UI-24 | getEnvironment, listConnections, getConnection, checkConnection |
| UI-25 | getEnvironment, getMe |

| 时序 | 相关桌面操作（运行域逐跳仍以专项为准） |
|---|---|
| SEQ-01 | delegateHarness, listTasks, previewTask, startTask, getTask, getTaskOperation, listTaskEvents, cancelTask, continueTask, claimTask, getClaim, renewClaim, recordClaimEvent, completeClaim, listTaskArtifacts, getArtifact, issueArtifactTicket |
| SEQ-02 | getTaskOperation, listTaskEvents, listTemplates, getTemplateVersion, recommendTemplates, listFlows, startFlow, getFlow, confirmMaterials, resubmitFlow, reconcileDispatch, listTodos, getTodo, getTodoCount, listApprovals, getApproval, getApprovalInputs, decideApproval, withdrawApproval |
| SEQ-03 | listResources, createResource, getResource, listResourceVersions, createResourceVersion, getResourceVersion, editResourceVersion, submitResourceVersion, listBindings, createBinding, getBinding, listBindingVersions, createBindingVersion, getBindingVersion, editBindingVersion, previewPlan, submitPlan, startPublication, listOperations, getOperation, reconcileOperation, listApprovals, getApproval, getApprovalInputs, decideApproval, withdrawApproval, listAudit, getAuditTrace |
| SEQ-04 | listBindings, createBinding, getBinding, listBindingVersions, createBindingVersion, getBindingVersion, editBindingVersion, previewPlan, submitPlan, startPublication, listOperations, getOperation, reconcileOperation, listAudit, getAuditTrace |
| SEQ-05 | getEnvironment, listConnections, checkConnection |
| SEQ-06 | delegateHarness, listQuotaAccounts, getQuotaBalance, requestQuotaChange, fulfillQuotaChange, getUsageSummary, listUsage, getUsage, listEmployeeUsage, listAudit, getAuditTrace |
| SEQ-07 | listResources, getResource, listApprovals, getApproval, getApprovalInputs, decideApproval, withdrawApproval, requestAccess, listGrants, fulfillAccess, revokeGrant, listAudit, getAuditTrace |
| SEQ-08 | getEnvironment, getMe, delegateHarness, listResources |
| SEQ-09 | delegateHarness |
| SEQ-10 | delegateHarness, listTasks, startTask, getTask, getTaskOperation, listTaskEvents, cancelTask |
| SEQ-11 | listTasks, startTask, getTask, getTaskOperation, listTaskEvents, listProjects, getProject, listProjectTasks, listProjectServices, requestRequirementReview, getTraceability, startIndexRun, startDevTask, listTodos, getTodo, getTodoCount, listRelations, getReviewContext, listApprovals, getApproval, getApprovalInputs, decideApproval |
| SEQ-12 | listTaskArtifacts, getArtifact, issueArtifactTicket, retrieveKnowledge, readCitation |
| SEQ-13 | listProjects, getProject, listChats, bindChat, getChatBinding, recordDecision, getDecision, notifyTask, getNotification |
| SEQ-14 | listResources, getResource, editResource, transferResource, fulfillTransfer, listBindings, getBinding, previewPlan, submitPlan, startPublication, listOperations, getOperation, reconcileOperation, blockBinding, listApprovals, getApproval, getApprovalInputs, decideApproval, revokeGrant, listAudit, getAuditTrace |

验收：每个操作的请求/成功/典型失败、注册错误码、HTTP码匹配、三字段与Location可达性做自动检查；消费者测试包含缺头、401过期、403撤权、跨租户/环境、409同键异参、412旧版本、真实游标、未知写重启恢复、旧纪元结果拒绝、独立源证据、部分聚合不可用、人工生产门禁。未完成真实API映射或未通过双端业务闭环的接口不得标为已上线；首批实际启用接口按业务链验收后逐项冻结；成果票据须通过§3.4全部拒绝及恢复用例，401认证响应头及405无正文例外须验证网关与控制面入口行为一致，幂等实际保留期及重启恢复须权威域确认并实测。版本兼容期限、各域SLA、源类型Schema及原生协议仍由相应负责人确认。双端计量须实测同一员工余额仅够一次时，大树 Workflow Engine 与 Harness 并发仅一笔放行至模型、重复回执不重复结算、未知用量不释放。

依据：[总体 V3.5](https://www.workbuddy.cn/space/d/atxSH7EnqsiupjQfYGlUQi)；[控制面专项 V1.3](https://www.workbuddy.cn/space/d/WxphzP4sl3Ycf89K5dFGCW)；[客户端 V1.1](https://www.workbuddy.cn/space/d/TkDpLiaXllumePB7QAdfu5)；[接口与事件 V1.3](https://www.workbuddy.cn/space/d/rQzSXZ9B5nuzBL2Ug9DNzK)；[错误码 V1.2](https://www.workbuddy.cn/space/d/B5rmyW0wqELQmimlgLn9i9)；[原 Governance V1.2（历史基线）](https://www.workbuddy.cn/space/d/9lyAFVkwVbO0LsdFMr93Xs)；[权限 V1.1](https://www.workbuddy.cn/space/d/cdgtnEG6tFVFHmRHvnUoxI)；[审批 V1.1](https://www.workbuddy.cn/space/d/AW4X3y0OmNX0vEPMRtUZdV)；[审计 V1.1](https://www.workbuddy.cn/space/d/ckzJGmQ2gmKIkMthG94zcn)；[Worker V1.1](https://www.workbuddy.cn/space/d/GaIGoSN34JKwUk9TEEO8cL)。

### 强制真实链路验收矩阵

| 路径 | 正常 | 拒绝 | 回执丢失／未知 |
|---|---|---|---|
| B1 任务及成果 | 有效预览→独立操作回执→权威任务快照→制品逐次验权 | 过期预览不建单；撤权后拒绝新读取及续传 | 原键恢复任务；票据首次成功但回执丢失且已过期，无原票据权威证据则保留原键 |
| B2 资源负责人审批 | 任一有权负责人批准，关闭并行待办，唯一派发 | 无负责人、权限收紧、旧材料版本均不放行；退回重提要重新确认 | 原审批原键恢复，派发以原 ID 查源回执；旧待办不能覆盖新审批 |
| B3 发布 | 在线验权与原键恢复；首次按受理审计→消费确认→复核且持久入队→202→逐目标执行审计与读回→激活前在线复核办理 | 代次漂移、阻断、无当前具名权限或审计不明，均不得启动或激活 | 消费已完成但响应/入队确认丢失，只核对原操作；原受理后代次前进仍恢复原回执；必要目标未读回不激活 |
| B3 员工硬额度 | 大树 Workflow Engine 与 Harness 代表同一员工并发，余额仅够一次，只有一笔在模型前获准 | 其余端不调用模型、不写额外消费流水 | 预占/结算回执丢失按原 invocation_id 查证；未知继续占额，重复回执只结算一次 |
| B3 配置锁版 | 两个已授权供应商模型可切换且不填Key；新建/续改预览锁定确切选集 | 改模型、Skill/MCP/插件版本或扩大工具仍用旧摘要须拒绝；MODEL 根为空及非MODEL根有配置均拒绝 | 已受理恢复只返原配置，权限/版本不明不得调用上游 |
| B3 模型与委托 | 两家已授权逻辑模型分别选择、预览、提交和调用，不填写 Key；任务查询锁定版本；本机、Worker 和大树 Workflow Engine 分别按各自权威执行上下文兑换 | 混用受众、跨环境、错配置摘要、旧纪元、撤权或任务结束后未过期凭据均拒绝；交互委托不能冒用任务；目录不可用不继续选配 | 原键不续期，未知签发/兑换按身份域原记录查证；首次提交配置漂移重新预览，已受理原键不重锁；未知物理调用不自动重发 |
| B3 紧急阻断 | 发布域锁定并读取各入口确认 | 版本冲突不覆写；无法核对的入口拒绝新调用 | 锁或回执未知按原键及同一绑定核对；旧代次确认不能覆盖当前锁 |
| 公共链路 | 请求号可定位权威操作、执行、回执或预算流水，即使未采样 | 路由非规范 400、未知 404、空正文 405；与真实网关一致 | 原修订号同键恢复；换修订号为异参；跨环境不重放 |

并发验收：B1 原预览确认后成果版本变化，首次命令拒绝但已有回执仍可重取；B2 旧材料确认与新版生成并发，只允许当前版本产生审批，同审批并发批准只派发一次；B3 原计划确认时发布代次变化，首次提交不得建审批；紧急阻断期间迟到的旧代次证据不得激活发布或确认新锁；余额变化不得伪造额度配置冲突。
