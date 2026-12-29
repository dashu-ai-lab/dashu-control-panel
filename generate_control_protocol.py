"""Generate the target control-plane contract and detailed specification from one model.
Does not change the local-demo contract or claim implementation. Run from any directory.
"""
import copy
import json
import re
from pathlib import Path
import argparse
import yaml

ROOT = Path(__file__).resolve().parent
PREFIX = '/api/v2'
BASE = 'https://www.workbuddy.cn/space/d/'
REFERENCES = {'总体 V3.5':'atxSH7EnqsiupjQfYGlUQi','控制面专项 V1.3':'WxphzP4sl3Ycf89K5dFGCW','客户端 V1.1':'TkDpLiaXllumePB7QAdfu5','接口与事件 V1.3':'rQzSXZ9B5nuzBL2Ug9DNzK','错误码 V1.2':'B5rmyW0wqELQmimlgLn9i9','原 Governance V1.2（历史基线）':'9lyAFVkwVbO0LsdFMr93Xs','权限 V1.1':'cdgtnEG6tFVFHmRHvnUoxI','审批 V1.1':'AW4X3y0OmNX0vEPMRtUZdV','审计 V1.1':'ckzJGmQ2gmKIkMthG94zcn','Worker V1.1':'GaIGoSN34JKwUk9TEEO8cL'}
# Field DSL: name[?]:type[~]  ? = optional; ~ = nullable; [] = array. Named schemas are exact references.
TYPES = {
 'id': {'type':'string','minLength':1,'maxLength':128,'pattern':'^[A-Za-z0-9_.:-]+$','example':'ref_001'},
 'text': {'type':'string','minLength':1,'maxLength':4096,'example':'示例说明'},
 'short': {'type':'string','minLength':1,'maxLength':256,'example':'示例名称'},
 'digest': {'type':'string','pattern':'^sha256:[a-f0-9]{64}$','example':'sha256:'+'a'*64},
 'time': {'type':'string','format':'date-time','example':'2026-12-19T12:00:00Z'},
 'uint': {'type':'integer','minimum':0,'maximum':9007199254740991,'example':1},
 'bool': {'type':'boolean','example':True},
 'decimal': {'type':'string','pattern':'^(0|[1-9][0-9]*)(\\.[0-9]+)?$','example':'10.00'},
 'url': {'type':'string','format':'uri','pattern':'^https://','example':'https://example.invalid/approved'},
 'cursor': {'type':'string','minLength':1,'maxLength':2048,'example':'opaque_cursor'},
 'etag': {'type':'string','pattern':'^"[^"\\r\\n]+"$','example':'"rev-1"'},
 'key': {'type':'string','minLength':16,'maxLength':128,'pattern':'^[A-Za-z0-9_-]+$','example':'demo-command-000001'},
 'limit': {'type':'integer','minimum':1,'maximum':100,'default':50,'example':50},
}
SCHEMAS={}
FIELD_DOCS={}

def type_schema(t):
    if t.endswith('~'):
        return {'anyOf':[type_schema(t[:-1]),{'type':'null'}]}
    if t.endswith('[]'):
        return {'type':'array','items':type_schema(t[:-2]),'maxItems':100}
    if '|' in t or t in {'HARNESS','MCP','SKILL','PLUGIN','CODE','SERVICE','WORKFLOW','MODEL','AGENT','KNOWLEDGE_BASE','INTERACTIVE','TASK','MODEL_GATEWAY','MCP_GATEWAY','QUEUED','ACCEPTED','PUBLICATION','RESOURCE_ACCESS','RELEASE','RELEASE_CANDIDATE','PUBLISH'}:
        return {'type':'string','enum':t.split('|')}
    if t in TYPES: return copy.deepcopy(TYPES[t])
    return {'$ref':'#/components/schemas/'+t}

def obj(fields):
    props, required = {}, []
    for f in fields.split():
        n,t=f.split(':',1)
        optional=n.endswith('?'); n=n.rstrip('?')
        props[n]=type_schema(t)
        if not optional: required.append(n)
    return {'type':'object','properties':props,'required':required,'additionalProperties':False}

def model(name, fields, desc):
    SCHEMAS[name]=obj(fields); SCHEMAS[name]['description']=desc
    FIELD_DOCS[name]=fields

model('Ref','id:id version_id:id digest:digest','不可变版本引用；由权威源校验，不能只按名称关联。')
model('Actor','employee_id:id tenant_id:id environment_ref:id display_name:short expires_at:time policy_revision:id capabilities:id[]','身份与权限服务验证后的当前员工及会话有效期；capabilities仅供UI显隐，不替代在线授权。')
model('Environment','environment_ref:id issuer:url audience:id api_versions:id[]','最小公开元数据，不含服务凭据或内部连接。')
model('Shard','source:id status:AVAILABLE|UNAVAILABLE as_of:time~ code:uint','来源分片；不可用时as_of为空，code为登记的服务端错误码，成功为0。')
model('Overview','resource_count:uint~ pending_review_count:uint~ pending_release_count:uint~ reconciling_count:uint~ published_count:uint~ shards:Shard[]','仅统计调用者有权范围；分片不可用的计数为null而非0。')
model('Project','id:id name:short description:text allowed_actions:id[]','项目源系统的可见项目；动作提示不授予权限。')
model('Material','id:id version_id:id digest:digest name:short source_ref:id','材料为已验权、明确版本的源引用；不传原文或本机路径。')
model('Artifact','id:id version_id:id digest:digest name:short media_type:short size_bytes:uint','成果版本与元数据；不返回永久或任意下载地址。')
model('Ticket','url:url expires_at:time artifact:Ref','受限成果读取票据；绑定签发主体、受众、租户、环境、设备、项目、确切版本及摘要、READ/DOWNLOAD动作。expires_at是绝对截止时间，不是授权承诺；每次读取由制品域实时验权，撤权即拒绝新读取。不得将URL当作可转让的永久凭据。')
model('Budget','status:AVAILABLE|INSUFFICIENT|UNKNOWN estimated_units:decimal unit:short','任务预算预检，不替代网关物理调用原子预占；UNKNOWN不能受理。')
model('RuntimeConfigRef','id:id version_id:id digest:digest','仅由任务中心解析的不可变引用。目录返回基础配置；解析后配置锁定基础模型、执行范围、所选资源及依赖、允许工具和绑定代次。引用不是凭据，不含上游地址或厂商Key。')
model('RuntimeResourceSelection','kind:SKILL|MCP|PLUGIN resource_ref:Ref tool_keys:id[]','单项显式选择：资源ID、确切版本及摘要。MCP至少一个工具；Skill/插件该字段为空，其传递依赖不得扩大已选MCP工具范围。')
SCHEMAS['RuntimeResourceSelection']['properties']['tool_keys'].update(maxItems=100,uniqueItems=True)
SCHEMAS['RuntimeResourceSelection'].update(**{'if':{'properties':{'kind':{'const':'MCP'}}},'then':{'properties':{'tool_keys':{'minItems':1}}},'else':{'properties':{'tool_keys':{'maxItems':0}}}})
model('TaskInput','kind:OPEN_TASK|REQUIREMENT project_ref?:id instruction:text material_refs:Ref[] execution_mode:LOCAL|BACKGROUND runtime_config_ref:RuntimeConfigRef runtime_resources:RuntimeResourceSelection[]','runtime_config_ref是目录基础模型引用；runtime_resources为显式选集，空数组表示未选，禁止按latest、静默启用、替换或降级。REQUIREMENT必须关联项目。')
SCHEMAS['TaskInput'].update(**{'if': {'properties': {'kind': {'const': 'REQUIREMENT'}}, 'required': ['kind']}, 'then': {'required': ['project_ref']}})
SCHEMAS['TaskInput']['properties']['runtime_resources'].update(
    maxItems=100, uniqueItems=True, description='按资源 ID 唯一；不得以不同版本、摘要或类型重复选择同一资源。',
    **{'x-unique-resource-id': True},
)
model('TaskPreviewIssue','kind:MISSING_MATERIAL|AMBIGUOUS_INTENT|UNSUPPORTED_OUTPUT message:text choices:short[]','客户端按kind展示阻塞原因，message只展示；无候选时choices为空。候选不是提交凭证，用户选择后更新输入并重新预览。')
model('TaskPreview','input:TaskInput input_digest:digest budget:Budget allowed_execution_modes:id[] missing_permissions:id[] blocking_issues:TaskPreviewIssue[] expected_outputs:short[] expires_at:time','只读确认视图，无建单或预占。预期输出不是成果承诺；未接入的材料能力不得接受本机路径。未解决阻塞项不得提交，提交端仍复核摘要、授权和预算。')
SCHEMAS['TaskPreview']['properties']['allowed_execution_modes'].update(
    items={'type': 'string', 'enum': ['LOCAL', 'BACKGROUND']}, maxItems=2, uniqueItems=True,
)
model('TaskSubmit','input:TaskInput preview_digest:digest','确认客户端原样提交预览返回的规范化输入；服务端重新计算并比对摘要。')
model('Task','id:id kind:OPEN_TASK|REQUIREMENT|WORKFLOW|DEVELOPMENT project_ref:id~ status:QUEUED|RUNNING|WAITING_APPROVAL|WAITING_EXTERNAL|RECOVERING|CANCEL_REQUESTED|RECONCILING|SUCCEEDED|FAILED|CANCELLED stage:short attempt_id:id~ execution_mode:LOCAL|BACKGROUND operation_id:id material_refs:Ref[] artifact_refs:Ref[] snapshot_sequence:uint updated_at:time allowed_actions:id[]','任务中心权威快照；业务阶段与运行状态分开；operation_id不要求等于id。snapshot_sequence是与快照一致的最后已反映任务事件序号，无事件为0。')
model('Accepted','operation_id:id status:QUEUED|ACCEPTED','202只表示已持久受理；Location指向同一领域的操作查询。')
model('TaskAccepted','operation_id:id status:QUEUED|ACCEPTED task_id:id','根任务ID与操作ID独立；返回任务定位及操作回执。')
model('TaskOperation','id:id task_id:id status:QUEUED|RUNNING|RECONCILING|SUCCEEDED|FAILED|CANCELLED failure_code:uint~ updated_at:time','任务操作权威回执；失败码仅为异步事实，不改查询HTTP状态。')
model('Claim','claim_id:id task_id:id attempt_id:id epoch:uint expires_at:time delegation_ref:id','本人受管设备当前租约；delegation_ref是短期受众限定委托引用，不是运行凭据正文。')
model('TaskEvent','event_id:id sequence:uint task_id:id attempt_id:id type:STARTED|PROGRESS|ARTIFACT_READY|STATE_CHANGED|CANCEL_REQUESTED occurred_at:time summary:text artifact_ref:Ref~','任务域持久事件，同一任务流从 1 开始；仅返回授权摘要和引用。')
SCHEMAS['TaskEvent']['properties']['sequence']['minimum'] = 1
CANCEL_RESPONSE_STATES = ['CANCEL_REQUESTED', 'RECONCILING', 'SUCCEEDED', 'FAILED', 'CANCELLED']
TASK_EVENT_QUERY_RULE = {'mutuallyExclusive': [['cursor', 'after_sequence']], 'violation-code': 400003}
model('ClaimEvent','event_id:id epoch:uint sequence:uint type:STARTED|PROGRESS summary:text','当前租约的启动和进度；不能代替可信终局。')
for schema_name, fields in {'Claim': ('epoch',), 'ClaimEvent': ('epoch', 'sequence')}.items():
    for field in fields:
        SCHEMAS[schema_name]['properties'][field]['minimum'] = 1
# 单报文只能校验事件类型与序号的组合；连续性和纪元仍由任务中心判定。
SCHEMAS['ClaimEvent']['allOf'] = [{
    'if': {'properties': {'type': {'const': 'STARTED'}}},
    'then': {'properties': {'sequence': {'const': 1}}},
    'else': {'properties': {'sequence': {'minimum': 2}}},
}]
async_code_schema = {'type': 'integer', 'minimum': 100000, 'maximum': 999999}
SCHEMAS['TaskOperation']['properties']['failure_code'] = {
    'anyOf': [async_code_schema, {'type': 'null'}],
    'description': '仅 FAILED 填写已登记的任务异步错误码；其他状态为 null。',
}
SCHEMAS['TaskOperation']['allOf'] = [{
    'if': {'properties': {'status': {'const': 'FAILED'}}},
    'then': {'properties': {'failure_code': {'type': 'integer'}}},
    'else': {'properties': {'failure_code': {'type': 'null'}}},
}]
model('Template','id:id version_id:id digest:digest name:short description:text','已发布模板的可见摘要。')
model('InputField','key:id label:short value_type:STRING|INTEGER|BOOLEAN|MATERIAL required:bool','首版受管输入Schema支持的类型；复杂模板是否支持须由模板域验证。')
model('TemplateVersion','id:id version_id:id digest:digest name:short inputs:InputField[] approval_policy_ref:id execution_mode:LOCAL|BACKGROUND','确切版本及输入约束；不返回节点凭据。')
model('InputValue','key:id value:short','字符串编码：STRING原值、INTEGER十进制、BOOLEAN true/false、MATERIAL为material_refs中版本ID；按模板字段校验，禁止未知或重复键。')
model('FlowInput','template_id:id template_version_id:id template_digest:digest project_ref?:id material_refs:Ref[] inputs:InputValue[]','提交明确已发布模板和确认输入；任务中心锁定审批策略版本。')
model('CurrentApproval','approval_id:id resource_id:id material_version_id:id policy_version_ref:id status:PENDING|APPROVED|RETURNED|WITHDRAWN|EXPIRED','当前材料版本的单一审批申请；任一有权资源负责人批准即通过。状态由审批服务给出，客户端不统计负责人决议。退回和拒绝按审批服务的独立规则处理。')
model('Flow','id:id task_id:id template:Ref status:DRAFT|WAITING_MATERIAL_CONFIRMATION|WAITING_APPROVAL|RETURNED|RUNNING|RECONCILING|SUCCEEDED|FAILED|CANCELLED material_refs:Ref[] current_approval:CurrentApproval~ dispatch_status:NOT_STARTED|PENDING|DISPATCHED|RECONCILING dispatch_operation_id:id~ receipt_ref:id~','审批、流程及派发分别展示；已批准不等于已派发。尚未建立审批时current_approval为null；重提替换为新申请，旧批准不放行新材料。')
model('Approval','id:id object_id:id object_version:id input_digest:digest action:id status:PENDING|APPROVED|RETURNED|WITHDRAWN|EXPIRED expires_at:time allowed_actions:id[]','审批域统一投影；按可信动作及对象类型分流，不按ID前缀。')
model('Todo','id:id kind:APPROVAL|TASK|MATERIAL_CONFIRMATION object_id:id object_version:id approval_id:id~ title:short project_ref:id~ requester_ref:id~ status:PENDING|COMPLETED|INVALIDATED due_at:time~ allowed_actions:id[]','按允许办理的对象和版本定位，客户端由kind构造内部深链接，不接受任意URL。不可展示或不适用的项目/发起人引用为null；旧版失效项不得计入待我处理。')
model('Resource','id:id kind:MCP|SKILL|PLUGIN|CODE|SERVICE|WORKFLOW|MODEL|AGENT|KNOWLEDGE_BASE key:id~ name:short description:text owner_ref:id~ group_ref:id~ project_ref:id~ origin_ref:id~ risk_level:LOW|MEDIUM|HIGH~ status:REGISTERED|ARCHIVED allowed_actions:id[] active_version_id:id~ access_state:AVAILABLE|REQUESTABLE|BLOCKED|NOT_AUTHORIZED compatibility:COMPATIBLE|ADAPTER_REQUIRED|INCOMPATIBLE|UNKNOWN runtime_refs:id[]','首期纳管九类，按各类型已接通的适配能力开放；WORKER不作为独立资源登记。发现、管理、消费分别验权。仅发现时 key、owner_ref、group_ref、project_ref、origin_ref、risk_level、active_version_id 均为 null，runtime_refs=[]，compatibility=UNKNOWN；description 为审核过的发现摘要而非原清单；allowed_actions仅返回当前有权动作。生效版本仅在可信环境/泳道已确定且获准时返回。AVAILABLE=有消费权且已生效、未阻断、兼容；BLOCKED=有消费权但尚未满足生命周期或兼容门禁；无消费权则按可否申请分别为REQUESTABLE/NOT_AUTHORIZED。权威事实失败返回错误而非伪造状态。隐藏对象不列出。')
model('RelationView','direction:OUTBOUND|INBOUND local_version_id:id resource_id:id version_id:id purpose:short','相对于路径资源的方向及本端版本；两端及关联版本均须可读，不以关联授予权限。')
model('Relation','resource_id:id version_id:id purpose:short','关联对象版本和用途，SERVICE/CODE分别为独立资源。')
# Per-kind registry fields are governance references, not raw vendor configs.
model('MCPDetails','kind:MCP protocol_version:short endpoint_ref:id tool_keys:id[]','受管MCP服务入口及工具清单稳定标识，统一登记，工具分别授权。')
model('SkillDetails','kind:SKILL package_ref:Ref runtime_ref:id dependency_refs:Ref[]','不可变技能包、目标运行时及依赖；原始包留制品库。')
model('PluginDetails','kind:PLUGIN package_ref:Ref host_ref:id interface_version:short dependency_refs:Ref[]','插件制品与宿主接口版本，不等同Skill。')
model('CodeDetails','kind:CODE repository_id:id path:short commit_sha:short function_description:text review_binding_ref?:id','代码仓库、路径、提交和业务功能说明；仅人工确认后保存外部评审规则引用。')
model('ServiceDetails','kind:SERVICE service_key:id function_description:text code_relations:Relation[]','逻辑服务及独立CODE资源关系；非 CI 的环境目标由发布绑定维护，不放入服务版本。')
model('WorkflowDetails','kind:WORKFLOW definition_ref:Ref input_schema_ref:Ref approval_policy_ref:id dependency_refs:Ref[]','Definition确切封存版本及模板Schema引用（历史Dify定义仍按原义引用）；审批策略归审批域，定义和DSL不转存。')
model('ModelDetails','kind:MODEL logical_model_id:id capabilities:id[] route_refs:id[] data_class:short quota_policy_ref:id','首期范围、按类型验收后开放：受管模型逻辑ID、各环境路由引用及计量策略，不接收API Key。')
model('AgentDetails','kind:AGENT entry_ref:id protocol:short io_schema_ref:Ref dependency_refs:Ref[] permission_bound_ref:id budget_policy_ref:id','首期范围、按类型验收后开放：受管入口、输入输出约束和依赖/权限/预算上界。')
model('KnowledgeDetails','kind:KNOWLEDGE_BASE source_ref:id dataset_ref:id environment_ref:id data_scope_ref:id data_class:short policy_ref:id','首期范围、按类型验收后开放：源数据集、环境、文档范围/等级与策略，不保存原文。')
SCHEMAS['ResourceDetails']={'oneOf':[{'$ref':'#/components/schemas/'+n} for n in ('MCPDetails','SkillDetails','PluginDetails','CodeDetails','ServiceDetails','WorkflowDetails','ModelDetails','AgentDetails','KnowledgeDetails')],'description':'按kind选择唯一分支，须与资源登记kind一致。'}
model('ResourceManifest','origin_ref:id content_ref:Ref description:text relations:Relation[] details:ResourceDetails','最小治理引用，不复制原生配置。details按资源kind选择分支，来源和内容摘要经资源域验证；厂商原生Schema适配仍待联调。')
model('Version','id:id resource_id:id state:DRAFT|SEALED digest:digest manifest:ResourceManifest registration_approval_id:id~','资源版本仅DRAFT/SEALED；registration_approval_id是策略需要时的独立审批引用，不复制审批状态。')
model('Connection','id:id environment_ref:id provider:short endpoint:url purpose:short enabled:bool','已纳管连接元数据，不含密钥及可用的管理凭据。')
model('Check','status:AVAILABLE|UNAVAILABLE checked_at:time code:uint','实际连通性检查；不可用用登记码，不探测任意URL。')
model('Binding','id:id resource_id:id environment_ref:id lane_key:id generation:uint active_version_id:id~ blocked:bool block_id:id~','发布域权威生效版本指针及持久阻断。')
model('Target','target_ref:id connection_id:id required:bool','真实纳管目标；required决定激活时必须读回。')
model('BindingConfig','targets:Target[] pipeline_ref?:id test_pipeline_ref?:id rollback_pipeline_ref?:id entry_ref?:id','目标仅使用非 CI 的环境目标及入口。pipeline_ref、test_pipeline_ref、rollback_pipeline_ref 仅保留旧报文形状，目标不得写入或执行。')
model('BindingVersion','id:id binding_id:id state:DRAFT|SEALED digest:digest config:BindingConfig','绑定版本独立于生效版本指针；未确认候选不能封存。')
model('Pipeline','id:id name:short available:bool ambiguous:bool','已弃用的历史候选报文，仅兼容旧消费者；不代表目标提供 CI 查询。')
model('Evidence','kind:COMMIT|REVIEW|TEST|ACCEPTANCE|ARTIFACT|DEPLOYMENT|INDEX ref:id digest:digest','权威来源证据引用，执行前独立读回；UI或模型自报不算证据。')
model('PlanInput','action:PUBLISH|ROLLBACK|DISABLE|ENABLE resource_version_id:id binding_version_id:id artifact_ref?:Ref evidence_refs:Evidence[] block_id?:id reason:text','发布输入；软件部署必须含不可变制品及当前评审、测试、验收证据；ENABLE必带当前block_id。')
model('Plan','input:PlanInput input_digest:digest expected_generation:uint resource_digest:digest binding_digest:digest binding_id:id environment_ref:id lane_key:id targets:Target[] expires_at:time','只读实时预览；input_digest覆盖确切输入、版本及摘要、目标、证据、环境泳道及代次；preview_digest绑定原预览、调用者范围及绝对截止。发布域共享短TTL权威记录可按preview_digest取回原预览，不形成待发布计划，也不在BFF留业务记录。')
model('PlanSubmission','input:PlanInput input_digest:digest expected_generation:uint','首次提交按preview_digest找回发布域原预览及原截止，核对摘要、代次和当前门禁后封存候选。已受理同键同参当前验权后优先恢复原回执。')
# Schema 只保证恢复输入带阻断坐标；确认它仍是当前阻断由发布域负责。
SCHEMAS['PlanInput']['allOf'] = [{
    'if': {'properties': {'action': {'const': 'ENABLE'}}},
    'then': {'required': ['block_id']},
}]
model('Publication','approval_id:id action:PUBLISH|ROLLBACK|DISABLE|ENABLE resource_version_id:id binding_version_id:id input_digest:digest expected_generation:uint','消费确切审批输入；不得只传审批ID或省略代次。')
model('PublicationAccepted','operation_id:id status:QUEUED','发布执行专用202：审批消费已确认且持久入队；原受理回执为QUEUED，当前状态另查询操作。')
model('TargetReceipt','target_ref:id required:bool status:PENDING|APPLIED|VERIFIED|NOT_APPLIED|UNKNOWN|FAILED apply_evidence_ref:id~ readback_evidence_ref:id~ observed_at:time~','apply_evidence_ref为应用回执；readback_evidence_ref为独立目标读回证据，observed_at为读回时点。缺失保持null，不用应用回执填充读回引用；必要目标必须全部VERIFIED且有独立读回证据才可激活。')
model('Operation','id:id binding_id:id action:PUBLISH|ROLLBACK|DISABLE|ENABLE resource_id:id resource_version_id:id resource_digest:digest binding_version_id:id binding_digest:digest status:AUTHORIZING|QUEUED|APPLYING|VERIFYING|RECONCILING|SUCCEEDED|FAILED expected_generation:uint verified_generation:uint~ approval_id:id consumption_ref:id~ input_digest:digest receipts:TargetReceipt[] failure_code:uint~','发布域持久操作；动作、资源与绑定版本及摘要为受理时锁定的权威事实，不从当前生效版本指针推断。AUTHORIZING/RECONCILING不是成功，证据逐目标返回；确认消费后才可QUEUED，核验生效版本指针后才有verified_generation。')
SCHEMAS['Operation']['allOf']=[
    {'if':{'properties':{'status':{'enum':['QUEUED','APPLYING','VERIFYING','SUCCEEDED']}}},
     'then':{'properties':{'consumption_ref':type_schema('id')}}},
    {'if':{'properties':{'status':{'const':'SUCCEEDED'}}},
     'then':{'properties':{'verified_generation':type_schema('uint'),'failure_code':{'type':'null'},'receipts':{'minItems':1,'items':{
         'if':{'properties':{'required':{'const':True}}},
         'then':{'properties':{'status':{'const':'VERIFIED'},'readback_evidence_ref':type_schema('id')}}}}}}},
]
model('Role','id:id name:short actions:id[]','权限域角色动作清单，不能靠固定前端角色判权。')
model('Scope','resource_id?:id project_ref?:id environment_ref?:id data_scope_ref?:id','范围约束；缺省不得推导为通配，由权限策略拒绝或按明示范围核验。')
model('PublicationApprovalInputs','kind:PUBLICATION approval_id:id object_id:id object_version:id input_digest:digest scope:Scope resource_id:id plan:Plan','审批锁定的原发布输入，不读取当前候选替代；plan内含理由、版本及摘要、代次、目标、环境泳道、证据和原预览截止；scope由权威授权确认，input_digest须与Approval及plan一致。')
model('ResourceAccessApprovalInputs','kind:RESOURCE_ACCESS approval_id:id object_id:id object_version:id input_digest:digest scope:Scope subject_ref:id subject_kind?:EMPLOYEE|ORGANIZATION resource_id:id resource_version_id:id~ grant_action:id tool_key:id~ expires_at:time reason:text','授权申请的确切锁定输入，与Approval及当前审批ETag绑定；resource_version_id、tool_key仅在原申请不限定时为null，不能把null推导为通配；expires_at为申请授权截止，不是审批截止。')
# 审批读回与定义域提交使用同一不透明引用，不能复用员工标识的长度和字符集。
SCHEMAS['WorkflowReleaseTargetRef'] = {
    'type': 'string', 'minLength': 1, 'maxLength': 128, 'pattern': '^[A-Za-z0-9_.:-]+$',
}
SCHEMAS['PublicationApprovalInputs']['properties']['release_target_ref'] = {
    **type_schema('WorkflowReleaseTargetRef'),
    'description': '仅对确切的工作流 PUBLISH 计划，审批已通过、未失效、未消费且当前调用者具备目标发布权时， '
                   '原样返回发布域签发的非空引用；其余情况省略，不返回 null。引用不是发布授权。',
}
# 仅 PUBLISH 可带引用；是否为工作流及当前发布权仍由权威域核实。
SCHEMAS['PublicationApprovalInputs']['allOf'] = [{
    'if': {'required': ['release_target_ref']},
    'then': {'properties': {'plan': {'properties': {'input': {'properties': {'action': {'const': 'PUBLISH'}}}}}}},
}]
# 待联签的移交快照保留原治理修订，不从当前资源详情重建。
model('ResourceTransferApprovalInputs',
      'kind:RESOURCE_TRANSFER approval_id:id object_id:id object_version:id input_digest:digest scope:Scope '
      'resource_id:id governance_revision:id old_owner_ref:id new_owner_ref:id reason:text',
      '待联签。原资源移交快照；object_id 等于 resource_id，object_version 等于 governance_revision。'
      '新旧负责人及理由取原申请，缺失或不一致不得办理。')
SCHEMAS['ResourceTransferApprovalInputs']['properties']['kind'] = {'type': 'string', 'const': 'RESOURCE_TRANSFER'}
# B2 的原稿是审批锁定的受控文本，不是通用文件传输或当前草稿。
model('WorkflowReviewInputs',
      'kind:WORKFLOW_REVIEW approval_id:id object_id:id object_version:id input_digest:digest scope:Scope '
      'resource_id:id material_refs:Ref[] review_text:text submission_digest:digest policy_version_ref:id',
      '待联签。object_id 为流程实例，object_version 为送审材料版本；原稿、引用、资源、范围、策略和摘要均取原审批。')
review = SCHEMAS['WorkflowReviewInputs']['properties']
review['kind'] = {'type': 'string', 'const': 'WORKFLOW_REVIEW'}
review['material_refs']['minItems'] = 1
model('ReviewTarget', 'workflow_instance_id:id material_version_id:id',
      '待联签。仅B2审批待办，与待办的对象及版本逐项相等；审批ID不得为空。')
SCHEMAS['Todo']['properties']['review_target'] = type_schema('ReviewTarget')
SCHEMAS['Todo']['allOf'] = [{
    'if': {'required': ['review_target']},
    'then': {'properties': {'kind': {'const': 'APPROVAL'}, 'approval_id': type_schema('id')}},
}]
model('TemplateLaunch', 'project_required:bool service_input_key:id~ dependencies:Ref[] '
      'approval_summary:text budget:Budget~ deadline:time~',
      '待联签。仅31返回；主责服务键对应inputs，预算和期限仅不适用时为null。')
SCHEMAS['ApprovalInputs'] = {
    'oneOf': [type_schema(n) for n in ('PublicationApprovalInputs', 'ResourceAccessApprovalInputs',
                                      'ResourceTransferApprovalInputs', 'WorkflowReviewInputs')],
    'description': '独立只读的审批输入投影，按可信对象及动作分支。只在获准审阅完整锁定输入时返回；'
                   '无权字段不得以伪造值替代；不得包含凭据、密钥、内部URL或可执行令牌。原Approval模型不变。',
}
model('Grant','id:id subject_ref:id subject_kind?:EMPLOYEE|ORGANIZATION resource_id:id resource_version_id:id~ action:id tool_key:id~ scope:Scope approval_id:id expires_at:time status:ACTIVE|REVOKED|EXPIRED','实际授权由权限域拥有。新记录返回明确主体类型；不带类型的历史记录不得推定为组织授权。版本及工具限制不能扩大。')
model('RoleBinding','id:id role_id:id subject_ref:id subject_kind?:EMPLOYEE|ORGANIZATION scope:Scope expires_at:time status:ACTIVE|REVOKED|EXPIRED','角色绑定及有效期，权限域在线复核。组织绑定存组织引用，执行时验证当前成员关系，不展开成个人绑定。新记录返回明确主体类型。')
model('Quota','id:id scope:Scope subject_ref:id unit:short period_start:time period_end:time limit:decimal','计量域权威绝对额度配置。')
model('Balance','account_id:id unit:short limit:decimal settled:decimal reserved:decimal remaining:decimal as_of:time','周期余额权威计算；未知预占仍占额。')
model('Usage','invocation_id:id employee_id:id~ execution_subject_ref:id task_id:id~ project_ref:id~ resource_id:id model_ref:id~ channel:HARNESS|DIFY|WORKER|GATEWAY|WORKFLOW environment_ref:id unit:short reserved:decimal settled:decimal~ state:RESERVED|SETTLED|RELEASED|UNKNOWN occurred_at:time','真实物理调用记录；员工归因与执行主体分别记录；仅按授权展示本人/组织范围。reserved为当前占额；RESERVED/UNKNOWN的settled固定null，SETTLED为已验证最终用量且reserved为0，RELEASED为证实零用量且两者为0。UNKNOWN不自动释放、不因过期变为零；WORKFLOW为大树工作流执行归因，DIFY历史原义不变；不得根据当前执行器猜测历史渠道。')
TYPES['tokenUnits'] = {'type':'string','pattern':'^(0|[1-9][0-9]*)$','example':'5'}
TYPES['currency'] = {'type':'string','pattern':'^[A-Z]{3}$','example':'CNY'}
model('UsageTokens','input_tokens:tokenUnits~ output_tokens:tokenUnits~ total_tokens:tokenUnits~ cached_input_tokens:tokenUnits~ reasoning_tokens:tokenUnits~','已确认计量分项；未确认保留空值，缓存和推理不重复加总。')
model('UsageCost','currency:currency confirmed_amount:decimal~ estimated_amount:decimal~','使用原币种；确认与估算分列。')
model('UsageMetrics','invocation_count:uint physical_call_count:uint unknown_count:uint tokens:UsageTokens~ token_unknown_count:uint costs:UsageCost[] cost_unknown_count:uint','计量域在完整授权范围内计算；控制面不重新聚合。')
model('EmployeeUsage','employee_id:id display_name:short~ metrics:UsageMetrics','按稳定员工 ID 归因，历史缺失显示名为空。')
model('EmployeeUsageList','items:EmployeeUsage[] next_cursor:cursor~ as_of:time','员工 ID 升序，游标由计量权威签发，控制面不解释。')
model('InvocationMeasurement','resource_version_id:id~ provider_ref:id~ price_version:id~ org_ref:id~ session_id:id~ workflow_run_id:id~ node_id:id~ receipt_ref:id~ ledger_ref:id~ latency_ms:uint~ result_status:SUCCESS|FAILED|CANCELED|UNKNOWN token_state:CONFIRMED|PARTIAL|UNKNOWN|NOT_APPLICABLE tokens:UsageTokens~ cost_state:CONFIRMED|ESTIMATED|UNKNOWN|NOT_APPLICABLE costs:UsageCost[]','使用验真的历史证据；缺失或不可见保持空，额度不代表货币。')
model('UsageDetail','invocation_id:id employee_id:id~ execution_subject_ref:id task_id:id~ project_ref:id~ resource_id:id model_ref:id~ channel:HARNESS|DIFY|WORKER|GATEWAY|WORKFLOW~ environment_ref:id unit:short~ reserved:decimal~ settled:decimal~ state:RESERVED|SETTLED|RELEASED|UNKNOWN occurred_at:time measurement:InvocationMeasurement','独立报表上游读取，历史模型、渠道或额度证据不足时返回空值。')
model('UsageSummary','unit:short settled:decimal reserved:decimal unknown_count:uint as_of:time','同一单位及授权范围内按物理调用去重聚合；settled仅为已确认结算量，reserved包含未知占额，unknown_count为未确定最终用量的调用数；未知不计作零，不跨单位求和。')
model('Audit','id:id trace_id:id action:id object_id:id actor_ref:id occurred_at:time outcome:INTENT|OBSERVED|SUCCEEDED|FAILED|UNKNOWN','独立审计权威的最小事件事实，id为审计事件标识，trace_id为业务审计链标识而非技术Trace ID。INTENT仅为意图，OBSERVED为已观察事实，UNKNOWN为待核对，不证明成功；详情须在源域独立验权。')
model('ChatBinding','id:id project_id:id conversation_ref:id provider:short','统一办公适配层确认的稳定群引用。')
model('Decision','id:id project_id:id evidence_ref:Ref summary:text','经人工确认的项目决议，引用源证据。')
model('Notification','id:id task_id:id status:PENDING|DELIVERED|RECONCILING|FAILED receipt_ref:id~','消息派发回执不决定任务状态。')
model('Citation','id:id document:Ref title:short excerpt:text source_ref:id fragment_ref:id position:short updated_at:time','文档级许可引用；每次读取重新验证版本及权限，原文访问沿源系统限制。')
# Knowledge access owns an independent contract; these are consumer projections.
TYPES['knowledge_ids'] = {'type':'array','items':type_schema('id'),'minItems':1,'maxItems':16,'uniqueItems':True}
TYPES['knowledge_query'] = {**type_schema('text'),'maxLength':2000}
TYPES['knowledge_limit'] = {'type':'integer','minimum':1,'maximum':50,'default':10,'example':10}
TYPES['knowledge_citations'] = {'type':'array','items':type_schema('Citation'),'maxItems':50}
TYPES['knowledge_cursor'] = {'type':'null'}
model('CitationList','items:knowledge_citations next_cursor:knowledge_cursor','有限Top-K结果；无分页，next_cursor固定null，空结果items为空数组。')
model('Traceability','requirement_id:id spec:Ref evidence:Evidence[] task_ids:id[] approval_ids:id[]','受权实时关联规格、评审、代码、测试与发布证据，证据不复制。')
model('ReviewContext','resource_id:id evidence:Evidence[] required_checks:id[] as_of:time','只读 Git 的评审规则、实际提交及 Git 已展示的检查引用；不访问 CI。')
model('InteractiveRuntimeContext','kind:INTERACTIVE session_id:id','受管原生交互会话；会话必须由可信设备和身份服务核验，不允许作为正式任务调用或转用任务预算。')
model('TaskRuntimeContext','kind:TASK task_id:id attempt_id:id claim_id:id epoch:uint','仅桌面LOCAL当前有效领取；必须与任务中心当前任务、尝试、租约、设备及纪元一致。epoch至少1。')
SCHEMAS['TaskRuntimeContext']['properties']['epoch']['minimum']=1
SCHEMAS['RuntimeContext']={'oneOf':[type_schema('InteractiveRuntimeContext'),type_schema('TaskRuntimeContext')],'description':'互斥上下文；TASK必须绑定真实任务及当前尝试、领取纪元；禁止省略字段伪装成交互会话。'}
model('ModelRuntimeTarget','kind:MODEL_GATEWAY runtime_config_ref:RuntimeConfigRef','只请求一个确切逻辑模型的锁版配置；权限域解析获准模型和实际受众，禁止请求任意上游。')
model('McpRuntimeTarget','kind:MCP_GATEWAY runtime_config_ref:RuntimeConfigRef resource_ids:id[]','必须引用本轮或当前尝试的已解析配置；resource_ids只能收窄其中已锁定的MCP资源，确切版本及工具从配置和当前权限交集得出。')
SCHEMAS['McpRuntimeTarget']['properties']['resource_ids'].update(minItems=1,uniqueItems=True)
SCHEMAS['RuntimeTarget']={'oneOf':[type_schema('ModelRuntimeTarget'),type_schema('McpRuntimeTarget')],'description':'单一目标网关类型，各自独立受众凭据；不能把MCP委托用于模型或反向使用。'}
model('Delegation','delegation_ref:id execution_subject:HARNESS audience:id environment_ref:id context:RuntimeContext target:RuntimeTarget model_refs:Ref[] expires_at:time policy_revision:id','身份域受众限定委托引用，不是Bearer令牌；audience为身份域按可信环境及目标解析的实际网关受众。模型委托model_refs仅一个逻辑模型的确切资源版本（与配置一致），MCP为空；实际允许动作、工具/项目/数据范围由权威记录绑定。expires_at为原委托绝对截止；只通过原生安全通道兑换，不将凭据交给React。')

SCHEMAS['Delegation']['properties']['model_refs']['maxItems']=1
SCHEMAS['Delegation'].update(
    **{'if':{'properties':{'target':{'properties':{'kind':{'const':'MODEL_GATEWAY'}}}},'required':['target']},
       'then':{'properties':{'model_refs':{'minItems':1}}},
       'else':{'properties':{'model_refs':{'maxItems':0}}}})
SCHEMAS['Task'].update(allOf=[
    {'if':{'properties':{'runtime_profile':{'const':'MODEL'}}},
     'then':{'properties':{'runtime_config_ref':type_schema('RuntimeConfigRef')}},
     'else':{'properties':{'runtime_config_ref':{'type':'null'}}}},
    {'if':{'properties':{'kind':{'enum':['OPEN_TASK','REQUIREMENT']}}},
     'then':{'properties':{'runtime_profile':{'const':'MODEL'}}}},
    {'if':{'properties':{'kind':{'const':'WORKFLOW'}}},
     'then':{'properties':{'runtime_profile':{'enum':['TEMPLATE_NODES','NO_MODEL']}}}},
    {'if':{'properties':{'kind':{'const':'DEVELOPMENT'}}},
     'then':{'properties':{'runtime_profile':{'enum':['MODEL','NO_MODEL']}}}},
])


# Target domain service routing after the composite Governance retirement.
# These are contract destinations, not evidence of deployed adapters.
DOMAIN_SERVICE_ROUTES = {
    'getArtifact': ('dashu-artifact', 'GET /artifacts/{artifact_id}'),
    'issueArtifactTicket': ('dashu-artifact', 'POST /artifacts/{artifact_id}/access-tickets'),
    'listProjects': ('dashu-project', 'GET /projects'),
    'getProject': ('dashu-project', 'GET /projects/{project_id}'),
    'listProjectTasks': ('dashu-task', 'GET /projects/{project_id}/tasks'),
    'listProjectServices': ('dashu-project', 'GET /projects/{project_id}/services'),
    'requestRequirementReview': ('dashu-task', 'POST /requirements/{requirement_id}/reviews'),
    'getTraceability': ('dashu-project', 'GET /requirements/{requirement_id}/traceability'),
    'startIndexRun': ('dashu-task', 'POST /repositories/{repository_id}/index-runs'),
    'startDevTask': ('dashu-task', 'POST /dev-tasks'),
    'listApprovals': ('dashu-approval', 'GET /approvals'),
    'getApproval': ('dashu-approval', 'GET /approvals/{approval_id}'),
    'getApprovalInputs': ('dashu-approval', 'GET /approvals/{approval_id}/inputs'),
    'decideApproval': ('dashu-approval', 'POST /approvals/{approval_id}/decisions'),
    'withdrawApproval': ('dashu-approval', 'POST /approvals/{approval_id}/withdrawals'),
    'listRoles': ('dashu-authz', 'GET /roles'),
    'createRole': ('dashu-authz', 'POST /roles'),
    'getRole': ('dashu-authz', 'GET /roles/{role_id}'),
    'editRole': ('dashu-authz', 'PATCH /roles/{role_id}'),
    'listRoleBindings': ('dashu-authz', 'GET /role-bindings'),
    'createRoleBinding': ('dashu-authz', 'POST /role-bindings'),
    'getRoleBinding': ('dashu-authz', 'GET /role-bindings/{role_binding_id}'),
    'revokeRoleBinding': ('dashu-authz', 'POST /role-bindings/{role_binding_id}/revocations'),
    'requestAccess': ('dashu-authz', 'POST /access-requests'),
    'listGrants': ('dashu-authz', 'GET /grants'),
    'fulfillAccess': ('dashu-authz', 'POST /access-requests/{approval_id}/fulfillments'),
    'revokeGrant': ('dashu-authz', 'POST /grants/{grant_id}/revocations'),
    'listAudit': ('dashu-audit', 'GET /audit-events'),
    'getAuditTrace': ('dashu-audit', 'GET /audit-traces/{trace_id}'),
    'listChats': ('dashu-integration/office', 'GET /projects/{project_id}/chat-bindings'),
    'bindChat': ('dashu-integration/office', 'POST /projects/{project_id}/chat-bindings'),
    'getChatBinding': ('dashu-integration/office', 'GET /projects/{project_id}/chat-bindings/{chat_binding_id}'),
    'recordDecision': ('dashu-project', 'POST /projects/{project_id}/decisions'),
    'getDecision': ('dashu-project', 'GET /projects/{project_id}/decisions/{decision_id}'),
    'notifyTask': ('dashu-integration/notification', 'POST /tasks/{task_id}/notifications'),
    'getNotification': ('dashu-integration/notification', 'GET /tasks/{task_id}/notifications/{notification_id}'),
    'createDefinition': ('dashu-workflow-definition', 'POST /workflow-definitions'),
    'listWorkflowDefinitions': ('dashu-workflow-definition', 'GET /workflow-definitions'),
    'getWorkflowDefinition': ('dashu-workflow-definition', 'GET /workflow-definitions/{workflow_id}'),
    'getWorkflowDraft': ('dashu-workflow-definition', 'GET /workflow-definitions/{workflow_id}/draft'),
    'replaceWorkflowDraft': ('dashu-workflow-definition', 'PUT /workflow-definitions/{workflow_id}/draft'),
    'validateWorkflowDraft': ('dashu-workflow-definition', 'POST /workflow-definitions/{workflow_id}/validations'),
    'createWorkflowVersion': ('dashu-workflow-definition', 'POST /workflow-definitions/{workflow_id}/versions'),
    'listWorkflowVersions': ('dashu-workflow-definition', 'GET /workflow-definitions/{workflow_id}/versions'),
    'getWorkflowVersion': ('dashu-workflow-definition', 'GET /workflow-definitions/{workflow_id}/versions/{version_id}'),
    'submitWorkflowPublication': ('dashu-workflow-definition', 'POST /workflow-definitions/{workflow_id}/versions/{version_id}/publications'),
    'getWorkflowDefinitionOperation': ('dashu-workflow-definition', 'GET /workflow-definition-operations/{operation_id}'),
    'listResources': ('dashu-resource', 'GET /resources'),
    'createResource': ('dashu-resource', 'POST /resources'),
    'getResource': ('dashu-resource', 'GET /resources/{resource_id}'),
    'editResource': ('dashu-resource', 'PATCH /resources/{resource_id}'),
    'transferResource': ('dashu-resource', 'POST /resources/{resource_id}/transfers'),
    'fulfillTransfer': ('dashu-resource', 'POST /resources/{resource_id}/transfer-fulfillments'),
    'listResourceVersions': ('dashu-resource', 'GET /resources/{resource_id}/versions'),
    'createResourceVersion': ('dashu-resource', 'POST /resources/{resource_id}/versions'),
    'getResourceVersion': ('dashu-resource', 'GET /resources/{resource_id}/versions/{version_id}'),
    'editResourceVersion': ('dashu-resource', 'PATCH /resources/{resource_id}/versions/{version_id}'),
    'submitResourceVersion': ('dashu-resource', 'POST /resources/{resource_id}/versions/{version_id}/seal'),
    'listRelations': ('dashu-resource', 'GET /resources/{resource_id}/relations'),
    'listBindings': ('dashu-delivery', 'GET /delivery-bindings'),
    'createBinding': ('dashu-delivery', 'POST /delivery-bindings'),
    'getBinding': ('dashu-delivery', 'GET /delivery-bindings/{binding_id}'),
    'listBindingVersions': ('dashu-delivery', 'GET /delivery-bindings/{binding_id}/versions'),
    'createBindingVersion': ('dashu-delivery', 'POST /delivery-bindings/{binding_id}/versions'),
    'getBindingVersion': ('dashu-delivery', 'GET /delivery-bindings/{binding_id}/versions/{binding_version_id}'),
    'editBindingVersion': ('dashu-delivery', 'PATCH /delivery-bindings/{binding_id}/versions/{binding_version_id}'),
    'previewPlan': ('dashu-delivery', 'POST /delivery-bindings/{binding_id}/plans/preview'),
    'submitPlan': ('dashu-delivery', 'POST /delivery-bindings/{binding_id}/submissions'),
    'startPublication': ('dashu-delivery', 'POST /delivery-bindings/{binding_id}/operations'),
    'listOperations': ('dashu-delivery', 'GET /operations'),
    'getOperation': ('dashu-delivery', 'GET /operations/{operation_id}'),
    'reconcileOperation': ('dashu-delivery', 'POST /operations/{operation_id}/reconciliations'),
    'blockBinding': ('dashu-delivery', 'POST /delivery-bindings/{binding_id}/blocks'),
    'listQuotaAccounts': ('dashu-metering', 'GET /quota-accounts'),
    'getQuotaBalance': ('dashu-metering', 'GET /quota-accounts/{account_id}/balance'),
    'requestQuotaChange': ('dashu-metering', 'POST /quota-change-requests'),
    'fulfillQuotaChange': ('dashu-metering', 'POST /quota-change-requests/{approval_id}/fulfillments'),
    'getUsageSummary': ('dashu-metering', 'GET /usage/summary'),
    'listUsage': ('dashu-metering', 'GET /usage/invocations'),
    'getUsage': ('dashu-metering', 'GET /usage/invocations/{invocation_id}'),
    'listTasks': ('dashu-task', 'GET /tasks'),
    'previewTask': ('dashu-task', 'POST /task-drafts/preview'),
    'startTask': ('dashu-task', 'POST /tasks'),
    'getTask': ('dashu-task', 'GET /tasks/{task_id}'),
    'getTaskOperation': ('dashu-task', 'GET /task-operations/{operation_id}'),
    'listTaskEvents': ('dashu-task', 'GET /tasks/{task_id}/events'),
    'cancelTask': ('dashu-task', 'POST /tasks/{task_id}/cancellations'),
    'continueTask': ('dashu-task', 'POST /tasks/{task_id}/continuations'),
    'claimTask': ('dashu-task', 'POST /tasks/{task_id}/claims'),
    'getClaim': ('dashu-task', 'GET /tasks/{task_id}/claims/{claim_id}'),
    'renewClaim': ('dashu-task', 'POST /tasks/{task_id}/claims/{claim_id}/renewals'),
    'recordClaimEvent': ('dashu-task', 'POST /tasks/{task_id}/claims/{claim_id}/events'),
    'completeClaim': ('dashu-task', 'POST /tasks/{task_id}/claims/{claim_id}/results'),
    'listTaskArtifacts': ('dashu-artifact', 'GET /tasks/{task_id}/artifacts'),
    'listTemplates': ('dashu-task', 'GET /workflow-templates'),
    'getTemplateVersion': ('dashu-task', 'GET /workflow-templates/{template_id}/versions/{version_id}'),
    'recommendTemplates': ('dashu-task', 'POST /workflow-templates/recommendations'),
    'listFlows': ('dashu-task', 'GET /workflow-instances'),
    'startFlow': ('dashu-task', 'POST /workflow-instances'),
    'getFlow': ('dashu-task', 'GET /workflow-instances/{workflow_instance_id}'),
    'confirmMaterials': ('dashu-task', 'POST /workflow-instances/{workflow_instance_id}/material-confirmations'),
    'resubmitFlow': ('dashu-task', 'POST /workflow-instances/{workflow_instance_id}/resubmissions'),
    'reconcileDispatch': ('dashu-task', 'POST /workflow-instances/{workflow_instance_id}/dispatch-reconciliations'),
    'listTodos': ('dashu-task', 'GET /todos'),
    'getTodo': ('dashu-task', 'GET /todos/{todo_id}'),
    'getTodoCount': ('dashu-task', 'GET /todos/count'),
    'listConnections': ('dashu-integration', 'GET /connections'),
    'createConnection': ('dashu-integration', 'POST /connections'),
    'getConnection': ('dashu-integration', 'GET /connections/{connection_id}'),
    'editConnection': ('dashu-integration', 'PATCH /connections/{connection_id}'),
    'checkConnection': ('dashu-integration', 'POST /connections/{connection_id}/checks'),
    'getReviewContext': ('dashu-integration', 'GET /resources/{resource_id}/review-context'),
    'retrieveKnowledge': ('dashu-knowledge', 'POST /knowledge/retrievals'),
    'readCitation': ('dashu-knowledge', 'GET /knowledge/citations/{citation_id}'),
    'listEmployeeUsage': ('dashu-metering', 'GET /usage/employees'),
}

# Domain ownership remains stable even when several domains share a process.
# enterprise:* entries denote required reuse assessment, not deployed addresses.
DOMAIN_DEPLOYMENT_UNITS = {
    'dashu-control-plane': 'dashu-control-plane',
    'dashu-identity': 'dashu-identity',
    'dashu-task': 'dashu-task',
    'dashu-scheduler': 'dashu-task',
    'dashu-resource': 'dashu-resource',
    'dashu-delivery': 'dashu-resource',
    'dashu-evaluation': 'dashu-resource',
    'dashu-workflow-definition': 'dashu-workflow-definition',
    'dashu-workflow-engine': 'dashu-workflow-engine',
    'dashu-harness-worker': 'dashu-harness-worker',
    'dashu-metering': 'dashu-metering',
    'dashu-integration': 'dashu-integration',
    'dashu-integration/office': 'dashu-integration',
    'dashu-integration/notification': 'dashu-integration',
    'dashu-knowledge': 'dashu-knowledge',
    'dashu-context': 'dashu-knowledge',
    'dashu-project': 'dashu-rd',
    'dashu-code-index': 'dashu-rd',
    'dashu-artifact': 'dashu-artifact',
    'dashu-authz': 'enterprise:authz',
    'dashu-approval': 'enterprise:approval',
    'dashu-audit': 'enterprise:audit',
    'model-gateway-adapter': 'higress',
}

OPS=[]
def op(group, name, method, path, owner, action, out, *, body=None, query='', status=200, loc=None, write=False, match=False, etag=False, public=False, note='', extra=(), pages='', seq='', gap=False):
    OPS.append(dict(group=group,name=name,method=method,path=path,owner=owner,action=action,out=out,body=body,query=query,status=status,loc=loc,write=write,match=match,etag=etag,public=public,note=note,extra=extra,pages=pages,seq=seq,gap=gap))

def listing(group,name,path,owner,action,item,query='',**kw):
    op(group,name,'GET',path,owner,action,item+'List',query=(query+' cursor?:cursor limit?:limit').strip(),**kw)

# 1. identity and overview
op('身份与环境','getEnvironment','GET','/environment','集成域','environment.read','Environment',public=True,pages='01,24,25',seq='05,08',note='登录前只读；客户端使用受管信任根校验TLS、issuer、audience与环境，不信任响应自报。')
op('身份与环境','getMe','GET','/me','身份/权限域','identity.me','Actor',pages='01,02,03,25',seq='08',note='SSO授权码+PKCE由身份源完成，刷新/退出使用其原生协议；区分无效401001、确证过期401002、身份依赖503002。')
op('身份与环境','getOverview','GET','/admin/overview','资源/审批/发布域','admin.overview','Overview',pages='17',note='分片独立读取；全不可用返回503003，部分可用时仅对应计数有值。',gap=True)
op('身份与环境','delegateHarness','POST','/runtime-delegations','身份/权限域','runtime.delegate','Delegation',body='execution_subject:HARNESS context:RuntimeContext target:RuntimeTarget',write=True,pages='02,03',seq='01,06,08,09,10',note='验证受管原生会话及设备；TASK须核对当前有效LOCAL任务、attempt_id、claim_id、epoch和锁定配置，INTERACTIVE不得用于正式任务；映射身份域委托签发，不转发模型/MCP、不返回实际凭据。网关实际audience由身份域解析，拒绝调用者自报受众。签发及重放遵循§3.2委托生命周期。',gap=True)
# 2. tasks and artifacts
G='任务与成果'; O='任务中心'
listing(G,'listTasks','/tasks',O,'task.list','Task','project_ref?:id status?:QUEUED|RUNNING|WAITING_APPROVAL|WAITING_EXTERNAL|RECOVERING|CANCEL_REQUESTED|RECONCILING|SUCCEEDED|FAILED|CANCELLED kind?:OPEN_TASK|REQUIREMENT|WORKFLOW|DEVELOPMENT',pages='02,06,07,08',seq='01,10,11',gap=True)
op(G,'previewTask','POST','/task-drafts/preview',O,'task.preview','TaskPreview',body='input:TaskInput',pages='02,06',seq='01',note='只读解析与预算检查，不预占或建单。',gap=True)
op(G,'startTask','POST','/tasks',O,'task.create','TaskAccepted',body='submission:TaskSubmit',status=202,loc='/task-operations/{operation_id}',write=True,pages='02,06',seq='01,10,11',extra=(429001,429003,429004),note='重新计算预览摘要；重新校验材料、项目、预算、执行位置；无本机许可不自动后台。',gap=True)
op(G,'getTask','GET','/tasks/{tid}',O,'task.read','Task',pages='02,06,07,08',seq='01,10,11')
op(G,'getTaskOperation','GET','/task-operations/{opid}',O,'task.operation.read','TaskOperation',pages='02,07,08,11',seq='01,02,10,11',gap=True)
listing(G,'listTaskMaterials','/task-materials','知识/制品/任务源','material.list','Material','project_ref?:id q?:short',pages='02,10',gap=True)
listing(G,'listTaskEvents','/tasks/{tid}/events',O,'task.event.read','TaskEvent','after_sequence?:uint',pages='02,07,08,11',seq='01,02,10,11',extra=(409001,),note='after_sequence与cursor互斥，同时传返回400003。首次可从0或从任务snapshot_sequence开始；after_sequence为排他下界，翻页只传next_cursor。最后一页之后轮询用最后已应用序号；空页保留原下界。游标失效、断档或水位超前返回409001，先读任务快照，再从snapshot_sequence续读；这只恢复当前状态，不承诺补齐已过期历史。序号从1开始，事件重复按event_id去重。',gap=True)
op(G,'cancelTask','POST','/tasks/{tid}/cancellations',O,'task.cancel','Task',body='reason:text',write=True,pages='02,08',seq='01,10',note='同步记录取消请求，返回CANCEL_REQUESTED、需权威核对的RECONCILING或已确认终态；不把断链或无Harness领取当作工作流已停止。')
op(G,'continueTask','POST','/tasks/{tid}/continuations',O,'task.continue','TaskAccepted',body='artifact_refs:Ref[] submission:TaskSubmit',write=True,status=202,loc='/task-operations/{operation_id}',pages='02',seq='01',extra=(429003,429004),note='待联签提案：普通续改锁定父任务与原成果版本并重新授权，首次创建新根、首个尝试和新操作；路径为父任务，回执为新根。原历史不变，重试才沿用原根。')
op(G,'claimTask','POST','/tasks/{tid}/claims',O,'task.claim','Claim',body='attempt_id:id',write=True,status=201,loc='/tasks/{tid}/claims/{claim_id}',pages='02,03',seq='01',note='仅已批准LOCAL、本机受管会话；设备ID取可信身份；任务域原子发放唯一有效租约。未知按原键恢复，已知领取ID用15复核有效性。',gap=True)
op(G,'getClaim','GET','/tasks/{tid}/claims/{cid}',O,'task.claim.read','Claim',pages='02,03',seq='01',note='仅当前设备及可信本人会话可读；任务管理者通过任务详情查询状态，不返回其他设备委托。',gap=True)
op(G,'renewClaim','POST','/tasks/{tid}/claims/{cid}/renewals',O,'task.claim.renew','Claim',body='epoch:uint',write=True,pages='02,03',seq='01',note='服务端时间判定，旧纪元、失效租约或撤权拒绝。原键恢复后以15核对当前持有权。',gap=True)
op(G,'recordClaimEvent','POST','/tasks/{tid}/claims/{cid}/events',O,'task.claim.event','Task',body='event:ClaimEvent',write=True,pages='02,03',seq='01',note='当前领取先 STARTED（序号1，准备开始）后连续 PROGRESS，按纪元、序号及事件 ID 去重；断档、重复启动及旧纪元拒绝。任务流序号独立，与快照水位原子推进。原键查证，当前快照另读08。',gap=True)
op(G,'completeClaim','POST','/tasks/{tid}/claims/{cid}/results',O,'task.claim.complete','Task',body='epoch:uint outcome:SUCCEEDED|FAILED|CANCELLED artifact_refs:Ref[] failure_code?:uint',write=True,pages='02,03',seq='01',note='旧纪元不得新写；可信停止、计量及成果保护证据齐备才接纳终态。已持久处理但事实未决返回RECONCILING且无成果，处理未知不返回200。原键仅查原决定，C03待联签：现时获准且原回执全部可见才原样返回，不依赖旧租约；部分不可见整份拒绝，当前状态另读08。',gap=True)
listing(G,'listTaskArtifacts','/tasks/{tid}/artifacts','任务/制品域','artifact.list','Artifact',pages='02,08',seq='01,12',gap=True,note='仅返回任务中心已接纳且当前获准的确切版本。历史展示、续改和签票沿用原 id/version_id/digest，不以逻辑成果的 head 替换。')
op(G,'getArtifact','GET','/artifacts/{aid}','制品域','artifact.read','Artifact',pages='02,08,16',seq='01,12',gap=True,note='按逻辑成果 ID 返回当前获准的 head 版本。无获准 head 时不选取其他版本；本接口不能用于回读或替换任务已接纳的历史版本。')
op(G,'issueArtifactTicket','POST','/artifacts/{aid}/access-tickets','制品域','artifact.access','Ticket',body='version_id:id digest:digest action:READ|DOWNLOAD',write=True,pages='02,08,16',seq='01,12',note='签发及同键重放均重新校验当前身份、设备、文档级权限及确切版本/摘要。票据仍有效且仍获授权时，同键同参返回原票据及原expires_at，不延长；同键异参409002。已过期的同键同参在验权通过后返回409001，不返回旧URL或重新签发；客户端重新确认版本和权限后使用新键申请。客户端不得仅凭409001或message判断过期；只有原票据的权威expires_at已届满，或制品域明确确认该票据过期时，才可按新申请换键；否则保留原键核对。撤权403001（不可见404001），权限依赖不可用503002，均不得返回票据。实际读取及Range/续传请求由受管制品域逐次在线验权并检查票据时效与绑定；撤权或失效拒绝，不得使用可绕过验权的公开直链。文件传输及重签详见§3.4。不经过BFF转存。',gap=True)
# 3. projects and engineering
G='项目与研发'; O='项目/研发源'
listing(G,'listProjects','/projects',O,'project.list','Project','q?:short',pages='04,05,06',seq='11,13',gap=True)
op(G,'getProject','GET','/projects/{pid}',O,'project.read','Project',pages='05,06,09,12',seq='11,13',gap=True)
listing(G,'listProjectTasks','/projects/{pid}/tasks','任务中心','task.list','Task','status?:QUEUED|RUNNING|WAITING_APPROVAL|WAITING_EXTERNAL|RECOVERING|CANCEL_REQUESTED|RECONCILING|SUCCEEDED|FAILED|CANCELLED',pages='05,07,08',seq='11',gap=True)
listing(G,'listProjectServices','/projects/{pid}/services','项目/资源域','project.service.list','Resource',pages='05,09',seq='11',note='只从项目ACL及资源域当前发现/管理/消费权限投影SERVICE资源；与listResources相同的脱敏及可用性规则，不因项目成员身份授予服务访问。',gap=True)
op(G,'requestRequirementReview','POST','/requirements/{id}/reviews','任务/审批域','requirement.review','Approval',body='spec:Ref evidence:Evidence[] reason:text',status=201,loc='/approvals/{id}',write=True,pages='07',seq='11',note='绑定确切技术规格与影响清单；后续统一审批决议，禁止另设放行入口。',gap=True)
op(G,'getTraceability','GET','/requirements/{id}/traceability',O,'requirement.trace','Traceability',pages='07,08,09',seq='11',gap=True)
op(G,'startIndexRun','POST','/repositories/{id}/index-runs','索引/任务域','repository.index','TaskAccepted',body='commit_sha:short path:short reason:text',status=202,loc='/task-operations/{operation_id}',write=True,pages='09,21',seq='11',note='校验仓库路径和提交ACL；索引只读源代码，不复制Git事实。',gap=True)
op(G,'startDevTask','POST','/dev-tasks','任务中心','development.create','TaskAccepted',body='requirement_id:id spec:Ref approval_id:id repository_id:id base_commit:short paths:short[] execution_mode:LOCAL|BACKGROUND',status=202,loc='/task-operations/{operation_id}',write=True,pages='08',seq='11',note='复核规格审批消费、仓库与路径范围及Git基线；任何Agent不能触发预发/生产。',gap=True)
# 4. workflows
G='工作流与待办'; O='模板/任务中心'
listing(G,'listTemplates','/workflow-templates',O,'template.list','Template','project_ref?:id available?:bool q?:short',pages='10,22',seq='02',note='员工available=true仅已发布且可发起；管理列表仍需独立授权。')
op(G,'getTemplateVersion','GET','/workflow-templates/{id}/versions/{vid}',O,'template.read','TemplateVersion',pages='10,22',seq='02',gap=True)
op(G,'recommendTemplates','POST','/workflow-templates/recommendations',O,'template.recommend','TemplateList',body='intent:text project_ref?:id material_refs:Ref[]',pages='02,10',seq='02',note='只读推荐，最多100个候选；next_cursor固定null是非分页推荐结果，歧义/缺参需用户确认；只推荐当前主体有权发起的已发布模板。',gap=True)
listing(G,'listFlows','/workflow-instances',O,'workflow.list','Flow','project_ref?:id template_id?:id',pages='05,11',seq='02',gap=True)
op(G,'startFlow','POST','/workflow-instances',O,'workflow.create','Flow',body='input:FlowInput',status=201,loc='/workflow-instances/{id}',write=True,pages='10,11',seq='02',note='201只指实例已建；AI子流程/审批/派发未必执行；校验模板、Schema、材料、预算，并重新核对当前主体的流程发起权限。',extra=(429003,429004),gap=True)
op(G,'getFlow','GET','/workflow-instances/{id}',O,'workflow.read','Flow',etag=True,pages='11,13',seq='02',gap=True)
op(G,'confirmMaterials','POST','/workflow-instances/{id}/material-confirmations',O,'workflow.material.confirm','Flow',body='resource_id:id material_refs:Ref[] submission_digest:digest reason:text',write=True,match=True,pages='11,13',seq='02',note='确认确切AI送审材料、对应资源和范围；服务端核验资源属于该实例的送审范围，按资源域权威归属解析负责人并由审批服务验权。锁定资源、材料与策略版本后按同键建立一条申请，返回当前审批引用；任一有权负责人批准即通过。',gap=True)
op(G,'resubmitFlow','POST','/workflow-instances/{id}/resubmissions',O,'workflow.resubmit','Flow',body='returned_approval_id:id material_refs:Ref[] reason:text',write=True,match=True,pages='11',seq='02',note='退回后锁新材料版本，建立新审批，旧审批不得覆盖新决议。')
op(G,'reconcileDispatch','POST','/workflow-instances/{id}/dispatch-reconciliations',O,'workflow.dispatch.reconcile','Flow',body='operation_id:id reason:text',write=True,pages='11',seq='02',note='沿用同一派发ID，先源端读回；不可确认时保留待核对，禁止直接标成功。',gap=True)
listing(G,'listTodos','/todos','任务/审批域','todo.list','Todo','kind?:APPROVAL|TASK|MATERIAL_CONFIRMATION project_ref?:id',pages='02,13',seq='02,11',note='按当前办理资格查询，与计数、详情及办理复用同一规则；不按发起人与办理人是否同部门切分。',gap=True)
op(G,'getTodo','GET','/todos/{id}','任务/审批域','todo.read','Todo',pages='13',seq='02,11',gap=True)
op(G,'getTodoCount','GET','/todos/count','任务/审批域','todo.count','Count',query='kind?:APPROVAL|TASK|MATERIAL_CONFIRMATION project_ref?:id',pages='02,13',seq='02,11',note='按与列表一致的当前办理资格计数；依赖不可用不得回0。',gap=True)
model('Count','count:uint as_of:time','源查询计数及统计时点。')
# 5. resource governance
G='资源与集成'; O='资源域'
listing(G,'listResources','/resources',O,'resource.list','Resource','kind?:MCP|SKILL|PLUGIN|CODE|SERVICE|WORKFLOW|MODEL|AGENT|KNOWLEDGE_BASE status?:REGISTERED|ARCHIVED q?:short project_ref?:id environment_ref?:id lane_key?:id available?:bool access_state?:AVAILABLE|REQUESTABLE|BLOCKED|NOT_AUTHORIZED compatibility?:COMPATIBLE|ADAPTER_REQUIRED|INCOMPATIBLE|UNKNOWN runtime_ref?:id owner_ref?:id group_ref?:id origin_ref?:id',pages='14,15,17,18,21,22',seq='03,07,08,14',note='发现、管理、消费权限分离；available=true等价于access_state=AVAILABLE，仅当前已生效、未阻断、兼容且消费获准；false为其余可见项。环境取可信会话，泳道须唯一确定，否则不判AVAILABLE。owner/group/origin/status/runtime等管理筛选须有相应管理动作，禁止借筛选推断隐藏字段；游标绑定主体、范围、条件和水位，每页重新验权。授权或发布事实不可用返回503，不伪造空列表。',gap=True)
op(G,'createResource','POST','/resources',O,'resource.create','Resource',body='kind:MCP|SKILL|PLUGIN|CODE|SERVICE|WORKFLOW|MODEL|AGENT|KNOWLEDGE_BASE key:id name:short owner_ref:id group_ref?:id project_ref?:id risk_level:LOW|MEDIUM|HIGH initial_manifest:ResourceManifest',status=201,loc='/resources/{id}',write=True,pages='18,21,22',seq='03',note='唯一登记入口；首期纳管九类，按各类型已接通的适配能力开放；WORKER不作为独立资源登记。资源域验证归属与引用ACL、kind与清单分支、来源与摘要；按租户+kind+规范稳定key唯一，原子创建REGISTERED资源和唯一初始DRAFT版本；201不表示审批、授权或生效。原键原参验权后重放，异参409002；不同键碰撞409001，不自动合并或另建。')
op(G,'getResource','GET','/resources/{rid}',O,'resource.read','Resource',query='environment_ref?:id lane_key?:id',etag=True,pages='15,18,20,21',seq='03,07,14')
op(G,'editResource','PATCH','/resources/{rid}',O,'resource.edit','Resource',body='name?:short risk_level?:LOW|MEDIUM|HIGH',write=True,match=True,etag=True,pages='18,20',seq='14',note='仅可改授权元数据；归属通过移交命令，身份键和来源不可变；风险变化使旧批准重新核查。',gap=True)
op(G,'transferResource','POST','/resources/{rid}/transfers',O,'resource.transfer','Approval',body='new_owner_ref:id reason:text',write=True,match=True,status=201,loc='/approvals/{id}',pages='20',seq='14',note='审批锁原/新负责人和版本；不直接变更归属，旧批准和权限随生效变更重新校验。',gap=True)
op(G,'fulfillTransfer','POST','/resources/{rid}/transfer-fulfillments',O,'resource.transfer.fulfill','Resource',body='approval_id:id input_digest:digest',write=True,match=True,etag=True,pages='20',seq='14',note='资源域一次消费、审计后原子更新负责人；权限域处理版本失效。',gap=True)
listing(G,'listResourceVersions','/resources/{rid}/versions',O,'resource.version.list','Version','state?:DRAFT|SEALED',pages='18,21,22',seq='03',gap=True)
op(G,'createResourceVersion','POST','/resources/{rid}/versions',O,'resource.version.create','Version',body='base_version_id?:id manifest:ResourceManifest',write=True,status=201,loc='/resources/{rid}/versions/{id}',etag=True,pages='18,21,22',seq='03')
op(G,'getResourceVersion','GET','/resources/{rid}/versions/{vid}',O,'resource.version.read','Version',etag=True,pages='18,19,21,22',seq='03',gap=True)
op(G,'editResourceVersion','PATCH','/resources/{rid}/versions/{vid}',O,'resource.version.edit','Version',body='manifest:ResourceManifest',write=True,match=True,etag=True,pages='18,21,22',seq='03',note='仅DRAFT允许替换完整治理引用，原子验证关联；SEALED拒绝409001。',gap=True)
op(G,'submitResourceVersion','POST','/resources/{rid}/versions/{vid}/submissions',O,'resource.version.seal','Version',body='reason:text',write=True,match=True,etag=True,pages='18,22',seq='03',note='封存只改变 DRAFT→SEALED。200 只返回请求路径指定的同一资源及版本，且 state 必须为 SEALED；矛盾回执返回 502001。独立登记审核按策略由资源域提交审批，封存不等于批准或激活。')
listing(G,'listRelations','/resources/{rid}/relations',O,'resource.relation.read','RelationView','version_id?:id',pages='09,15,21',seq='11',note='双向关联按源ACL裁剪；version_id指本端版本，未传则分页查询所有有权版本；方向及本端和对端版本明确。无权对象不泄漏ID或计数。',gap=True)
op(G,'getReviewContext','GET','/resources/{rid}/review-context','Git 适配（企业集成）','resource.review.read','ReviewContext',query='commit_sha?:short',pages='09,21',seq='11',gap=True)
O='集成域'
listing(G,'listConnections','/connections',O,'connection.list','Connection','environment_ref?:id provider?:short',pages='17,18,21,24',seq='05',gap=True)
op(G,'createConnection','POST','/connections',O,'connection.create','Connection',body='environment_ref:id provider:short endpoint:url purpose:short credential_ref:id',status=201,loc='/connections/{id}',write=True,etag=True,pages='18,21',note='引用受管密钥系统已授权项；禁止API Key正文及任意URL，校验目标白名单。',gap=True)
op(G,'getConnection','GET','/connections/{cid}',O,'connection.read','Connection',etag=True,pages='18,21,24')
op(G,'editConnection','PATCH','/connections/{cid}',O,'connection.edit','Connection',body='purpose?:short enabled?:bool credential_ref?:id',write=True,match=True,etag=True,pages='18,21',note='环境/provider/endpoint变化创建新连接；密钥引用只写不回。',gap=True)
op(G,'checkConnection','POST','/connections/{cid}/checks',O,'connection.check','Check',body='',pages='18,21,24',seq='05',note='只探测已纳管且当前授权连接；无持久副作用，不接受URL。')
# 6. delivery
G='绑定与发布'; O='发布域'
listing(G,'listBindings','/delivery-bindings',O,'binding.list','Binding','resource_id?:id environment_ref?:id lane_key?:id',pages='09,19,21',seq='03,04,14',gap=True)
op(G,'createBinding','POST','/delivery-bindings',O,'binding.create','Binding',body='resource_id:id environment_ref:id lane_key:id',write=True,status=201,loc='/delivery-bindings/{id}',etag=True,pages='21',seq='03,04')
op(G,'getBinding','GET','/delivery-bindings/{bid}',O,'binding.read','Binding',etag=True,pages='19,21',seq='03,04,14')
listing(G,'listBindingVersions','/delivery-bindings/{bid}/versions',O,'binding.version.list','BindingVersion',pages='19,21',seq='03,04',gap=True)
op(G,'createBindingVersion','POST','/delivery-bindings/{bid}/versions',O,'binding.version.create','BindingVersion',body='base_version_id?:id config:BindingConfig',write=True,status=201,loc='/delivery-bindings/{bid}/versions/{id}',etag=True,pages='21',seq='03,04',gap=True)
op(G,'getBindingVersion','GET','/delivery-bindings/{bid}/versions/{bvid}',O,'binding.version.read','BindingVersion',etag=True,pages='19,21',seq='03,04',gap=True)
op(G,'editBindingVersion','PATCH','/delivery-bindings/{bid}/versions/{bvid}',O,'binding.version.edit','BindingVersion',body='config:BindingConfig',write=True,match=True,etag=True,pages='21',seq='03,04',note='仅草稿允许编辑；目标不维护流水线字段；封存由提交计划原子校验。',gap=True)
listing(G,'listPipelineCandidates','/delivery-bindings/{bid}/pipeline-candidates','历史兼容','binding.pipeline.discover','Pipeline','q?:short',note='已弃用：仅保留旧消费者线规；不接入 CI、不装配目标下游、新页面不得调用。',gap=True)
op(G,'previewPlan','POST','/delivery-bindings/{bid}/plans/preview',O,'release.preview','Plan',body='input:PlanInput',pages='19',seq='03,04,14',note='无业务写入、审批或外部副作用；发布域可记录共享短TTL预览证据供按preview_digest找回原输入和expires_at。绑定调用者及租户环境、绑定、摘要和代次；不得建待发布计划、部署或新增长期计划权威表；BFF无预览业务表。',gap=True)
op(G,'submitPlan','POST','/delivery-bindings/{bid}/submissions',O,'release.submit','Approval',body='submission:PlanSubmission',write=True,status=201,loc='/approvals/{id}',pages='19',seq='03,04,14',note='首次提交从发布域共享短TTL权威记录找回原preview_digest及原绝对expires_at，不重新签发；当前验权后已受理同键同参优先返回原审批回执，不再核对时效/代次。首次缺记录、过期、摘要或代次变化409001并重新预览；证据源不可用失败关闭。封存候选及锁定完整审批输入；审批不等于部署。',gap=True)
op(G,'startPublication','POST','/delivery-bindings/{bid}/operations',O,'release.execute','PublicationAccepted',body='publication:Publication',write=True,status=202,loc='/operations/{operation_id}',pages='19',seq='03,04,14',note='先持久登记AUTHORIZING、复核授权和代次、确认审批消费、登记审计后进入QUEUED才能202；消费未知非成功，原ID查证。预发生产仅具名授权人独立触发。',gap=True)
listing(G,'listOperations','/operations',O,'release.operation.list','Operation','binding_id?:id status?:AUTHORIZING|QUEUED|APPLYING|VERIFYING|RECONCILING|SUCCEEDED|FAILED',pages='19',seq='03,04,14',gap=True)
op(G,'getOperation','GET','/operations/{opid}',O,'release.operation.read','Operation',pages='19',seq='03,04,14',note='返回受理锁定的版本、摘要及独立应用/读回证据；原域缺字段时失败关闭，不从当前绑定状态或通用证据推断。',gap=True)
op(G,'reconcileOperation','POST','/operations/{opid}/reconciliations',O,'release.reconcile','Operation',body='reason:text evidence_refs:Evidence[]',write=True,pages='19',seq='03,04,14',note='同一操作ID独立读回实际目标；若本次核对尚未确认仍返回RECONCILING，不另建发布；仅证实未应用且策略允许才重试。',gap=True)
op(G,'blockBinding','POST','/delivery-bindings/{bid}/blocks',O,'release.block','Binding',body='reason:text',write=True,match=True,etag=True,pages='19',seq='14',note='持久阻断须与发布代次原子更新，网关逐次拒绝；普通发布/回滚不得解除，ENABLE必须批准当前阻断ID。',gap=True)
# 7. authorization and approval
G='审批与授权'; O='审批域'
listing(G,'listApprovals','/approvals',O,'approval.list','Approval','status?:PENDING|APPROVED|RETURNED|WITHDRAWN|EXPIRED object_id?:id',pages='11,13,18,19,20',seq='02,03,07,11,14',gap=True)
op(G,'getApproval','GET','/approvals/{aid}',O,'approval.read','Approval',etag=True,pages='11,13,18,19,20',seq='02,03,07,11,14')
op(G,'getApprovalInputs','GET','/approvals/{aid}/inputs','审批/任务/资源/发布/权限域','approval.inputs.read','ApprovalInputs',etag=True,pages='11,13,19,20',seq='02,03,07,11,14',note='已验权审批人、独立发布人（只限发布输入）或获准审阅者读取不可变锁定输入；逐项核对源对象/版本与scope披露权限，不能仅凭Approval可见或ID前缀授权。当前ETag与getApproval同源，object_version和input_digest须一致；决议用该ETag作为If-Match，发布执行使用原锁定输入和摘要。移交分支待联签，核对原新旧负责人及治理修订；范围内资源和环境须与原对象及计划一致。其他审批类型明确不支持时409001；不可见404001，权限源故障503002，锁定输入权威不可用503003；禁止回传凭据。',extra=(409001,),gap=True)
op(G,'decideApproval','POST','/approvals/{aid}/decisions',O,'approval.decide','Approval',body='action:APPROVE|RETURN object_version:id input_digest:digest reason:text',write=True,match=True,etag=True,pages='13,19,20',seq='02,03,07,11,14',note='具名审批人须在提交时重新核对当前办理资格，禁止自批或Agent代办；资源审批由对应资源的有权负责人办理，首个有效批准即通过；后续决议不能重复通过或放行；退回按独立规则处理。摘要必须一致。')
op(G,'withdrawApproval','POST','/approvals/{aid}/withdrawals',O,'approval.withdraw','Approval',body='reason:text',write=True,match=True,etag=True,pages='13,19,20',seq='02,03,07',note='仅未决申请且申请者或获授权人员可撤回。')
O='权限域'
listing(G,'listRoles','/roles',O,'role.list','Role',pages='20',gap=True)
op(G,'createRole','POST','/roles',O,'role.create','Role',body='name:short actions:id[]',write=True,status=201,loc='/roles/{id}',etag=True,pages='20',gap=True)
op(G,'getRole','GET','/roles/{id}',O,'role.read','Role',etag=True,pages='20',gap=True)
op(G,'editRole','PATCH','/roles/{id}',O,'role.edit','Role',body='name?:short actions?:id[]',write=True,match=True,etag=True,pages='20',gap=True)
listing(G,'listRoleBindings','/role-bindings',O,'role.binding.list','RoleBinding','role_id?:id subject_ref?:id subject_kind?:EMPLOYEE|ORGANIZATION',pages='20',gap=True)
op(G,'createRoleBinding','POST','/role-bindings',O,'role.binding.create','RoleBinding',body='role_id:id subject_ref:id subject_kind?:EMPLOYEE|ORGANIZATION scope:Scope expires_at:time reason:text',write=True,status=201,loc='/role-bindings/{id}',pages='20',note='省略 subject_kind 按兼容的 EMPLOYEE 请求处理；ORGANIZATION 须校验权威组织引用及操作者对该范围的管理权限。',gap=True)
op(G,'getRoleBinding','GET','/role-bindings/{id}',O,'role.binding.read','RoleBinding',etag=True,pages='20',gap=True)
op(G,'revokeRoleBinding','POST','/role-bindings/{id}/revocations',O,'role.binding.revoke','RoleBinding',body='reason:text',write=True,match=True,pages='20',note='在线推进权威权限版本，失效旧目录/委托。',gap=True)
op(G,'requestAccess','POST','/access-requests','权限/审批域','grant.request','Approval',body='subject_ref:id subject_kind?:EMPLOYEE|ORGANIZATION resource_id:id resource_version_id?:id scope:Scope action:id tool_key?:id expires_at:time reason:text',write=True,status=201,loc='/approvals/{id}',pages='15,20',seq='07',note='subject_ref 为授权对象而非可信操作者；不传 subject_kind 按兼容的 EMPLOYEE 请求处理。ORGANIZATION 须使用同租户权威组织 ID，代表组织申请须独立授权，类型与引用都绑定审批摘要。',gap=True)
listing(G,'listGrants','/grants',O,'grant.list','Grant','resource_id?:id subject_ref?:id subject_kind?:EMPLOYEE|ORGANIZATION status?:ACTIVE|REVOKED|EXPIRED',pages='15,20',seq='07',gap=True)
op(G,'fulfillAccess','POST','/access-requests/{aid}/fulfillments',O,'grant.fulfill','Grant',body='input_digest:digest',write=True,pages='15,20',seq='07',note='权限域按稳定消费ID占用一次批准，重复返回同一授权，不由BFF直接写grant。')
op(G,'revokeGrant','POST','/grants/{gid}/revocations',O,'grant.revoke','Grant',body='reason:text',write=True,pages='20',seq='07,14',note='独立撤权推进policy_revision；网关无法确认新版本时拒绝。')
# 8. quota and audit
G='额度用量与审计'; O='计量域'
listing(G,'listQuotaAccounts','/quota-accounts',O,'quota.list','Quota','project_ref?:id subject_ref?:id',pages='23',seq='06',gap=True)
op(G,'getQuotaBalance','GET','/quota-accounts/{id}/balance',O,'quota.balance','Balance',etag=True,pages='23',seq='06')
op(G,'requestQuotaChange','POST','/quota-change-requests','计量/审批域','quota.request','Approval',body='account_id?:id scope:Scope subject_ref:id unit:short period_start:time period_end:time absolute_limit:decimal baseline_etag?:etag reason:text',write=True,status=201,loc='/approvals/{id}',pages='23',seq='06',note='已有账户必须提供当前基线ETag；新账户不传account_id及基线；批准绝对额度非加减量。',gap=True)
op(G,'fulfillQuotaChange','POST','/quota-change-requests/{aid}/fulfillments',O,'quota.fulfill','Balance',body='input_digest:digest',write=True,pages='23',seq='06',note='一次性消费精确输入，原基线变化拒绝重新申请；控制面不改余额。')
op(G,'getUsageSummary','GET','/usage/summary',O,'usage.summary','UsageSummary',query='from:time to:time unit:short project_ref?:id subject_ref?:id model_ref?:id task_id?:id channel?:HARNESS|DIFY|WORKER|GATEWAY|WORKFLOW',pages='23',seq='06',note='未指定主体默认本人；管理跨度需独立授权；时间区间左闭右开，最多31天；unknown_count显式表示待核对数，settled不代表最终总耗量。源不可用不得返0。',gap=True)
listing(G,'listUsage','/usage/invocations',O,'usage.list','Usage','from:time to:time project_ref?:id subject_ref?:id model_ref?:id task_id?:id channel?:HARNESS|DIFY|WORKER|GATEWAY|WORKFLOW state?:RESERVED|SETTLED|RELEASED|UNKNOWN',pages='23',seq='06',note='最大31天，默认本人；未知用量不为零。',gap=True)
op(G,'getUsage','GET','/usage/invocations/{id}',O,'usage.read','UsageDetail',pages='23',seq='06')
op(G,'listEmployeeUsage','GET','/usage/employees',O,'usage.employees.list','EmployeeUsageList',query='from:time to:time subject_ref?:id project_ref?:id provider_ref?:id task_id?:id model_ref?:id org_ref?:id employee_query?:short channel?:HARNESS|DIFY|WORKER|GATEWAY|WORKFLOW cursor?:cursor limit?:limit',pages='23',seq='06',note='按当前授权范围汇总；报表域负责聚合与游标。')
listing(G,'listAudit','/audit-events','审计域','audit.list','Audit','from:time to:time object_id?:id actor_ref?:id action?:id trace_id?:id',pages='23',seq='03,04,06,07,14',note='最大31天，左闭右开；审计动作和源对象披露均重新核验，按权威源过滤后分页。隐匿事件不返回数量或ID；权限源失败503002，审计源失败503003/504001，不伪造空表。技术Trace不作审计来源。',gap=True)
listing(G,'getAuditTrace','/audit-traces/{trace_id}','审计域','audit.trace','Audit',pages='23',seq='03,04,06,07,14',note='按业务审计链读取独立审计源；不可见或不存在的链统一404001；链内逐事件和对象验权、稳定分页，不返回不可见事件数、私密正文或技术日志；源故障不返回空表。源端契约待确认。',gap=True)
# 9. collaboration and knowledge
G='协作与知识'; O='办公适配/项目源'
listing(G,'listChats','/projects/{pid}/chat-bindings',O,'project.chat.list','ChatBinding',pages='12',seq='13',gap=True)
op(G,'bindChat','POST','/projects/{pid}/chat-bindings',O,'project.chat.bind','ChatBinding',body='provider:short conversation_ref:id reason:text',write=True,status=201,loc='/projects/{pid}/chat-bindings/{id}',pages='12',seq='13',note='仅已声明能力和已存在获准群；若需新建群由适配层独立能力确认，不接受任意外部地址。',gap=True)
op(G,'getChatBinding','GET','/projects/{pid}/chat-bindings/{id}',O,'project.chat.read','ChatBinding',pages='12',seq='13',gap=True)
op(G,'recordDecision','POST','/projects/{pid}/decisions',O,'project.decision.record','Decision',body='evidence_ref:Ref summary:text',write=True,status=201,loc='/projects/{pid}/decisions/{id}',pages='12',seq='13',note='由具名人确认候选决议，群文字/AI摘要不自动成为正式审批。',gap=True)
op(G,'getDecision','GET','/projects/{pid}/decisions/{id}',O,'project.decision.read','Decision',pages='12',seq='13',gap=True)
op(G,'notifyTask','POST','/tasks/{tid}/notifications',O,'task.notify','Notification',body='chat_binding_id:id summary:text artifact_refs:Ref[]',write=True,status=201,loc='/tasks/{tid}/notifications/{id}',pages='12',seq='13',note='持久发送记录，不保证送达；只发已授权摘要和链接，真实回执由办公适配层确认。',gap=True)
op(G,'getNotification','GET','/tasks/{tid}/notifications/{id}',O,'task.notification.read','Notification',pages='12',seq='13',gap=True)
op(G,'retrieveKnowledge','POST','/knowledge/retrievals','知识访问域','knowledge.retrieve','CitationList',body='resource_ids:knowledge_ids query:knowledge_query project_ref?:id limit?:knowledge_limit',pages='16',seq='12',note='只读Top-K；资源1–16且唯一，默认10条、最多50条；不裁剪非法参数。源系统按文档和版本实时校验，不可见资源整次返回404，权限依赖不可用503002；next_cursor固定null。')
op(G,'readCitation','GET','/knowledge/citations/{cid}','知识访问域','knowledge.citation.read','Citation',pages='16',seq='12',note='按确切文档版本重新验权；撤权或版本失效拒绝，不返回旧缓存。')

ERRORS = {
400001:('请求结构不合法','修正JSON或字段类型'),400002:('缺必填参数或请求头','补齐必填字段'),400003:('参数值不合法','按约束修正'),401001:('凭据缺失或无效','重新登录'),401002:('凭据已确认过期','刷新或重新登录'),403001:('对象或动作权限不足','申请权限，不自动重试'),404001:('对象不存在或不可见','刷新可见范围'),404002:('允许披露的资源版本不存在','重新选择版本'),409001:('当前业务状态或确认输入不允许操作','重新读取并确认'),409002:('同一幂等键对应的请求内容不一致','查证原操作，不换键盲重试'),412001:('If-Match与当前版本不一致','重新读取后人工确认'),429001:('用户并发达到限制','等待原任务'),429002:('请求频率超限','按Retry-After退避'),429003:('项目周期额度耗尽','查看额度或申请调额'),429004:('其他额度主体耗尽','查看对应账户'),500001:('服务内部异常','按请求ID追查，写先核对'),500002:('托管配置错误','由责任服务修复'),502001:('上游响应不符合契约','停止消费并核对'),503001:('所需数据库确认不可用','责任域恢复，原写查证'),503002:('身份或权限依赖不可用','阻断敏感动作'),503003:('必需依赖不可用','等待恢复或原写查证'),503004:('服务容量耗尽','有界退避'),504001:('等待上游超时','不表示未执行，原ID查证')}

# W1 design and release-candidate target mapping; only the existing three
# draft-pilot operations are wired. Definition remains authoritative for DSL,
# layout, validation, sealed versions and its own operation receipts.
TYPES['workflowUUID'] = {'type':'string','pattern':'^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$','example':'10000000-0000-4000-8000-000000000001'}
TYPES['workflowRevision'] = {'type':'string','pattern':'^[1-9][0-9]*$','example':'1'}
TYPES['workflowObject'] = {'type':'object','description':'嵌套结构由 Workflow Definition 内部契约校验，控制面不改写。'}
TYPES['workflowOwner'] = {'type':'string','minLength':1,'maxLength':256,'example':'employee_001'}
workflow_summary = 'workflow_id:workflowUUID name:short owner_ref:workflowOwner status:ACTIVE|ARCHIVED updated_at:time'
model('WorkflowDefinitionSummary',workflow_summary,'当前可见的流程定义摘要。')
model('WorkflowDefinitionPage','items:WorkflowDefinitionSummary[] next_cursor:cursor~','按 Definition 的权限、筛选及游标分页。')
model('WorkflowDraft',workflow_summary+' dsl:workflowObject layout:workflowObject revision:workflowRevision draft_digest:digest','当前草稿，布局与 DSL 分离。')
model('WorkflowDraftReceipt','revision:workflowRevision draft_digest:digest operation_id:workflowUUID','持久保存回执；同键同请求返回原修订。')
model('WorkflowDefinitionCreated','draft:WorkflowDraft operation_id:workflowUUID','原子建立定义、初始草稿及回执；未封存和未发布。')
TYPES['jsonPointer']={'type':'string','maxLength':4096,'example':'/nodes/0'}
model('WorkflowValidationIssue','severity:ERROR|WARNING path:jsonPointer node_id:workflowOwner~ message:text','图诊断，path为JSON Pointer，node_id在非节点问题时为null。')
model('WorkflowDependency','resource_id:workflowOwner version:workflowOwner action:workflowOwner interface_digest?:digest artifact_digest?:digest','确切资源版本和动作，按类型要求的摘要必填，受Definition源契约校验；仅引用，无凭据。')
model('WorkflowValidation','revision:workflowRevision mode:RELEASE valid:bool issues:WorkflowValidationIssue[] dependency_manifest?:WorkflowDependency[]','已保存当前修订的发布校验，不启动节点；图校验失败仍为200 valid=false。')
workflow_version='workflow_id:workflowUUID version_id:workflowUUID version_no:workflowRevision source_revision:workflowRevision purpose:RELEASE_CANDIDATE|DEBUG definition_digest:digest manifest_digest:digest created_at:time'
model('WorkflowVersionSummary',workflow_version,'不可变封存版本摘要，非发布或授权承诺；DEBUG历史可见性由Definition在线验权。')
model('WorkflowVersionPage','items:WorkflowVersionSummary[] next_cursor:cursor~','按Definition有权版本、version_no降序及游标分页。')
model('WorkflowEngineCompatibility','dsl_schema_version:short node_registry_revision:short engine_contract_major:short','封存时的引擎兼容约束。')
model('WorkflowVersion',workflow_version+' dsl:workflowObject layout?:workflowObject dependency_manifest:WorkflowDependency[] engine_compatibility:WorkflowEngineCompatibility','仅受权设计态读回指定封存版本，依赖及兼容性为原版本事实，不解析latest。')
model('WorkflowVersionCreated','version:WorkflowVersionSummary operation_id:workflowUUID','原子封存发布候选及写回执，原键重放保持原版本。')
model('WorkflowDefinitionAccepted','operation_id:workflowUUID status:ACCEPTED','仅Definition持久受理发布意图；不是发布域QUEUED、审批批准或环境生效。')
model('WorkflowDefinitionReceipt','operation_id:workflowUUID workflow_id:workflowUUID version_id:workflowUUID~ kind:CREATE|SAVE|SEAL|PUBLISH|ARCHIVE state:PENDING|CONFIRMED|REJECTED|RECONCILING downstream_ref:workflowOwner~ created_at:time updated_at:time','定义域操作回执。PUBLISH 仅在 CONFIRMED 返回非空 downstream_ref，表示交接确认而非发布生效；其余状态返回 null。仅发布 REJECTED 返回脱敏 failure_reason。')
# 与 Definition 查询契约的发布回执分支保持一致，不把未决操作投影为拒绝或交接成功。
SCHEMAS['WorkflowDefinitionReceipt']['properties']['failure_reason'] = {
    'type': 'string',
    'enum': ['APPROVAL_REJECTED', 'TARGET_NOT_AVAILABLE', 'POLICY_DENIED',
             'VERSION_NOT_ELIGIBLE', 'PUBLISH_REJECTED'],
    'description': '仅 PUBLISH + REJECTED 的稳定脱敏分类。',
}
SCHEMAS['WorkflowDefinitionReceipt']['allOf'] = [
    {'if': {'properties': {'kind': {'const': 'PUBLISH'}}},
     'then': {'if': {'properties': {'state': {'const': 'CONFIRMED'}}},
              'then': {'properties': {'downstream_ref': {'type': 'string', 'minLength': 1, 'maxLength': 256}}},
              'else': {'properties': {'downstream_ref': {'type': 'null'}}}}},
    {'if': {'properties': {'kind': {'const': 'PUBLISH'}, 'state': {'const': 'REJECTED'}}},
     'then': {'required': ['failure_reason']},
     'else': {'not': {'required': ['failure_reason']}}},
]
G='工作流与待办'; O='Workflow Definition'
workflow_root='/workflow-definitions/{workflow_id}'
workflow_path=workflow_root+'/draft'
workflow_versions=workflow_root+'/versions'
workflow_version_path=workflow_versions+'/{version_id}'
workflow_operation_path='/workflow-definition-operations/{operation_id}'
workflow_dsl_example = {
    'schema_version':'1.0','workflow_id':TYPES['workflowUUID']['example'],'inputs':{},'outputs':{},'policy':{},
    'nodes':[{'id':'start','type':'start','node_version':'1'},{'id':'end','type':'end','node_version':'1'}],
    'edges':[{'source':'start','target':'end'}],
}
op(G,'createDefinition','POST','/workflow-definitions',O,'create-definition','WorkflowDefinitionCreated',body='name:short owner_ref:workflowOwner initial_dsl:workflowObject layout?:workflowObject',write=True,status=201,loc=workflow_path,etag=True,note='映射 Definition §2.1 createWorkflowDefinition；initial_dsl省略workflow_id，服务分配，layout缺省为空对象；允许不完整草稿。Location为公开草稿URI。',gap=True)
op(G,'listWorkflowDefinitions','GET','/workflow-definitions',O,'list-definitions','WorkflowDefinitionPage',query='owner_ref?:workflowOwner status?:ACTIVE|ARCHIVED limit?:limit cursor?:cursor',note='仅返回当前可见的定义；status缺省ACTIVE，updated_at及workflow_id降序；游标由 Definition 校验。',gap=True)
op(G,'getWorkflowDefinition','GET',workflow_root,O,'read-definition','WorkflowDefinitionSummary',note='映射Definition §2.3，独立元数据权限；无草稿和草稿ETag。',gap=True)
op(G,'getWorkflowDraft','GET',workflow_path,O,'read-draft','WorkflowDraft',etag=True,note='要求独立的草稿读取权限。',gap=True)
op(G,'replaceWorkflowDraft','PUT',workflow_path,O,'save','WorkflowDraftReceipt',body='dsl:workflowObject layout:workflowObject',write=True,match=True,etag=True,note='原域原子比较强 ETag；传输结果未知时按原键恢复或查原回执，不自动换键。',gap=True)
op(G,'validateWorkflowDraft','POST',workflow_root+'/validations',O,'validate','WorkflowValidation',body='revision:workflowRevision mode:RELEASE',note='映射Definition §2.6，仅校验当前已保存修订，W1公开目标限RELEASE；仅诊断无持久业务写，不运行节点。过时修订409001。',extra=(409001,),gap=True)
op(G,'createWorkflowVersion','POST',workflow_versions,O,'seal','WorkflowVersionCreated',body='revision:workflowRevision purpose:RELEASE_CANDIDATE',write=True,match=True,status=201,loc=workflow_version_path,note='映射Definition §2.7；If-Match来自父定义草稿，不是版本列表标签；原域校验并原子封存候选、锁定依赖。W1公开目标限RELEASE_CANDIDATE；DEBUG封存/运行后续单独接线。不创建任务或发布意图。',gap=True)
op(G,'listWorkflowVersions','GET',workflow_versions,O,'list-versions','WorkflowVersionPage',query='purpose?:RELEASE_CANDIDATE|DEBUG limit?:limit cursor?:cursor',note='映射Definition §2.8，按version_no降序，只分页返回当前可见版本，历史DEBUG有权可读，不代表开放调试。',gap=True)
op(G,'getWorkflowVersion','GET',workflow_version_path,O,'read-version','WorkflowVersion',note='映射Definition §2.9的BFF员工设计态读分支；父子版本匹配、独立审阅权限。非Engine派发授权或任务中心 DEBUG分支。',extra=(404002,),gap=True)
op(G,'submitWorkflowPublication','POST',workflow_version_path+'/publications',O,'publish','WorkflowDefinitionAccepted',body='reason:text release_target_ref:WorkflowReleaseTargetRef',write=True,status=202,loc=workflow_operation_path,note='映射Definition §2.10，只有RELEASE_CANDIDATE；release_target_ref由发布域验权解析为当前环境绑定及批准计划，不能传任意URL或自报生效版本。Definition先持久化意图和稳定下游键；确认本域意图受理才映射公开ACCEPTED，原state由操作GET返回；不表示发布域消费审批或QUEUED。交接未确定查原操作，无ID且保留窗口已确认按原键恢复。',gap=True)
op(G,'getWorkflowDefinitionOperation','GET',workflow_operation_path,O,'read-operation','WorkflowDefinitionReceipt',note='映射Definition §2.11，按对象和范围在线验权；PUBLISH的CONFIRMED仅代表权威交接，downstream_ref须确认是原治理操作ID后复用GET /operations/{operation_id}；RECONCILING不代表成功，禁止自动换键或调用引擎恢复。',gap=True)

def deref(s):
    return SCHEMAS[s['$ref'].split('/')[-1]] if '$ref' in s else s

def example(s, key=''):
    s=deref(s)
    if 'anyOf' in s: return None
    if 'oneOf' in s: return example(s['oneOf'][0],key)
    if 'const' in s: return s['const']
    if 'enum' in s: return s['enum'][0]
    if s.get('type')=='object':
        if key=='runtime_config_ref' or s is SCHEMAS['RuntimeConfigRef']:
            return {'id':'runtime_config_001','version_id':'runtime_config_v1','digest':'sha256:'+'c'*64}
        if s is SCHEMAS['RuntimeResourceSelection']:
            return {'kind':'MCP','resource_ref':{'id':'mcp_001','version_id':'mcp_v1','digest':'sha256:'+'e'*64},'tool_keys':['search']}
        return {k:example(v,k) for k,v in s.get('properties',{}).items() if k in s.get('required',[])}
    if s.get('type')=='array': return [example(s['items'],key)]
    if s.get('type')=='string' and s.get('pattern')==TYPES['id']['pattern']:
        return (key or 'ref').replace('_id','')+'_001'
    if key=='code': return 0
    return s.get('example', {'string':'example','boolean':True,'integer':1,'null':None}.get(s.get('type')))

# Name URI variables by the resource at that segment, including Location templates.
PATH_IDS = dict(zip(
    'tasks task-operations claims artifacts projects requirements repositories workflow-templates workflow-instances todos resources connections delivery-bindings operations approvals roles role-bindings access-requests grants quota-accounts quota-change-requests invocations chat-bindings decisions notifications citations audit-traces'.split(),
    'task_id operation_id claim_id artifact_id project_id requirement_id repository_id template_id workflow_instance_id todo_id resource_id connection_id binding_id operation_id approval_id role_id role_binding_id approval_id grant_id account_id approval_id invocation_id chat_binding_id decision_id notification_id citation_id trace_id'.split(), strict=True))

def named_path(path):
    if not path: return path
    parts = path.split('/')
    if parts[1] in {'workflow-definitions','workflow-definition-operations'}:
        return path
    for i, part in enumerate(parts):
        if part.startswith('{'):
            parent = parts[i-1]
            name = ('binding_version_id' if parts[1]=='delivery-bindings' else 'version_id') if parent=='versions' else PATH_IDS[parent]
            parts[i] = '{'+name+'}'
    return '/'.join(parts)

# V1.0.6: explicit hand-offs within existing routes.
model('ContinuationContext','parent_task_id:id artifact_refs:Ref[]','续改预览绑定父任务和至少一个确切成果版本；首次提交必须完全匹配。')
# 普通任务预览不传 continuation；一旦明确续改，原成果列表不能为空。
SCHEMAS['ContinuationContext']['properties']['artifact_refs']['minItems'] = 1
model('ReviewDraft','resource_id:id material_refs:Ref[] scope:Scope submission_digest:digest','任务中心验证来源和版本后的待送审草稿；摘要由服务端签发并绑定实例、材料、资源与范围。')
SCHEMAS['ReviewDraft']['properties']['review_text'] = {
    **TYPES['text'], 'description': '待联签。B2完整原稿，参与 submission_digest；仅向获准发起人提供。',
}
model('ReviewConfirmation','current_approval:CurrentApproval','确认或重提成功时已持久创建唯一审批；未知不得以 200 返回空审批。')
for schema, fields_ in {
    'TaskPreview': 'preview_digest:digest continuation:ContinuationContext~ effective_runtime_config_ref:RuntimeConfigRef~',
    'Task': 'runtime_profile:MODEL|TEMPLATE_NODES|NO_MODEL runtime_config_ref:RuntimeConfigRef~',
    'Flow': 'review_draft:ReviewDraft~',
    'Binding': 'enforcement_status:NOT_BLOCKED|PENDING_CONFIRMATION|CONFIRMED',
    'Plan': 'preview_digest:digest',
    'PlanSubmission': 'preview_digest:digest',
    'Balance': 'config_revision:id',
}.items():
    extra_schema=obj(fields_)
    SCHEMAS[schema]['properties'].update(extra_schema['properties'])
    SCHEMAS[schema]['required'].extend(extra_schema['required'])

# 图 2A：锁登记与入口确认分开。所有绑定读写复用同一条件，紧急阻断另要求已登记。
SCHEMAS['Binding']['allOf'] = [{
    'if': {'properties': {'blocked': {'const': True}}},
    'then': {'properties': {'block_id': type_schema('id'),
                            'enforcement_status': {'enum': ['PENDING_CONFIRMATION', 'CONFIRMED']}}},
    'else': {'properties': {'block_id': {'type': 'null'}, 'enforcement_status': {'const': 'NOT_BLOCKED'}}},
}]
SCHEMAS['Binding']['description'] += ' 已锁定必有阻断ID，入口未全部确认时为PENDING_CONFIRMATION；未锁定时ID为空且为NOT_BLOCKED。'
SCHEMAS['Operation']['properties']['failure_code'] = {
    'anyOf': [async_code_schema, {'type': 'null'}],
    'description': '仅FAILED使用已登记且适用于发布动作的六位异步错误码，其他状态为null。',
}
SCHEMAS['Operation']['allOf'].append({
    'if': {'properties': {'status': {'const': 'FAILED'}}},
    'then': {'properties': {'failure_code': {'type': 'integer'}}},
    'else': {'properties': {'failure_code': {'type': 'null'}}},
})
SCHEMAS['Operation']['description'] += (
    ' 图2A：成功须有非空目标回执，发布域按原操作核验必需目标集合、普通入口覆盖、代次及阻断修订。'
    '发布或回滚确认新代次，停用确认拒绝，启用确认恢复门禁及重开；部分确认保持RECONCILING。'
    '历史成功不代表当前可用，另查绑定；控制面不推导成功。')
# 图 2B：只约束员工可见快照，不限制执行端向权威域上报的待核对证据。
SCHEMAS['Task']['allOf'].append({
    'if': {'properties': {'status': {'enum': ['QUEUED', 'RECONCILING']}}},
    'then': {'properties': {'artifact_refs': {'maxItems': 0}}},
})
SCHEMAS['Task']['description'] += (
    ' 图2B：仅投影当前获准交付的确切成果，排队或待核对时artifact_refs为空。'
    '执行、停止、适用结算或成果证据未确认不得接纳成功；事件和操作回执不授予下载权。')
GOVERNANCE_READ = {'getResource','editResource','fulfillTransfer'}
GOVERNANCE_WRITE = {'editResource','transferResource','fulfillTransfer'}
FLOW_RULES = {
    'getMe':'仅桌面使用。Web 管理壳按补充协议候选走 admin/access，不能用 /me 代替准入。',
    'delegateHarness':'桌面仅可申请 HARNESS；Worker 与大树工作流可信节点使用各自工作负载身份和任务/节点证明直连身份域，不使用此桌面入口或员工登录令牌。',
    'previewTask':'调用任务中心解析基础模型与确切Skill/MCP/插件和工具选集，复核权限、版本与预算；返回确认输入、合成引用、两个摘要和原截止。未解析成功返回空合成引用与阻塞项，禁止提交。',
    'startTask':'首次受理核对原预览、规范化选集、原合成配置、当前生效及截止；持久锁定该引用。同键已受理不重验预览时效或装配最新版。',
    'continueTask':'首次受理另核对父任务与确切成果版本；更换模型、资源、版本或工具范围均要重新预览确认，新尝试不修改历史，同键已受理不重验预览。',
    'getTask':'读取任务中心的runtime_profile；MODEL返回已锁合成配置，TEMPLATE_NODES或NO_MODEL必须为null，按任务kind限制模式；不跟随目录当前版本。',
    'claimTask':'租约返回的delegation_ref为身份域受管执行引导引用，不是网关Bearer或额外授予模型权限；按当前租约领取后才可申请TASK网关委托。',
    'renewClaim':'租约续期不自动延长委托或网关凭据；凭据直连身份域重新核验，旧纪元均拒绝。',
    'resubmitFlow':'重提即显式确认新材料；先关闭旧待办并使原审批不可决策，未知不开放新待办。',
    'getResource':'仅有编辑或移交权限时返回 X-Governance-Revision，从资源域读取，只作编辑/移交前置条件，不是聚合响应的 HTTP 验证器；仅发现投影不返回该头。',
    'startPublication':'按 §1.1 区分受理和执行审计；消费后门禁变化或持久化可疑时，禁止启动执行或新键消费。',
    'blockBinding':'记录锁定与运行入口确认分开；后者未知不显示已阻断。',
    'getQuotaBalance':'data.config_revision 表示账户配置版本，不随预占、结算变更；不是余额响应 ETag。',
    'fulfillAccess':'查原审批与受权授权结果；不能关联原办理时走 §3.5 原键恢复。',
    'fulfillTransfer':'查原审批及资源治理修订；不能关联原办理时走 §3.5 原键恢复。',
    'fulfillQuotaChange':'比较配置而非余额版本；查原审批及对应账户，不能确认时走 §3.5 原键恢复。',
    'startDevTask':'消费一次技术审批建立准入；同范围子任务允许复用已确认准入，分别验权与幂等。AI研发执行同样显式确认并锁定runtime_config_ref，复核权限及当前生效版本，不得隐式切换。',
    'startFlow':'新模板使用大树 Workflow Engine 的确切发布定义与获批节点运行配置。客户端不覆盖模板模型或凭据，任务中心核验后锁定实际运行尝试。',
    'notifyTask':'办公适配域发送前校验受众、摘要和引用授权。',
    'retrieveKnowledge':'在候选检索前限制到源 ACL 授权的确切文档版本。',
    'getAuditTrace':'trace_id 为业务审计链标识，不接受 W3C Trace ID 代替。',
}
assert FLOW_RULES.keys() <= {o['name'] for o in OPS}
for o in OPS:
    o['path'], o['loc'] = named_path(o['path']), named_path(o['loc'])
    name = o['name']
    if name in GOVERNANCE_READ | {'getQuotaBalance'}:
        o['etag'] = False
    if name in GOVERNANCE_WRITE:
        o['match'] = False
    if name == 'previewTask':
        o['body'] += ' continuation?:ContinuationContext'
        o['extra'] += (409001,)
    if name == 'startDevTask':
        o['body'] += ' runtime_config_ref:RuntimeConfigRef'
    if name in {'continueTask','getTask','listTasks','listProjectTasks','claimTask','renewClaim','startFlow','startDevTask'}:
        o['gap'] = True
    if name == 'requestQuotaChange':
        o['body'] = o['body'].replace('baseline_etag?:etag', 'baseline_config_revision?:id')
        o['note'] = o['note'].replace('基线ETag','配置修订号')
    if name in {'confirmMaterials','resubmitFlow'}:
        o['out'] = 'ReviewConfirmation'
        if name == 'resubmitFlow':
            o['body'] += ' submission_digest:digest'
    if name == 'getFlow':
        o['note'] = '待材料确认或退回且新稿准备完成时，返回任务中心的 review_draft；未完成返回 null。确认或重提前重新读取此详情与当前 ETag。'
    if name == 'startTask':
        o['note'] += ' 普通开放任务使用 OPEN_TASK，不接受旧 OPEN。'
    if name == 'getTemplateVersion':
        o['note'] = '待联签：launch 按确切发布版本和当前权限投影，缺失不开放需要该信息的发起；34 重新核验，不接受客户端回填固定配置。'
    if name == 'startFlow':
        o['note'] += ' 待联签：按31的项目要求及主责服务输入键核验，固定配置由权威域锁定。'
    if name == 'listApprovals':
        o['note'] += ' B2历史按原实例 object_id 分页查获准审批，再按原审批ID读取77及77A，不能使用当前申请替换。显式指定的对象或状态与任一记录不符时整页返回502001。'
    if name == 'getApprovalInputs':
        o['note'] += ' 待联签：B2仅按原审批读取WORKFLOW_REVIEW（业务动作workflow.material.confirm）；核对实例、材料版本、摘要、资源、范围、策略及完整原稿。'
    if name in {'listTodos', 'getTodo'}:
        o['note'] += ' 待联签：B2审批待办返回review_target，必须与原对象、版本一致；旧项仅用于获准历史查阅。'
    if name == 'startPublication':
        o['note'] = '先持久登记 AUTHORIZING、受理审计意图并在线验权，再确认审批消费；原子复核代次及阻断，持久入队后才能返回 202。预发生产仅具名授权人独立触发。'
    if o['name'] in FLOW_RULES:
        o['note'] += (' ' if o['note'] else '') + FLOW_RULES[o['name']]
    if name == 'getQuotaBalance': o['note'] = 'data.config_revision 表示账户配置版本，不随预占、结算变更；不是余额响应 ETag。 单账户余额不分页，按当前对象权限读取，as_of 为读取水位。'
    if name == 'requestQuotaChange': o['note'] = '已有账户必须提供当前配置修订号；新账户不传account_id及基线；批准绝对额度非加减量。周期为 UTC 左闭右开，起点须早于终点；按实际时点比较，不接受相等或倒序周期。'
    if name == 'getUsageSummary': o['note'] = '未指定主体默认本人；管理跨度需独立授权；时间区间左闭右开，最多31天；unknown_count显式表示待核对数，settled不代表最终总耗量。源不可用不得返0。 汇总不分页，按当前授权范围一次聚合，as_of 为读取水位。'
    if name == 'getUsage': o['note'] = '按原调用标识及当前数据权限只读查询。单条明细不分页，读取前后复核当前权限修订。'
    if o['out'].endswith('List') and o['out'] not in SCHEMAS:
        item=o['out'][:-4]
        model(o['out'],f'items:{item}[] next_cursor:cursor~','授权列表；无下一页为null，空items为[]。')
# 正式计量契约：按发布基线独立建模，不读取生成物反向生成。
SCHEMAS['Quota']['properties']['period_end'] = {**SCHEMAS['Quota']['properties']['period_end'], 'example': '2026-12-20T12:00:00Z'}
SCHEMAS['Balance']['x-business-invariants'] = ['同一账户、周期、单位和水位按定点值校验 remaining = max(0, limit - settled - reserved)；超限保留实耗，不能截断已结算量。']
SCHEMAS['Usage']['properties']['invocation_id'] = {'type': 'string',
 'minLength': 1,
 'maxLength': 128,
 'pattern': '^[A-Za-z0-9_.:-]+$',
 'not': {'enum': ['.', '..']},
 'example': 'ref_001'}
SCHEMAS['Usage'].pop('description')
SCHEMAS['Usage']['allOf'] = [{'if': {'properties': {'state': {'enum': ['RESERVED', 'UNKNOWN']}}},
  'then': {'properties': {'settled': {'type': 'null'}}}},
 {'if': {'properties': {'state': {'enum': ['SETTLED', 'RELEASED']}}},
  'then': {'properties': {'reserved': {'type': 'string', 'pattern': '^0([.]0+)?$'},
                          'settled': {'type': 'string'}}}},
 {'if': {'properties': {'state': {'const': 'RELEASED'}}},
  'then': {'properties': {'settled': {'pattern': '^0([.]0+)?$'}}}}]
SCHEMAS['Usage']['description'] = '按唯一 invocation_id 展示获权调用记录，目标包含未出站预占；缺少可信发生时间时基础 occurred_at 无法表达，须先会签兼容版本，不得伪造或漏计。员工归因与执行主体分别记录。RESERVED/UNKNOWN 的 settled 必须为 null；SETTLED 的 settled 为已确认用量（允许可信零），reserved 为零；RELEASED 的 settled 和 reserved 均为零。UNKNOWN 不因过期自动释放或变为零。'
SCHEMAS['UsageDetail']['properties']['invocation_id'] = {'type': 'string',
 'minLength': 1,
 'maxLength': 128,
 'pattern': '^[A-Za-z0-9_.:-]+$',
 'not': {'enum': ['.', '..']},
 'example': 'ref_001'}
SCHEMAS['UsageDetail'].pop('description')
SCHEMAS['UsageDetail']['allOf'] = [{'if': {'properties': {'state': {'enum': ['RESERVED', 'UNKNOWN']}}},
  'then': {'properties': {'settled': {'type': 'null'}}}},
 {'if': {'properties': {'state': {'enum': ['SETTLED', 'RELEASED']}}},
  'then': {'properties': {'reserved': {'type': 'string', 'pattern': '^0([.]0+)?$'},
                          'settled': {'type': 'string'}}}},
 {'if': {'properties': {'state': {'const': 'RELEASED'}}},
  'then': {'properties': {'settled': {'pattern': '^0([.]0+)?$'}}}}]
SCHEMAS['UsageDetail']['description'] = '按唯一 invocation_id 展示获权调用记录，目标包含未出站预占；缺少可信发生时间时基础 occurred_at 无法表达，须先会签兼容版本，不得伪造或漏计。员工归因与执行主体分别记录。RESERVED/UNKNOWN 的 settled 必须为 null；SETTLED 的 settled 为已确认用量（允许可信零），reserved 为零；RELEASED 的 settled 和 reserved 均为零。UNKNOWN 不因过期自动释放或变为零。历史模型、渠道或额度证据不足时，允许为空的字段显式返回 null，不得以零代替未知。'
SCHEMAS['UsageDetail']['x-business-invariants'] = ['同一调用同一水位，原始 TOKEN 的 SETTLED 且 token_state 为 CONFIRMED 时，settled 与 tokens.total_tokens 定点相等；折算量须另定单位及规则，不重复加计缓存和推理子项。']
SCHEMAS['UsageMetrics']['x-business-invariants'] = ['physical_call_count、unknown_count、token_unknown_count 和 cost_unknown_count 分别不大于 invocation_count；由聚合契约测试验证字段间关系。', 'costs 按原币种分列，同一币种最多一行；按调用和锁定分项去重，确认后仅替换该分项的估算。']
SCHEMAS['EmployeeUsageList']['properties']['items']['uniqueItems'] = True
SCHEMAS['EmployeeUsageList'] = {'x-business-invariants': ['同一授权范围、过滤条件及读水位下按 employee_id 校验页内与跨页唯一性，禁止同标识异值重复。'], **SCHEMAS['EmployeeUsageList']}
SCHEMAS['InvocationMeasurement']['allOf'] = [{'if': {'properties': {'token_state': {'const': 'CONFIRMED'}}, 'required': ['token_state']},
  'then': {'properties': {'tokens': {'type': 'object',
                                     'properties': {'input_tokens': {'type': 'string'},
                                                    'output_tokens': {'type': 'string'},
                                                    'total_tokens': {'type': 'string'}}}}}},
 {'if': {'properties': {'cost_state': {'const': 'CONFIRMED'}}},
  'then': {'properties': {'costs': {'minItems': 1,
                                    'items': {'properties': {'confirmed_amount': {'type': 'string'},
                                                             'estimated_amount': {'type': 'null'}}}}}}},
 {'if': {'properties': {'cost_state': {'const': 'ESTIMATED'}}},
  'then': {'properties': {'costs': {'minItems': 1,
                                    'items': {'properties': {'confirmed_amount': {'type': 'null'},
                                                             'estimated_amount': {'type': 'string'}}}}}}},
 {'if': {'properties': {'cost_state': {'const': 'NOT_APPLICABLE'}}},
  'then': {'properties': {'costs': {'maxItems': 0}}}}]
SCHEMAS['InvocationMeasurement']['x-business-invariants'] = ['costs 每币种至多一行。CONFIRMED 须全部适用分项已确认；ESTIMATED 须全部适用分项仅有估算；NOT_APPLICABLE 须有明确不适用依据。', '旧版部分确认的降级表示待会签，不得以 CONFIRMED 表示部分结果。增强版另行协商，不在本枚举中启用 PARTIAL。']
SCHEMAS['UsageSummary']['description'] = '按同一授权范围、筛选条件及单位，以唯一 invocation_id 去重，包含未出站预占；settled 仅合计已确认结算量，reserved 包含未知占额，unknown_count 为最终用量未确定的调用数。未知不计作零，不跨单位求和；物理出站次数另凭可信出站事实统计。'
SCHEMAS['QuotaList']['properties']['items']['uniqueItems'] = True
SCHEMAS['QuotaList'] = {'x-business-invariants': ['同一授权范围、过滤条件及读水位下按 id 校验页内与跨页唯一性，禁止同标识异值重复。'], **SCHEMAS['QuotaList']}
SCHEMAS['UsageList']['properties']['items']['uniqueItems'] = True
SCHEMAS['UsageList'] = {'x-business-invariants': ['同一授权范围、过滤条件及读水位下按 invocation_id 校验页内与跨页唯一性，禁止同标识异值重复。'], **SCHEMAS['UsageList']}
SCHEMAS['Success']={'type':'object','required':['code','message','data'],'additionalProperties':False,'properties':{'code':{'type':'integer','const':0},'message':{'type':'string','const':'success'},'data':{'type':['object','null']}}}
SCHEMAS['Error']={'type':'object','required':['code','message','data'],'additionalProperties':False,'properties':{'code':{'type':'integer','enum':sorted(ERRORS)},'message':{'type':'string','minLength':1},'data':{'type':'null'}}}

COMMON='''# 控制面 API 接口协议 V1.0.10 · 目标契约（评审稿）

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

下面按模块组织，每节独立Request Headers、Path、Query、Body、Response Headers、Body、错误、行为和示例。所有Schema引用精确对应同版本 OpenAPI components/schemas；共用类型定义集中在附录，字段必填、可空和长度由Schema约束。操作级别标注下游缺口与页面/时序；未标缺口也仍需要真实接口映射与联调。示例仅用于契约测试，非实际企业身份或地址。\n'''

FIELD_HINTS={'id':'路径/对象稳定不透明ID','operation_id':'权威域持久操作ID','status':'当前权威状态，不由前端推导','reason':'人可读操作原因，审计时最小化','input_digest':'由权威域规范化确认输入计算的SHA-256','expected_generation':'预览的权威发布代次，不得省略或默认','epoch':'当前租约纪元，旧纪元无效','sequence':'单聚合权威顺序','subject_ref':'授权申请或查询对象，不是可信调用方身份','scope':'受限范围，以权限域决策为准','code':'登记数字错误码，成功0','version_id':'确切不可变版本ID','expires_at':'权威服务端UTC有效期','next_cursor':'下一页不透明游标，无下一页为null','items':'已授权、稳定排序的结果集合','credential_ref':'经授权的密钥引用，只写不回显','policy_revision':'权限域权威策略版本','limit':'单页1–100，默认50','cursor':'绑定主体环境及筛选的游标','from':'UTC区间起点，含','to':'UTC区间终点，不含','digest':'权威版本内容SHA-256','url':'受管HTTPS地址，禁止任意跳转','employee_id':'来自可信身份源','environment_ref':'真实环境标识，不以客户端值替代身份','material_refs':'锁定材料ID、版本及摘要，逐项验权','artifact_refs':'锁定成果版本引用，逐项验权','action':'受权限域按对象和范围核验的动作','allowed_actions':'仅UI提示，不替代服务端授权'}

def hint(n,s):
    return FIELD_HINTS.get(n, deref(s).get('description','按字段名明确的业务值，由相应权威域验证；不得由客户端推导权威事实。'))

def describe(s):
    if '$ref' in s:return s['$ref'].split('/')[-1]+'（见Schema）'
    if 'anyOf' in s:return describe(s['anyOf'][0])+' 或 null'
    if 'oneOf' in s:return '以下唯一分支：'+' / '.join(describe(x) for x in s['oneOf'])
    if 'enum' in s:return '枚举：'+' / '.join(map(str,s['enum']))
    if 'const' in s:return '固定 '+str(s['const'])
    if s.get('type')=='array':return '数组&lt;'+describe(s['items'])+'&gt;，'+(str(s['minItems'])+'–' if 'minItems' in s else '≤')+str(s.get('maxItems',100))+('，元素唯一' if s.get('uniqueItems') else '')
    if s.get('type')=='string':return '字符串'+(' / '+s['format'] if 'format' in s else '')+(f'，长度{s.get("minLength",0)}–{s["maxLength"]}' if 'maxLength' in s else '')+('，匹配 '+s['pattern'].replace('|','\\|') if 'pattern' in s else '')
    if s.get('type')=='integer':return '整数'+(f'，{s["minimum"]}–{s["maximum"]}' if 'minimum' in s and 'maximum' in s else '')
    return {'boolean':'布尔','null':'null','object':'对象'}.get(s.get('type'),str(s.get('type')))

TABLE='| 字段 | 类型与格式 | 必填／可空 | 默认值或省略行为 | 含义、约束 |\n|---|---|---|---|---|\n'
def row(n,s,req):
    nullable='anyOf' in s or s.get('type')=='null'
    return f'| `{n}` | {describe(s)} | {"是" if req else "否"}／{"可空" if nullable else "不可空"} | {s.get("default","无默认" if req else "省略不发送")} | {hint(n,s)} |\n'
def fields(s, prefix=''):
    s=deref(s)
    if s.get('type')!='object':return row(prefix or 'value',s,True)
    result=''
    for n,v in s.get('properties',{}).items():
        result+=row(prefix+n,v,n in s.get('required',[]))
    return result or '| 无 | — | — | — | 无字段 |\n'

def envelope(data):return {'code':0,'message':'success','data':data}
def failure(code):return {'code':code,'message':ERRORS[code][0],'data':None}
def js(x):return json.dumps(x,ensure_ascii=False,separators=(',',':'))
def error_codes(o):
    c={400001,400002,400003,429002,500001,502001,503003,503004,504001}
    if not o['public']:c|={401001,401002,403001,404001,503002}
    if o['write']:c|={409001,409002,503001}
    if o['match'] or o['name'] in GOVERNANCE_WRITE:c.add(412001)
    if '/versions/{' in o['path']:c.add(404002)
    if o['name'] in {'previewPlan','previewTask','startPublication','startTask','createConnection','checkConnection'}:c.add(500002)
    return sorted(c|set(o['extra']))

spec={'openapi':'3.1.0','info':{'title':'控制面 API 目标接口协议','version':'1.0.10-review','description':'目标契约：总体V3.5；不代表现有Mock或真实领域已实现。旧版独立。'},'servers':[{'url':PREFIX}],'security':[{'bearerAuth':[]}],'paths':{},'components':{'securitySchemes':{'bearerAuth':{'type':'http','scheme':'bearer'}},'schemas':SCHEMAS}}
HEADERS={'X-Request-ID':{'schema':TYPES['id'],'required':True,'description':'响应请求追踪号'},'Cache-Control':{'schema':{'const':'no-store'},'required':True}}
# 405 concerns an undeclared HTTP method, not a response of a declared operation.
spec['x-method-not-allowed']={'status':405,'scope':'matched path, unsupported method; before business dispatch','body':'none','headers':{**copy.deepcopy(HEADERS),'Allow':{'required':True,'schema':{'type':'string','minLength':1},'description':'Actual supported methods, including HEAD if supported by GET'}},'platform-standard-section':'接口与事件设计规范 §2.1','description':'Gateway and control-plane routing must preserve these HTTP semantics; unknown paths are not 405. No numeric business code is registered.'}
spec['x-path-policy']={'non-canonical':{'status':400,'code':400003},'unknown':{'status':404,'code':404001},'redirect':False,'normalize-after-authorization':False,'shared-gateway-and-bff':True,'description':'Do not rewrite case, trailing slash, repeated separators, dot segments or encoded delimiters; decode identifiers once.'}
HEADER_DOC={
'X-Governance-Revision':('不透明修订 ID','写成功必填；详情仅有编辑/移交权时必填','无','资源域治理修订；不是 HTTP ETag'),
'If-Governance-Revision':('不透明修订 ID','编辑资源或办理移交必填','无','与资源域当前修订原子比较；缺失400002，不匹配412001'),
'Authorization':('Bearer <access_token>','认证后必填','无','可信身份及受众；仅公开环境接口不需要'),
'Content-Type':('application/json','有Body必填','无','JSON请求'),
'Idempotency-Key':('16–128字符、ASCII','写必填','无','原域持久幂等，建议至少7天，未决不得淘汰'),
'If-Match':('强ETag，带双引号','修改必填','无','不传400002，版本不符412001'),
'traceparent':('W3C Trace Context','请求可选','可信入口创建或接续','可信上游合法上下文可接续；桌面、自报或无效上下文不作父链，由可信入口重建；不是权限或幂等依据'),
'X-Request-ID':('字符串','响应必填','由可信入口产生','请求级排障索引，不是技术 Trace ID 或业务审计链 ID'),
'Cache-Control':('no-store','响应必填','无','禁止敏感响应缓存'),
'Location':('相对 /api/v2 路径','201/202必填','无','实际可读对象或操作'),
'ETag':('强ETag，带双引号','成功必填','无','当前权威版本'),
'X-Operation-ID':('不透明ID','写失败且已分配、获准可见时必填','否则省略','按原ID核对，不进入失败data'),
'Retry-After':('整数秒','429/503可选','未知则省略','仅可确认恢复时间时提供')}
def htable(names):
    return '| Header | 线上格式 | 必填性 | 缺省行为 | 用途 |\n|---|---|---|---|---|---|\n'+''.join('| `'+n+'` | '+' | '.join(HEADER_DOC[n])+' |\n' for n in names) if names else '无。\n'

def concretize(path, values):
    return re.sub(r'\{([^}]+)\}',lambda m:str(values.get(m.group(1),m.group(1)+'_001')),path)

sections={}
# Same fixed TASK scenario as the governance and authority-side review contracts.
TASK_BASE={'id':'runtime_config_001','version_id':'runtime_config_v1','digest':'sha256:'+'c'*64}
TASK_EFFECTIVE={'id':'effective_config_001','version_id':'effective_config_v1','digest':'sha256:'+'f'*64}
TASK_MATERIAL={'id':'material_001','version_id':'material_v1','digest':'sha256:'+'d'*64}
TASK_FIXTURE={'kind':'OPEN_TASK','project_ref':'project_001','instruction':'整理已授权的材料','material_refs':[TASK_MATERIAL],'execution_mode':'LOCAL','runtime_config_ref':TASK_BASE,'runtime_resources':[{'kind':'MCP','resource_ref':{'id':'res_orders','version_id':'ver_001','digest':'sha256:'+'a'*64},'tool_keys':['orders.read']}]}
for i,o in enumerate(OPS,1):
    path=o['path']; method=o['method']; code=str(o['status']); name=o['name']; data_schema={'$ref':'#/components/schemas/'+o['out']}
    result=example(data_schema)
    if name in {'getWorkflowDraft','getWorkflowVersion'}: result['dsl']=workflow_dsl_example
    if name=='createDefinition': result['draft']['dsl']=workflow_dsl_example
    if name=='getApprovalInputs':
        result.update(approval_id='approval_id_001', object_id='binding_id_001', resource_id='resource_id_001',
                      scope={'resource_id': 'resource_id_001', 'environment_ref': 'test'})
        result['plan'].update(binding_id=result['object_id'],environment_ref='test',input_digest=result['input_digest'])
    if name in {'listRoleBindings', 'listGrants', 'createRoleBinding', 'getRoleBinding', 'revokeRoleBinding', 'fulfillAccess'}:
        subject = result['items'][0] if name.startswith('list') else result
        subject['subject_kind'] = 'EMPLOYEE'
    if name in {'getOperation','listOperations','reconcileOperation'}:
        operation=result['items'][0] if name=='listOperations' else result
        operation.update(status='QUEUED',consumption_ref='consumption_001')
    if name in {'createResource','getResource','editResource','fulfillTransfer'}:
        result.update(key='key_001', owner_ref='owner_ref_001', origin_ref='origin_ref_001', risk_level='LOW', active_version_id=None, access_state='NOT_AUTHORIZED', compatibility='UNKNOWN', runtime_refs=[], allowed_actions=['resource.read','resource.edit'])
        if name=='editResource': result['name']='新示例名称'
        if name=='fulfillTransfer': result['owner_ref']='new_owner_ref_001'
    if name=='transferResource':
        result.update(id='approval_001',object_id='resource_id_001',object_version='gov_rev_001',action='resource.transfer',status='PENDING',allowed_actions=['approval.read'])
    if name in {'listResources','listProjectServices'}:
        result['items'][0].update(access_state='REQUESTABLE',compatibility='UNKNOWN',runtime_refs=[],allowed_actions=['resource.access.request'])
        if name=='listProjectServices': result['items'][0]['kind']='SERVICE'
        result['next_cursor']=None
    if name in {'blockBinding','getBinding'}:
        result.update(generation=2,blocked=True,block_id='block_001',enforcement_status='PENDING_CONFIRMATION')
    if name in {'createBinding','listBindings'}:
        binding=result if name=='createBinding' else result['items'][0]
        binding.update(id='binding_id_001',blocked=False,block_id=None,enforcement_status='NOT_BLOCKED')
    if name in {'listBindingVersions','createBindingVersion','getBindingVersion','editBindingVersion'}:
        version=result['items'][0] if name=='listBindingVersions' else result
        version.update(id='binding_version_id_001',binding_id='binding_id_001',state='DRAFT')
    if name=='listQuotaAccounts':
        result['items'][0].update(id='account_id_001',scope={'project_ref':'project_001','environment_ref':'test'},subject_ref='employee_001',unit='TOKEN',period_start='2026-12-20T00:00:00Z',period_end='2026-12-21T00:00:00Z',limit='1000')
    if name=='requestQuotaChange':
        result.update({'id': 'approval_quota_001',
         'object_id': 'account_id_001',
         'object_version': 'quota_config_001',
         'input_digest': 'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
         'action': 'quota.change',
         'status': 'PENDING',
         'expires_at': '2026-12-21T00:00:00Z',
         'allowed_actions': ['approval.read']})
    if name=='fulfillQuotaChange':
        result.update(account_id='account_id_001',unit='TOKEN',limit='1200',settled='30',reserved='100',remaining='1070',as_of='2026-12-20T04:02:00Z',config_revision='quota_config_002')
    if name in {'listConnections','createConnection','getConnection','editConnection'}:
        c=result['items'][0] if name=='listConnections' else result
        c.update(id='connection_id_001',environment_ref='test',provider='GIT',endpoint='https://git.example.invalid/api',purpose='测试环境只读仓库与评审事实',enabled=name!='editConnection')
    if name=='listPipelineCandidates':
        result['items'][0].update(id='pipeline_ref_001',name='测试部署流水线',available=True,ambiguous=False)
    if name=='getReviewContext':
        result.update(evidence=[{'kind':'COMMIT','ref':'commit_'+'f'*40,'digest':'sha256:'+'a'*64}],required_checks=['review_required','test_required'],as_of='2026-12-20T04:02:00Z')
    if name=='checkConnection':result.update(status='AVAILABLE',checked_at='2026-12-20T04:02:00Z',code=0)
    if name == 'getFlow':
        result.update(status='WAITING_MATERIAL_CONFIRMATION', review_draft=example({'$ref':'#/components/schemas/ReviewDraft'}))
    if name in {'confirmMaterials','resubmitFlow'}:
        result['current_approval']['status']='PENDING'
    if name in {'previewTask','previewPlan'}:
        result['preview_digest']='sha256:'+'b'*64
    if name=='previewTask':
        result.update(input=copy.deepcopy(TASK_FIXTURE),effective_runtime_config_ref=TASK_EFFECTIVE,budget={'status':'AVAILABLE','estimated_units':'10','unit':'TOKEN'},missing_permissions=[],blocking_issues=[],allowed_execution_modes=['LOCAL'],expected_outputs=['摘要'],expires_at='2026-12-20T04:10:00Z')
    if name=='delegateHarness':
        result.update(delegation_ref='delegation_model_001',audience='model-gateway-test',environment_ref='test',expires_at='2026-12-20T04:10:00Z',model_refs=[{'id':'logical_model_001','version_id':'model_v3','digest':'sha256:'+'d'*64}])
    if o['out']=='Task' and result['kind'] in {'OPEN_TASK','REQUIREMENT','DEVELOPMENT'}:
        result['runtime_config_ref']=example(type_schema('RuntimeConfigRef'))
    if o['out']=='TaskList':
        for task in result['items']:
            task['artifact_refs'] = []
            if task['kind'] in {'OPEN_TASK','REQUIREMENT','DEVELOPMENT'}:
                task['runtime_config_ref']=example(type_schema('RuntimeConfigRef'))
    pnames=re.findall(r'\{([^}]+)\}',path); path_vals={n:n+'_001' for n in pnames}
    if name in {'getTask','claimTask','getClaim','renewClaim','recordClaimEvent','completeClaim','listTaskEvents'}:
        path_vals['task_id']='task_001'
        if 'claim_id' in path_vals:path_vals['claim_id']='claim_001'
    if name == 'continueTask':
        # 待联签样例明确区分父任务与新根，不能把原根重试当作续改。
        path_vals['task_id'] = 'task_001'
        result.update(task_id='task_002', operation_id='operation_001')
    if name=='getTaskOperation':path_vals['operation_id']='operation_001'
    if name=='getAuditTrace': path_vals['trace_id']='audit_chain_001'
    # Object identity in examples corresponds to the path if the response describes its last path object.
    if method=='GET' and 'id' in result and pnames:result['id']=path_vals[pnames[-1]]
    if name == 'getTemplateVersion':
        result.update(id=path_vals['template_id'], version_id=path_vals['version_id'])
    # Reconcile/cancel results are source objects, not the command identity.
    if 'id' in result and pnames and o['status']==200 and method!='GET': result['id']=path_vals[pnames[0]]
    if name in {'getTask','recordClaimEvent','completeClaim'}:
        result.update(id='task_001',attempt_id='attempt_001',operation_id='operation_001',project_ref='project_001',runtime_profile='MODEL',runtime_config_ref=TASK_EFFECTIVE,material_refs=[TASK_MATERIAL],artifact_refs=[],snapshot_sequence=1,updated_at='2026-12-20T04:02:00Z')
        if name=='recordClaimEvent':result.update(status='RUNNING',snapshot_sequence=2)
        if name=='completeClaim':result.update(status='SUCCEEDED',snapshot_sequence=3,artifact_refs=[example(type_schema('Ref'))])
    if name in {'claimTask','getClaim','renewClaim'}:
        result.update(claim_id='claim_001',task_id='task_001',attempt_id='attempt_001',epoch=1,expires_at='2026-12-20T04:10:00Z',delegation_ref='delegation_001')
    if name=='getTaskOperation':result.update(id='operation_001',task_id='task_001',updated_at='2026-12-20T04:02:00Z')
    if name=='listTaskEvents':result['items'][0].update(task_id='task_001',attempt_id='attempt_001',sequence=2,occurred_at='2026-12-20T04:02:00Z')
    if name in {'getUsage','listUsage'}:
        usage=result if name=='getUsage' else result['items'][0]
        usage.update(invocation_id=path_vals.get('invocation_id','invocation_id_001'),employee_id='employee_001',execution_subject_ref='device_001',task_id='task_001',project_ref='project_001',resource_id='res_model',model_ref='logical_model_001',environment_ref='test',unit='TOKEN',state='UNKNOWN',reserved='100',settled=None,occurred_at='2026-12-20T04:02:00Z')
        if name=='listUsage': result['next_cursor']=None
        if name=='getUsage':
            usage['channel'] = 'HARNESS'
            usage['measurement'] = {'resource_version_id': 'model_v3',
             'provider_ref': None,
             'price_version': 'price_001',
             'org_ref': None,
             'session_id': None,
             'workflow_run_id': None,
             'node_id': None,
             'receipt_ref': None,
             'ledger_ref': None,
             'latency_ms': None,
             'result_status': 'UNKNOWN',
             'token_state': 'UNKNOWN',
             'tokens': None,
             'cost_state': 'UNKNOWN',
             'costs': []}
    if name=='getUsageSummary': result.update(unit='TOKEN',settled='0',reserved='100',unknown_count=1,as_of='2026-12-20T04:02:00Z')
    if name=='getQuotaBalance': result.update(account_id=path_vals['account_id'],unit='TOKEN',limit='1000',settled='0',reserved='100',remaining='900',config_revision='quota_config_001',as_of='2026-12-20T04:02:00Z')
    if name in {'listAudit','getAuditTrace'}:
        result['items'][0].update(trace_id=path_vals.get('trace_id','audit_chain_001'),id='audit_event_001',action='usage.reserve',object_id='invocation_id_001',actor_ref='gateway_001',outcome='INTENT')
        result['next_cursor']=None
    if name in {'createResourceVersion','getResourceVersion','editResourceVersion','submitResourceVersion'}:
        result['resource_id']=path_vals['resource_id']
        result['id']=path_vals.get('version_id','version_id_001')
        result['state']='SEALED' if name=='submitResourceVersion' else 'DRAFT'
    if name=='cancelTask':
        result.update(id=path_vals['task_id'], status='RECONCILING', stage='CANCEL_REQUESTED', artifact_refs=[])
    if name=='listResourceVersions':
        for version in result['items']:
            version['resource_id']=path_vals['resource_id']
    is_workflow_path=path.startswith(('/workflow-definitions','/workflow-definition-operations'))
    if is_workflow_path:
        uuid_values={'workflow_id':TYPES['workflowUUID']['example'],'version_id':'20000000-0000-4000-8000-000000000001','operation_id':'30000000-0000-4000-8000-000000000001'}
        path_vals.update({k:uuid_values[k] for k in pnames})
        if name=='createDefinition': result['operation_id']=uuid_values['operation_id']
        if name=='createWorkflowVersion': result['version'].update(workflow_id=uuid_values['workflow_id'],version_id=uuid_values['version_id']); result['operation_id']=uuid_values['operation_id']
        if name=='getWorkflowVersion': result.update(workflow_id=uuid_values['workflow_id'],version_id=uuid_values['version_id'])
        if name=='listWorkflowVersions': result['items'][0].update(workflow_id=uuid_values['workflow_id'],version_id=uuid_values['version_id'])
        if name in {'submitWorkflowPublication','replaceWorkflowDraft','getWorkflowDefinitionOperation'}: result['operation_id']=uuid_values['operation_id']
        if name=='getWorkflowDefinitionOperation': result.update(kind='PUBLISH',state='CONFIRMED',workflow_id=uuid_values['workflow_id'],version_id=uuid_values['version_id'],downstream_ref='operation_001')
    params=[{'name':n,'in':'path','required':True,'schema':TYPES['workflowUUID' if is_workflow_path else 'id']} for n in pnames]
    if name=='getUsage':
        params[0]['schema'] = {'allOf':[TYPES['id']], 'not':{'enum':['.','..']}}
    params.append({'name':'traceparent','in':'header','required':False,'schema':{'type':'string'},'description':HEADER_DOC['traceparent'][3]})
    qobj=obj(o['query']); qvalues={}
    if name=='getReviewContext':
        qobj['properties']['commit_sha']={**qobj['properties']['commit_sha'],'pattern':'^(?:[a-f0-9]{40}|[a-f0-9]{64})$','example':'f'*40,'description':'源支持的完整十六进制提交SHA；省略则读取权威评审基准，不猜测分支。'}
    for n,s in qobj['properties'].items():
        req=n in qobj['required']; params.append({'name':n,'in':'query','required':req,'schema':s})
        if req or n=='limit':qvalues[n]=example(s,n)
    if 'from' in qvalues and 'to' in qvalues:qvalues['to']='2026-12-20T12:00:00Z'
    if name=='getUsageSummary': qvalues['unit']='TOKEN'
    if name=='getReviewContext': qvalues['commit_sha']='f'*40; result['resource_id']=path_vals['resource_id']
    req_names=['traceparent'] if o['public'] else ['Authorization','traceparent']
    request_headers={} if o['public'] else {'Authorization':'Bearer <example_access_token>'}
    if o['body'] is not None: req_names.append('Content-Type'); request_headers['Content-Type']='application/json'
    if o['write']:
        req_names.append('Idempotency-Key'); request_headers['Idempotency-Key']=TYPES['key']['example']; params.append({'name':'Idempotency-Key','in':'header','required':True,'schema':TYPES['key']})
    tag_schema = TYPES['etag'] if not is_workflow_path else {
        'type':'string','pattern':r'^"[!#-+\--~]+"$','maxLength':160,'example':'"rev-1"'}
    if o['match']:
        req_names.append('If-Match'); request_headers['If-Match']=tag_schema['example']; params.append({'name':'If-Match','in':'header','required':True,'schema':tag_schema})
    sh=copy.deepcopy(HEADERS); rsp_headers={'X-Request-ID':'req_001','Cache-Control':'no-store','Content-Type':'application/json'}; hdr_names=list(HEADERS)
    if o['loc']:
        loc_values={**path_vals,**result}
        if name=='createDefinition': loc_values['workflow_id']=result['draft']['workflow_id']
        if name=='createWorkflowVersion': loc_values['version_id']=result['version']['version_id']
        last=re.findall(r'\{([^}]+)\}',o['loc'])[-1]
        if o['status']==201 and last not in result and 'id' in result:
            loc_values[last]=result['id']
        location=PREFIX+concretize(o['loc'],loc_values)
        sh['Location']={'required':True,'schema':{'type':'string','pattern':'^/api/v2/'}}
        rsp_headers['Location']=location;hdr_names.append('Location')
    if name in GOVERNANCE_WRITE:
        header='If-Governance-Revision'
        req_names.append(header); request_headers[header]='gov_rev_001'
        params.append({'name':header,'in':'header','required':True,'schema':TYPES['id'],'description':HEADER_DOC[header][3]})
    if name in GOVERNANCE_READ:
        header='X-Governance-Revision'
        sh[header]={'required':name!='getResource','schema':TYPES['id'],'description':HEADER_DOC[header][3]+'；详情仅在可编辑或移交时返回。'}
        rsp_headers[header]='gov_rev_001' if method=='GET' else 'gov_rev_002'; hdr_names.append(header)
    if o['etag']:
        sh['ETag']={'required':True,'schema':tag_schema};rsp_headers['ETag']=tag_schema['example'];hdr_names.append('ETag')
    succ={'type':'object','required':['code','message','data'],'additionalProperties':False,'properties':{'code':{'type':'integer','const':0},'message':{'type':'string','const':'success'},'data':data_schema}}
    if name == 'submitResourceVersion':
        succ['properties']['data'] = {'allOf': [data_schema, {'properties': {'state': {'const': 'SEALED'}}}]}
    if name == 'blockBinding':
        succ['properties']['data'] = {'allOf': [data_schema, {'properties': {'blocked': {'const': True}}}]}
    # 仅普通受理固定为排队；不改变调试等其他操作共用的枚举。
    if name in {'startTask', 'continueTask'}:
        data_schema = copy.deepcopy(deref(data_schema))
        data_schema['properties']['status'] = {'type': 'string', 'const': 'QUEUED'}
        succ['properties']['data'] = data_schema
    if name in {'recordClaimEvent', 'completeClaim'}:
        # 结果已处理但证据不齐时只能待核对，不返回普通执行中的快照。
        states = ({'enum': ['RECONCILING', 'SUCCEEDED', 'FAILED', 'CANCELLED']}
                  if name == 'completeClaim' else {'not': {'const': 'QUEUED'}})
        succ['properties']['data'] = {'allOf': [data_schema, {'properties': {
            'attempt_id': TYPES['id'], 'execution_mode': {'const': 'LOCAL'}, 'status': states,
        }}]}
    # 发起信息是员工读取投影，不改变模板定义或34的写入结构。
    if name == 'getTemplateVersion':
        data_schema = copy.deepcopy(deref(data_schema))
        data_schema['properties']['launch'] = type_schema('TemplateLaunch')
        succ['properties']['data'] = data_schema
    # 意见只在详情按权限披露，不能通过共用 Approval 泄漏给列表和写回执。
    if name == 'getApproval':
        data_schema = copy.deepcopy(deref(data_schema))
        data_schema['properties']['return_reason'] = {
            **TYPES['text'], 'description': '待联签。仅 RETURNED 且原意见获准读取时返回；其他情况省略。',
        }
        data_schema['allOf'] = [{
            'if': {'required': ['return_reason']},
            'then': {'properties': {'status': {'const': 'RETURNED'}}},
        }]
        succ['properties']['data'] = data_schema
    # 只收紧核对和决议的成功投影，普通查询仍可返回未派发或待审快照。
    if name == 'reconcileDispatch':
        succ['properties']['data'] = {'allOf': [data_schema, {'properties': {
            'dispatch_status': {'enum': ['PENDING', 'DISPATCHED', 'RECONCILING']},
            'dispatch_operation_id': TYPES['id'],
        }}]}
    if name == 'decideApproval':
        succ['properties']['data'] = {'allOf': [data_schema, {
            'properties': {'status': {'enum': ['APPROVED', 'RETURNED', 'PENDING']}},
            'if': {'properties': {'action': {'enum': ['resource.transfer', 'workflow.material.confirm']}}},
            'then': {'properties': {'status': {'enum': ['APPROVED', 'RETURNED']}}},
        }]}
    if name == 'cancelTask':
        succ['properties']['data'] = {'allOf': [data_schema, {
            'properties': {'status': {'enum': CANCEL_RESPONSE_STATES}},
        }]}
    responses={code:{'description':{200:'当前业务事实',201:'已创建权威对象',202:'持久受理，不代表最终成功'}[o['status']],'headers':sh,'content':{'application/json':{'schema':succ,'example':envelope(result)}}}}
    codes=error_codes(o)
    for status in sorted({c//1000 for c in codes}):
        allowed=[c for c in codes if c//1000==status]
        eh=copy.deepcopy(HEADERS)
        if status==401:
            eh['WWW-Authenticate']={'required':True,'schema':{'type':'string','pattern':r'^Bearer(?:[ \t]+[^\r\n]+)?$'},'example':'Bearer','description':'Bearer challenge; omit error when credentials are absent; invalid_token may be included when the token is confirmed invalid or expired.'}
        if o['write']:eh['X-Operation-ID']={'required':False,'schema':TYPES['id'],'description':'仅已分配且允许可见的原操作ID'}
        if status in {429,503}:eh['Retry-After']={'required':False,'schema':{'type':'integer','minimum':0}}
        es=copy.deepcopy(SCHEMAS['Error']);es['properties']['code']['enum']=allowed
        responses[str(status)]={'description':'；'.join(str(c)+': '+ERRORS[c][0] for c in allowed),'headers':eh,'content':{'application/json':{'schema':es,'examples':{str(c):{'value':failure(c)} for c in allowed}}}}
    operation={'operationId':name,'tags':[o['group']],'summary':name,'description':o['note'] or '按权威域及当前数据权限读取/办理。','parameters':params,'responses':responses,'x-authority':o['owner'],'x-permission-action':o['action'],'x-ui-pages':o['pages'].split(',') if o['pages'] else [],'x-sequences':o['seq'].split(',') if o['seq'] else [],'x-implementation-status':'TARGET_DOWNSTREAM_GAP' if o['gap'] else 'TARGET_ADAPTER_VERIFICATION','x-deadline-ms-proposed':10000,'x-body-max-bytes-proposed':65536}
    if o['public']:operation['security']=[]
    if name == 'listPipelineCandidates':
        operation['deprecated'] = True
    composite_owners = {
        'getEnvironment': ['dashu-control-plane', 'dashu-integration'],
        'getMe': ['dashu-identity', 'dashu-authz'],
        'delegateHarness': ['dashu-identity', 'dashu-authz'],
        'getOverview': ['dashu-resource', 'dashu-approval', 'dashu-delivery'],
        'listTaskMaterials': ['dashu-knowledge', 'dashu-artifact', 'dashu-task'],
    }
    if name in composite_owners:
        operation['x-target-domain-owners'] = composite_owners[name]
        operation['x-target-deployment-units'] = list(dict.fromkeys(
            DOMAIN_DEPLOYMENT_UNITS[owner] for owner in composite_owners[name]
        ))
    if name in DOMAIN_SERVICE_ROUTES:
        service, private_route = DOMAIN_SERVICE_ROUTES[name]
        method, private_path = private_route.split(' ', 1)
        operation['x-target-domain-service'] = service
        operation['x-target-deployment-unit'] = DOMAIN_DEPLOYMENT_UNITS[service]
        operation['x-target-private-operation'] = method + ' /internal/v1' + private_path
    if name == 'listTaskEvents':
        operation['x-request-query-requirements'] = TASK_EVENT_QUERY_RULE
    if o['write']:operation['x-idempotency-retention-proposed']={'minimum-seconds':604800,'starts-at':'first durable acceptance','cover-maximum-retry-window':True,'retain-unresolved':True,'owner-confirmation-required':True,'unknown-or-expired-client-window':'query original operation or manual reconciliation; no automatic replay or new key'}
    if name=='issueArtifactTicket':
        operation['x-ticket-lifecycle']={'authority':'artifact domain','read-authorization':'online current authorization on every read, HEAD, range and retry; fail closed','binding':['subject','audience','tenant','environment','device','project','artifact','version','digest','action'],'ttl-seconds-proposed-max':300,'ttl-owner-confirmation-required':True,'same-key-valid':'return original ticket and expiry after reauthorization','same-key-expired':{'http-status':409,'code':409001,'data':None},'same-key-different-input':409002,'new-ticket':'new key only after confirmed expiry and current authorization; never infer expiry from 409001 or message alone','direct-storage-bypass':False}
    request_example=None
    if o['body'] is not None:
        b=obj(o['body']); request_example=example(b)
        if name == 'continueTask':
            b['properties']['artifact_refs']['minItems'] = 1
        if name in {'renewClaim', 'completeClaim'}:
            b['properties']['epoch']['minimum'] = 1
        if name == 'completeClaim':
            b['properties']['failure_code'] = async_code_schema
            b['allOf'] = [{
                'if': {'properties': {'outcome': {'const': 'FAILED'}}},
                'then': {'required': ['failure_code']},
                # 与顶层整数约束互斥；非失败结果只能省略该字段。
                'else': {'properties': {'failure_code': {'type': 'null'}}},
            }]
            request_example.pop('failure_code', None)
        if name == 'submitWorkflowPublication':
            b['properties']['release_target_ref']['example'] = 'wrt_001'
            request_example['release_target_ref'] = 'wrt_001'
        if name=='replaceWorkflowDraft': request_example['dsl']=workflow_dsl_example
        if name=='createDefinition': request_example['initial_dsl']={k:v for k,v in workflow_dsl_example.items() if k!='workflow_id'}
        if name=='delegateHarness':
            request_example['context']=example(type_schema('TaskRuntimeContext'))
            request_example['target']['runtime_config_ref']={'id':'effective_config_001','version_id':'effective_config_v1','digest':'sha256:'+'f'*64}
            result['context']=copy.deepcopy(request_example['context'])
            result['target']=copy.deepcopy(request_example['target'])
        if name=='previewTask':request_example['input']=copy.deepcopy(TASK_FIXTURE)
        if name in {'startTask','continueTask'}:request_example['submission']['input']=copy.deepcopy(TASK_FIXTURE)
        if name in {'startTask','continueTask','submitPlan'}:
            request_example['submission']['preview_digest']='sha256:'+'b'*64
        if name=='requestQuotaChange':
            b['properties']['period_end'] = {**b['properties']['period_end'], 'example': '2026-12-20T12:00:00Z'}
            b['x-business-invariants'] = ['按 UTC 实际时点比较，period_start 必须早于 period_end；相等及倒序均拒绝。']
            b['allOf'] = [{'if': {'required': ['account_id']}, 'then': {'required': ['baseline_config_revision']}},
             {'if': {'required': ['baseline_config_revision']}, 'then': {'required': ['account_id']}}]
            request_example.update(account_id='account_id_001',baseline_config_revision='quota_config_001',scope={'project_ref':'project_001','environment_ref':'test'},subject_ref='employee_001',unit='TOKEN',period_start='2026-12-20T00:00:00Z',period_end='2026-12-21T00:00:00Z',absolute_limit='1200')
        if name in {'createRoleBinding', 'requestAccess'}: request_example['subject_kind'] = 'EMPLOYEE'
        if name=='editResource': request_example={'name':'新示例名称'}
        if name=='editRole':request_example={'name':'新角色名称'}
        if name=='createConnection':request_example.update(environment_ref='test',provider='GIT',endpoint='https://git.example.invalid/api',purpose='测试环境只读仓库与评审事实',credential_ref='managed_credential_001')
        if name=='editConnection':request_example={'enabled':False}
        if method=='PATCH':b['minProperties']=1
        operation['requestBody']={'required':True,'content':{'application/json':{'schema':b,'example':request_example}}}
    if name == 'issueArtifactTicket':
        # 示例回执须从同一请求取坐标，不能用通用 Ref 的占位 ID。
        result['artifact'] = {'id': path_vals['artifact_id'], 'version_id': request_example['version_id'],
                              'digest': request_example['digest']}
        operation['description'] += ' 成功回执的 artifact.id、version_id、digest 必须与请求路径及正文逐项一致；矛盾回执返回 502001。'
    if name == 'reconcileDispatch':
        result.update(status='RECONCILING', dispatch_status='RECONCILING',
                      dispatch_operation_id=request_example['operation_id'])
        operation['description'] += ' 核对只读原派发事实，不创建新派发。未确认保留 RECONCILING；成功回执必须保留原 operation_id，不得返回 NOT_STARTED。'
    if name == 'decideApproval':
        result.update(action='resource.transfer', status='APPROVED', allowed_actions=['approval.read'],
                      object_version=request_example['object_version'], input_digest=request_example['input_digest'])
        operation['description'] += (' 回执 action 表示业务动作，不是决议动词。RETURN 返回 RETURNED；'
            '资源审批首个有效 APPROVE 返回 APPROVED。其他类型仅在权威策略仍需后续决议时可返回 PENDING，'
            '按原审批 ID 调用 77 查询，不重复提交或放行。版本和摘要必须与请求一致。')
    if name in {'claimTask', 'getClaim', 'renewClaim', 'recordClaimEvent', 'completeClaim',
                'getTemplateVersion', 'getTodo', 'listTodos', 'continueTask', 'getTaskOperation'}:
        operation['description'] += ' 回执须关联原对象、版本或领取坐标；矛盾回执返回502001。'
    if name == 'getApproval':
        operation['description'] += ' 待联签：仅获准读取原退回决议时返回 return_reason；重提后按旧审批 ID 独立验权。'
    if name in {'getFlow', 'reconcileDispatch', 'getBinding', 'blockBinding', 'getApproval', 'decideApproval'}:
        operation['description'] += ' 回执 id 必须等于路径对象 ID；坐标或决议不符返回 502001，不透出成功数据或 ETag。'
    spec['paths'].setdefault(path,{})[method.lower()]=operation
    label=f'### {i:02d}. {name} · `{method} {PREFIX}{path}`\n\n'
    label+=f'权威：{o["owner"]}；调用者：'+('未登录桌面（公开最小元数据）' if o['public'] else '已认证桌面，当前主体与对象/动作/项目/环境/数据权限')+f'；动作：`{o["action"]}`；页面：{o["pages"] or "—"}；时序：{o["seq"] or "—"}；状态：'+('目标·下游缺口待补' if o['gap'] else '目标·适配核验待完成')+'。\n\n'
    if name in {'listTaskArtifacts', 'getArtifact', 'issueArtifactTicket', 'submitResourceVersion',
                'getFlow', 'reconcileDispatch', 'getBinding', 'blockBinding', 'getApproval', 'decideApproval'}:
        label += operation['description'] + '\n\n'
    label+='**Request Headers**\n\n'+htable(req_names)+'\n**Path**\n\n'+(TABLE+''.join(row(n,TYPES['id'],True) for n in pnames) if pnames else '无。\n')+'\n**Query**\n\n'+(TABLE+fields(qobj) if o['query'] else '无。\n')+'\n**Body**\n\n'+(TABLE+fields(b) if o['body'] is not None else '不发送 Body。\n')
    documented_success = dict(succ, properties=dict(succ['properties'], data=data_schema))
    documented_data = data_schema
    if name == 'getApprovalInputs':
        label += '**审批输入分支**（移交及B2待联签）\n\n'
        for branch in SCHEMAS['ApprovalInputs']['oneOf']:
            label += deref(branch)['description'] + '\n\n' + TABLE + fields(branch) + '\n'
    if name in {'recordClaimEvent', 'completeClaim'}:
        documented_data = copy.deepcopy(deref(data_schema))
        documented_data['properties']['attempt_id'] = TYPES['id']
        documented_data['properties']['execution_mode'] = {'type': 'string', 'const': 'LOCAL'}
        documented_data['properties']['status']['enum'].remove('QUEUED')
        if name == 'completeClaim':
            documented_data['properties']['status']['enum'] = ['RECONCILING', 'SUCCEEDED', 'FAILED', 'CANCELLED']
    if name == 'submitResourceVersion':
        documented_data = copy.deepcopy(deref(data_schema))
        documented_data['properties']['state'] = {'type': 'string', 'const': 'SEALED'}
    label+=f'\n**Response Headers（HTTP {code}）**\n\n'+htable(hdr_names)+'\n**Response Body**\n\n'+TABLE+fields(documented_success)+f'\n`data` 类型 `{o["out"]}`：\n\n'+TABLE+fields(documented_data)
    label+='\n**错误响应**：每项返回实际HTTP状态、三字段JSON及通用响应头；写结果未知时按条件返回X-Operation-ID，429/503可附Retry-After。\n\n| HTTP | code | 触发条件 | 调用方动作 |\n|---|---|---|---|\n'+''.join(f'| {c//1000} | {c} | {ERRORS[c][0]} | {ERRORS[c][1]} |\n' for c in codes)
    label+='\n**行为与限制**：'+('有副作用，由权威域持久幂等；' if o['write'] else '无写业务副作用；幂等键不适用；')+('必须携带强If-Match；' if o['match'] else '条件修改头不适用；')+('分页按共同游标规则；' if 'cursor' in qobj['properties'] else '不提供列表分页；')+'总截止10秒、请求64 KiB为待确认开发基线，Cache-Control no-store。'+(o['note'] or '按源系统授权和实际状态返回，禁止控制面保存权威副本。')+'\n\n**示例**\n\n'
    request_path=PREFIX+concretize(path,path_vals)
    if qvalues:
        from urllib.parse import urlencode
        request_path+='?'+urlencode(qvalues)
    req=f'{method} {request_path} HTTP/1.1\n'+'\n'.join(k+': '+v for k,v in request_headers.items())
    if request_example is not None:req+='\n\n'+js(request_example)
    response=f'HTTP/1.1 {code}\n'+'\n'.join(k+': '+v for k,v in rsp_headers.items())+'\n\n'+js(envelope(result))
    error=409002 if o['write'] else (403001 if not o['public'] else 503003)
    fail=f'HTTP/1.1 {error//1000}\nContent-Type: application/json\nX-Request-ID: req_002\nCache-Control: no-store\n\n'+js(failure(error))
    label+='```http\n'+req+'\n\n'+response+'\n\n'+fail+'\n```\n\n'
    sections.setdefault(o['group'],[]).append(label)

# Validate every operation and example without depending on a network validator.
def validate(s,v,path=''):
    s=deref(s)
    if 'oneOf' in s:
        matches=0
        for x in s['oneOf']:
            try:validate(x,v,path);matches+=1
            except AssertionError:pass
        assert matches==1,path+' oneOf';return
    if 'anyOf' in s:
        for x in s['anyOf']:
            try:validate(x,v,path);return
            except AssertionError:pass
        raise AssertionError(path+' anyOf')
    for sub in s.get('allOf',[]): validate(sub,v,path)
    if 'if' in s:
        try: validate(s['if'],v,path)
        except AssertionError: branch='else'
        else: branch='then'
        if branch in s: validate(s[branch],v,path)
    if 'not' in s:
        try: validate(s['not'],v,path)
        except AssertionError: pass
        else: raise AssertionError(path+' not')
    if 'const' in s:assert v==s['const'],path
    if 'enum' in s:assert v in s['enum'],path
    t=s.get('type')
    if t=='object' or 'properties' in s or 'required' in s:
        assert isinstance(v,dict),path
        assert set(s.get('required',[]))<=v.keys(),path
        assert not s.get('additionalProperties') is False or set(v)<=set(s.get('properties',{})),path
        assert len(v)>=s.get('minProperties',0),path
        for k,x in v.items():
            child=s.get('properties',{}).get(k)
            if child is not None: validate(child,x,path+'.'+k)
        # Validate the two explicit conditional schemas as well as their base properties.
        if s is SCHEMAS['Delegation']:
            assert len(v['model_refs']) == (1 if v['target']['kind']=='MODEL_GATEWAY' else 0),path+' model scope'
        if s is SCHEMAS['Task']:
            profiles={'OPEN_TASK':{'MODEL'},'REQUIREMENT':{'MODEL'},'DEVELOPMENT':{'MODEL','NO_MODEL'},'WORKFLOW':{'TEMPLATE_NODES','NO_MODEL'}}
            assert v['runtime_profile'] in profiles[v['kind']],path+' runtime profile'
            assert (v['runtime_config_ref'] is not None)==(v['runtime_profile']=='MODEL'),path+' runtime config'
        if s is SCHEMAS['RuntimeResourceSelection']:
            assert bool(v['tool_keys'])==(v['kind']=='MCP'),path+' tool scope'
    if t=='array' or 'items' in s or 'minItems' in s or 'maxItems' in s:
        assert isinstance(v,list) and s.get('minItems',0)<=len(v)<=s.get('maxItems',100000),path
        if s.get('uniqueItems'):assert len({json.dumps(x,sort_keys=True) for x in v})==len(v),path+' uniqueItems'
        if 'items' in s:
            for x in v:validate(s['items'],x,path+'[]')
    if t=='string':
        assert isinstance(v,str),path
    if isinstance(v,str):
        assert s.get('minLength',0)<=len(v)<=s.get('maxLength',100000),path
        assert not s.get('pattern') or re.search(s['pattern'],v),path
    if t=='integer':assert type(v)==int and s.get('minimum',-10**20)<=v<=s.get('maximum',10**20),path
    if t=='boolean':assert type(v)==bool,path
    if t=='null':assert v is None,path

def refs(x):
    if isinstance(x,dict):
        if '$ref' in x:assert x['$ref'].split('/')[-1] in SCHEMAS,x['$ref']
        for v in x.values():refs(v)
    elif isinstance(x,list):
        for v in x:refs(v)
refs(spec)
assert len({o['name'] for o in OPS})==len(OPS)
assert sum(len(p) for p in spec['paths'].values())==len(OPS)
for o in OPS:
    d=spec['paths'][o['path']][o['method'].lower()]
    if 'requestBody' in d:
        b=d['requestBody']['content']['application/json'];validate(b['schema'],b['example'],o['name'])
    for status,r in d['responses'].items():
        b=r['content']['application/json']
        if 'example' in b:validate(b['schema'],b['example'],o['name']+' '+status)
        for ex in b.get('examples',{}).values():
            validate(b['schema'],ex['value'],o['name']+' '+status)
            assert ex['value']['code']//1000==int(status)
    if o['loc']:
        assert o['status'] in (201,202)
        # The target GET shares the canonical parameter names.
        assert 'get' in spec['paths'].get(o['loc'],{}),o['name']
        location=d['responses'][str(o['status'])]['headers']['Location']
        assert location['required'],o['name']
    assert sum(p['name']=='traceparent' and p['in']=='header' and not p['required'] for p in d['parameters'])==1,o['name']
    if o['status']==202:
        s=d['responses']['202']['content']['application/json']['schema']['properties']['data'];assert {'operation_id','status'}<=set(deref(s)['required'])
    if o['match']:
        # For subcommands, locate the nearest owning GET; ETag is required to read that object.
        parts=o['path'].split('/'); candidates=['/'.join(parts[:j]) for j in range(len(parts),1,-1)]
        if o['name']=='createWorkflowVersion': candidates.append(workflow_path)
        assert any('ETag' in spec['paths'].get(p,{}).get('get',{}).get('responses',{}).get('200',{}).get('headers',{}) for p in candidates),o['name']
    if o['name'] in GOVERNANCE_WRITE:
        assert '412' in d['responses'] and any(p['name']=='If-Governance-Revision' and p['required'] for p in d['parameters'])
        read=spec['paths']['/resources/{resource_id}']['get']['responses']['200']['headers']
        assert 'X-Governance-Revision' in read and not read['X-Governance-Revision']['required'] and 'ETag' not in read
assert {'preview_digest','continuation'} <= set(SCHEMAS['TaskPreview']['required'])
assert 'preview_digest' in SCHEMAS['PlanSubmission']['required']
assert '/workspace-links' not in spec['paths']
assert SCHEMAS['PublicationAccepted']['properties']['status']['enum']==['QUEUED']
# Model configuration and delegation are structural contracts, not prose-only constraints.
assert 'runtime_config_ref' in SCHEMAS['TaskInput']['required']
assert 'runtime_config_ref' in SCHEMAS['Task']['required']
assert SCHEMAS['RuntimeConfigRef']['required']==['id','version_id','digest']
assert len(OPS)==121 and len(spec['paths'])==103
runtime_op=spec['paths']['/runtime-delegations']['post']
runtime_body=runtime_op['requestBody']['content']['application/json']['schema']
assert runtime_op['x-implementation-status']=='TARGET_DOWNSTREAM_GAP'
assert {'context','target','execution_subject'}==set(runtime_body['required'])
assert 'token' not in SCHEMAS['Delegation']['properties']
assert 'api_key' not in SCHEMAS['Delegation']['properties']
valid_task=copy.deepcopy(runtime_op['requestBody']['content']['application/json']['example'])
valid_session=copy.deepcopy(valid_task);valid_session['context']=example(type_schema('InteractiveRuntimeContext'))
valid_mcp=copy.deepcopy(valid_session);valid_mcp['target']=example(type_schema('McpRuntimeTarget'))
for sample in (valid_task,valid_session,valid_mcp):validate(runtime_body,sample)
def rejects(schema, value):
    try:validate(schema,value)
    except AssertionError:return
    raise AssertionError('unexpected accepted input: '+js(value))
task_ops = {op['operationId']: op for item in spec['paths'].values() for op in item.values()}
# 读回可省略，提交必须原样携带；授权与计划有效性由权威域判定。
read_input = SCHEMAS['PublicationApprovalInputs']
submit_input = task_ops['submitWorkflowPublication']['requestBody']['content']['application/json']['schema']
ref_key = 'release_target_ref'
for schema in (read_input, submit_input):
    assert schema['properties'][ref_key]['$ref'] == type_schema('WorkflowReleaseTargetRef')['$ref']
    sample = example(schema)
    for value in ('wrt_001', 'a' * 128):
        validate(schema, dict(sample, release_target_ref=value))
    for value in (None, '', 'a' * 129, 'a/b', 'a b'):
        rejects(schema, dict(sample, release_target_ref=value))
validate(read_input, example(read_input))
for action in ('ROLLBACK', 'DISABLE', 'ENABLE'):
    other_plan = example(read_input)
    other_plan['plan']['input']['action'] = action
    rejects(read_input, dict(other_plan, release_target_ref='wrt_001'))
rejects(submit_input, {'reason': '缺少目标引用'})
result_body = task_ops['completeClaim']['requestBody']['content']['application/json']
for outcome in ('SUCCEEDED', 'CANCELLED'):
    valid = dict(result_body['example'], outcome=outcome)
    validate(result_body['schema'], valid)
    for code in (None, 500001):
        rejects(result_body['schema'], dict(valid, failure_code=code))
failed = dict(result_body['example'], outcome='FAILED')
rejects(result_body['schema'], failed)
rejects(result_body['schema'], dict(failed, failure_code=None))
validate(result_body['schema'], dict(failed, failure_code=500001))
cancel_result = task_ops['cancelTask']['responses']['200']['content']['application/json']
for state in ('QUEUED', 'RUNNING', 'WAITING_APPROVAL', 'WAITING_EXTERNAL', 'RECOVERING'):
    invalid = dict(cancel_result['example'], data=dict(cancel_result['example']['data'], status=state))
    rejects(cancel_result['schema'], invalid)
first_event = example(SCHEMAS['TaskEvent'])
validate(SCHEMAS['TaskEvent'], dict(first_event, sequence=1))
rejects(SCHEMAS['TaskEvent'], dict(first_event, sequence=0))
requirement_input = dict(TASK_FIXTURE, kind='REQUIREMENT')
validate(SCHEMAS['TaskInput'], requirement_input)
requirement_input.pop('project_ref')
rejects(SCHEMAS['TaskInput'], requirement_input)
rejects(SCHEMAS['TaskInput'], dict(requirement_input, project_ref=None))
validate(SCHEMAS['TaskInput'], dict(requirement_input, kind='OPEN_TASK'))
operation_schema=type_schema('Operation')
operation_sample=example(operation_schema)
validate(operation_schema,operation_sample)  # AUTHORIZING may lack consumption
queued=dict(operation_sample,status='QUEUED',consumption_ref='consumption_001')
validate(operation_schema,queued)
for state_ in ('QUEUED','APPLYING','VERIFYING','SUCCEEDED'):
    rejects(operation_schema,dict(queued,status=state_,consumption_ref=None))
verified=copy.deepcopy(queued)
verified.update(status='SUCCEEDED',verified_generation=2)
verified['receipts'][0].update(required=True,status='VERIFIED',readback_evidence_ref='readback_001')
validate(operation_schema,verified)
rejects(operation_schema,dict(verified,verified_generation=None))
rejects(operation_schema, dict(verified, receipts=[]))
rejects(operation_schema, dict(queued, failure_code=500001))
for code in (None, 0, 99999, 1000000):
    rejects(operation_schema, dict(queued, status='FAILED', failure_code=code))
validate(operation_schema, dict(queued, status='FAILED', failure_code=500001))
block_schema = task_ops['blockBinding']['responses']['200']['content']['application/json']['schema']
locked = example(type_schema('Binding'))
locked.update(blocked=True, block_id='block_001', enforcement_status='PENDING_CONFIRMATION')
validate(block_schema, envelope(locked))
validate(block_schema, envelope(dict(locked, enforcement_status='CONFIRMED')))
unlocked = dict(locked, blocked=False, block_id=None, enforcement_status='NOT_BLOCKED')
validate(type_schema('Binding'), unlocked)
rejects(block_schema, envelope(unlocked))
for conflict in (dict(locked, block_id=None), dict(locked, enforcement_status='NOT_BLOCKED'),
                 dict(unlocked, block_id='block_001'), dict(unlocked, enforcement_status='CONFIRMED')):
    rejects(type_schema('Binding'), conflict)
task_sample = task_ops['getTask']['responses']['200']['content']['application/json']['example']['data']
for state in ('QUEUED', 'RECONCILING'):
    validate(type_schema('Task'), dict(task_sample, status=state, artifact_refs=[]))
    rejects(type_schema('Task'), dict(task_sample, status=state, artifact_refs=[example(type_schema('Ref'))]))
rejects(operation_schema,dict(verified,failure_code=500001))
for field_, value_ in [('status','APPLIED'),('readback_evidence_ref',None)]:
    bad=copy.deepcopy(verified);bad['receipts'][0][field_]=value_;rejects(operation_schema,bad)
rejects(type_schema('PublicationAccepted'),{'operation_id':'operation_001','status':'ACCEPTED'})
for field in ('task_id','attempt_id','claim_id','epoch'):
    bad=copy.deepcopy(valid_task);del bad['context'][field];rejects(runtime_body,bad)
bad=copy.deepcopy(valid_task);bad['context']['epoch']=0;rejects(runtime_body,bad)
bad=copy.deepcopy(valid_session);bad['context']['task_id']='task_001';rejects(runtime_body,bad)
bad=copy.deepcopy(valid_task);bad['execution_subject']='WORKER';rejects(runtime_body,bad)
bad=copy.deepcopy(valid_task);del bad['target']['runtime_config_ref'];rejects(runtime_body,bad)
bad=copy.deepcopy(valid_task);bad['target']['api_key']='not-allowed';rejects(runtime_body,bad)
bad=copy.deepcopy(valid_task);bad['audience']='client-chosen';rejects(runtime_body,bad)
bad=copy.deepcopy(valid_mcp);bad['target']['resource_ids']=[];rejects(runtime_body,bad)
bad=example(type_schema('TaskInput'));del bad['runtime_config_ref'];rejects(type_schema('TaskInput'),bad)
bad=example(type_schema('TaskInput'));bad['runtime_config_ref']['url']='https://example.invalid';rejects(type_schema('TaskInput'),bad)
valid_response=copy.deepcopy(runtime_op['responses']['200']['content']['application/json']['example']['data'])
bad=copy.deepcopy(valid_response);bad['model_refs']=[];rejects(type_schema('Delegation'),bad)
bad=copy.deepcopy(valid_response);bad['target']=valid_mcp['target'];rejects(type_schema('Delegation'),bad)
valid_mcp_response=copy.deepcopy(valid_response);valid_mcp_response.update(target=valid_mcp['target'],model_refs=[]);validate(type_schema('Delegation'),valid_mcp_response)
task_schema=type_schema('Task')
base_task=example(task_schema)
base_task['artifact_refs'] = []
rejects(task_schema,base_task)
for kind_, profile in [('OPEN_TASK','MODEL'),('REQUIREMENT','MODEL'),('DEVELOPMENT','MODEL'),('DEVELOPMENT','NO_MODEL'),('WORKFLOW','TEMPLATE_NODES'),('WORKFLOW','NO_MODEL')]:
    cfg=example(type_schema('RuntimeConfigRef'))
    candidate=dict(base_task,kind=kind_,runtime_profile=profile,runtime_config_ref=cfg if profile=='MODEL' else None)
    validate(task_schema,candidate)
    rejects(task_schema,dict(candidate,runtime_config_ref=None if profile=='MODEL' else cfg))
rejects(task_schema,dict(base_task,runtime_profile='NO_MODEL'))
rejects(task_schema,dict(base_task,kind='WORKFLOW',runtime_config_ref=example(type_schema('RuntimeConfigRef'))))
selection=type_schema('RuntimeResourceSelection')
mcp=example(selection);validate(selection,mcp);rejects(selection,dict(mcp,tool_keys=[]))
for kind_ in ('SKILL','PLUGIN'):
    validate(selection,dict(mcp,kind=kind_,tool_keys=[]));rejects(selection,dict(mcp,kind=kind_))
rejects(selection,dict(mcp,tool_keys=['search','search']))
assert 'review_draft' in SCHEMAS['Flow']['required'] and SCHEMAS['ReviewConfirmation']['properties']['current_approval']=={'$ref':'#/components/schemas/CurrentApproval'}
assert 'config_revision' in SCHEMAS['Balance']['required']
# 正式计量结构的回归门禁：未知不能伪造为零，释放必须为零。
for model_name, fixture in [('Usage',spec['paths']['/usage/invocations']['get']['responses']['200']['content']['application/json']['example']['data']['items'][0]),
                            ('UsageDetail',spec['paths']['/usage/invocations/{invocation_id}']['get']['responses']['200']['content']['application/json']['example']['data'])]:
    schema = type_schema(model_name)
    for state, reserved, settled in [('RESERVED','100',None),('UNKNOWN','100',None),('SETTLED','0','5'),('RELEASED','0','0')]:
        validate(schema,dict(fixture,state=state,reserved=reserved,settled=settled))
    for state, reserved, settled in [('RESERVED','100','0'),('UNKNOWN','100','0'),('SETTLED','1','5'),('SETTLED','0',None),('RELEASED','0','5'),('RELEASED','1','0')]:
        rejects(schema,dict(fixture,state=state,reserved=reserved,settled=settled))
    for bad_id in ('.','..'):
        rejects(schema,dict(fixture,invocation_id=bad_id))
quota_request = spec['paths']['/quota-change-requests']['post']['requestBody']['content']['application/json']
quota_example = quota_request['example']
for field in ('account_id','baseline_config_revision'):
    rejects(quota_request['schema'],{k:v for k,v in quota_example.items() if k!=field})
validate(quota_request['schema'],{k:v for k,v in quota_example.items() if k not in ('account_id','baseline_config_revision')})
usage_path_param = spec['paths']['/usage/invocations/{invocation_id}']['get']['parameters'][0]['schema']
for bad_id in ('.','..'):
    rejects(usage_path_param,bad_id)
for list_name in ('QuotaList','UsageList','EmployeeUsageList'):
    schema = type_schema(list_name)
    item = example(schema)
    item['items'] *= 2
    rejects(schema,item)
measurement_schema = type_schema('InvocationMeasurement')
measurement = fixture['measurement']
confirmed_cost = {'currency':'CNY','confirmed_amount':'1.2','estimated_amount':None}
estimated_cost = {'currency':'CNY','confirmed_amount':None,'estimated_amount':'1.2'}
for state, costs in [('CONFIRMED',[confirmed_cost]),('ESTIMATED',[estimated_cost]),('NOT_APPLICABLE',[])]:
    validate(measurement_schema,dict(measurement,cost_state=state,costs=costs))
for state, costs in [('CONFIRMED',[]),('CONFIRMED',[estimated_cost]),('ESTIMATED',[]),('ESTIMATED',[confirmed_cost]),('NOT_APPLICABLE',[confirmed_cost])]:
    rejects(measurement_schema,dict(measurement,cost_state=state,costs=costs))
rejects(measurement_schema,dict(measurement,token_state='CONFIRMED',tokens=None))
validate(measurement_schema,dict(measurement,token_state='CONFIRMED',tokens={
    'input_tokens':'1','output_tokens':'2','total_tokens':'3','cached_input_tokens':None,'reasoning_tokens':None}))
assert 'enforcement_status' in SCHEMAS['Binding']['required']
# Protocol-level checks: do not treat 405 as a fictitious business error.
assert spec['x-method-not-allowed']['body']=='none' and spec['x-method-not-allowed']['headers']['Allow']['required']
assert all('405' not in d['responses'] for methods in spec['paths'].values() for d in methods.values())
for methods in spec['paths'].values():
    for d in methods.values():
        if '401' in d['responses']:
            h=d['responses']['401']['headers']['WWW-Authenticate']
            assert h['required'] and re.fullmatch(h['schema']['pattern'],h['example'])
ticket=spec['paths']['/artifacts/{artifact_id}/access-tickets']['post']
assert ticket['x-ticket-lifecycle']['same-key-expired']=={'http-status':409,'code':409001,'data':None}
assert {'409001','409002'}<=ticket['responses']['409']['content']['application/json']['examples'].keys()
assert ticket['x-idempotency-retention-proposed']['minimum-seconds']==604800 and ticket['x-idempotency-retention-proposed']['retain-unresolved']
assert {f'{i:02}' for i in range(1,26)} <= {x for o in OPS for x in o['pages'].split(',')}
assert {f'{i:02}' for i in range(1,15)} <= {x for o in OPS for x in o['seq'].split(',')}

appendix='## 5. 类型定义（与OpenAPI同源）\n\n'
for name,s in SCHEMAS.items():
    if name in ('Success','Error'):continue
    appendix+=f'### `{name}`\n\n'+s.get('description','')+'\n\n'+TABLE+fields(s)+'\n'
    if s.get('x-business-invariants'):
        appendix+='**业务约束：**\n\n'+''.join('- '+rule+'\n' for rule in s['x-business-invariants'])+'\n'
trace='## 6. 追溯与冻结门禁\n\n| 页面 | 目标操作标识 |\n|---|---|\n'
for i in range(1,26):trace+=f'| UI-{i:02} | '+', '.join(o['name'] for o in OPS if f'{i:02}' in o['pages'].split(','))+' |\n'
trace+='\n| 时序 | 相关桌面操作（运行域逐跳仍以专项为准） |\n|---|---|\n'
for i in range(1,15):trace+=f'| SEQ-{i:02} | '+', '.join(o['name'] for o in OPS if f'{i:02}' in o['seq'].split(','))+' |\n'
trace+='\n验收：每个操作的请求/成功/典型失败、注册错误码、HTTP码匹配、三字段与Location可达性做自动检查；消费者测试包含缺头、401过期、403撤权、跨租户/环境、409同键异参、412旧版本、真实游标、未知写重启恢复、旧纪元结果拒绝、独立源证据、部分聚合不可用、人工生产门禁。未完成真实API映射或未通过双端业务闭环的接口不得标为已上线；首批实际启用接口按业务链验收后逐项冻结；成果票据须通过§3.4全部拒绝及恢复用例，401认证响应头及405无正文例外须验证网关与控制面入口行为一致，幂等实际保留期及重启恢复须权威域确认并实测。版本兼容期限、各域SLA、源类型Schema及原生协议仍由相应负责人确认。双端计量须实测同一员工余额仅够一次时，大树 Workflow Engine 与 Harness 并发仅一笔放行至模型、重复回执不重复结算、未知用量不释放。\n\n依据：'+ '；'.join('['+k+']('+BASE+v+')' for k,v in REFERENCES.items())+'。\n'

# Write full local specification and machine-readable OpenAPI. Split online-sized volumes by module.
trace+='''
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
'''
all_text=COMMON+'\n'+''.join('## '+g+'\n\n'+''.join(ss) for g,ss in sections.items())+appendix+trace


def check_published_operations(text):
    headings = re.findall(
        rf'^#### \d+[A-Z]?\. (\w+) · `([A-Z]+) {re.escape(PREFIX)}(/[^` ]+)`([^\n]*)',
        text, re.M,
    )
    entries = [(name, method, path) for name, method, path, note in headings if '历史草案' not in note]
    for path, methods in re.findall(r'^\| `(/workflow-[^`]+)` \| ([^|]+) \| ', text, re.M):
        entries.extend((name, method, path) for method, name in re.findall(r'`([A-Z]+)` `(\w+)`', methods))
    found, duplicates = {}, set()
    for name, method, path in entries:
        if name in found:
            duplicates.add(name)
        found[name] = (method, path)
    expected = {
        op['operationId']: (method.upper(), path)
        for path, operations in spec['paths'].items()
        for method, op in operations.items()
        if isinstance(op, dict) and 'operationId' in op
    }
    errors = [f'Duplicate operation: {name}' for name in sorted(duplicates)]
    errors += [f'Missing operation: {name}' for name in sorted(expected.keys() - found.keys())]
    errors += [f'Unexpected operation: {name}' for name in sorted(found.keys() - expected.keys())]
    for name in sorted(expected.keys() & found.keys()):
        if found[name] != expected[name]:
            errors.append(f'{name}: documented {" ".join(found[name])}, target {" ".join(expected[name])}')
    return errors


def check_published_handoff_examples(text):
    # 合订稿有历史示例；只核验当前任务、发布及阻断的成功响应，避免旧示例重新引入矛盾状态。
    pending = {
        'listTasks', 'getTask', 'cancelTask', 'recordClaimEvent', 'completeClaim', 'listProjectTasks',
        'listBindings', 'createBinding', 'getBinding', 'blockBinding',
        'listOperations', 'getOperation', 'reconcileOperation',
    }
    errors = []
    for section in re.split(r'(?m)^#### ', text):
        heading = re.match(r'\d+[A-Z]?\. (\w+) ·', section)
        if not heading or heading[1] not in pending:
            continue
        name = heading[1]
        responses = task_ops[name]['responses']
        status = '201' if '201' in responses else '200'
        schema = responses[status]['content']['application/json']['schema']
        for line in section.splitlines():
            if not line.startswith('{"code":0'):
                continue
            pending.discard(name)
            try:
                validate(schema, json.loads(line), name)
            except (AssertionError, ValueError, KeyError, TypeError) as exc:
                errors.append(f'{name}: invalid published response: {exc}')
    errors.extend(f'{name}: missing published success example' for name in sorted(pending))
    return errors


def check_published_coordinate_examples(text):
    # 合订稿既有请求/响应分块示例，也有同块示例；按出现顺序关联每组成功回执。
    patterns = {
        "startTask": r"(/api/v2/tasks)",
        "continueTask": r"/api/v2/tasks/([^/\s]+)/continuations",
        "claimTask": r"/api/v2/tasks/([^/\s]+)/claims",
        "getClaim": r"/api/v2/tasks/([^/\s]+)/claims/([^/\s]+)",
        "renewClaim": r"/api/v2/tasks/([^/\s]+)/claims/([^/\s]+)/renewals",
        "recordClaimEvent": r"/api/v2/tasks/([^/\s]+)/claims/([^/\s]+)/events",
        "completeClaim": r"/api/v2/tasks/([^/\s]+)/claims/([^/\s]+)/results",
        "getTemplateVersion": r"/api/v2/workflow-templates/([^/\s]+)/versions/([^/\s]+)",
        "getTodo": r"/api/v2/todos/([^/\s]+)",
        "listTodos": r"(/api/v2/todos)(?:\?[^\s]+)?",
        'getTaskOperation': r'/api/v2/task-operations/([^/\s]+)',
        'getOperation': r'/api/v2/operations/([^/\s]+)',
        'reconcileOperation': r'/api/v2/operations/([^/\s]+)/reconciliations',
        'getApprovalInputs': r'/api/v2/approvals/([^/\s]+)/inputs',
        'getFlow': r'/api/v2/workflow-instances/([^/\s]+)',
        'reconcileDispatch': r'/api/v2/workflow-instances/([^/\s]+)/dispatch-reconciliations',
        'getBinding': r'/api/v2/delivery-bindings/([^/\s]+)',
        'blockBinding': r'/api/v2/delivery-bindings/([^/\s]+)/blocks',
        'getApproval': r'/api/v2/approvals/([^/\s]+)',
        'decideApproval': r'/api/v2/approvals/([^/\s]+)/decisions',
        'issueArtifactTicket': r'/api/v2/artifacts/([^/\s]+)/access-tickets',
        'submitResourceVersion': r'/api/v2/resources/([^/\s]+)/versions/([^/\s]+)/submissions',
    }
    errors = []
    for name, path in patterns.items():
        section = re.search(rf'(?ms)^#### \d+[A-Z]?\. {name} ·.*?(?=^#### |\Z)', text)
        if not section:
            errors.append(f'{name}: missing published section')
            continue
        # GET 没有正文；按请求行及成功响应行配对，兼容同块与分块示例。
        status = {"claimTask": "201", "startTask": "202", "continueTask": "202"}.get(name, "200")
        messages = re.compile(rf'(?m)^(?:GET|POST) {path} HTTP/1\.1$|^HTTP/1\.1 {status}\b[^\n]*$')
        schema = task_ops[name]['responses'][status]['content']['application/json']['schema']
        request = None
        checked = 0
        for message in messages.finditer(section[0]):
            try:
                body = {}
                if not message[0].startswith('GET '):
                    payload = section[0][message.end():].split('\n\n', 1)[1]
                    body, _ = json.JSONDecoder().raw_decode(payload.lstrip())
                if message[1]:
                    assert request is None, 'previous request has no success example'
                    request = (message.groups(), body)
                    continue
                assert request is not None, 'success example has no matching request'
                validate(schema, body, name)
                coords, req = request
                data = body['data']
                if name in {"startTask", "continueTask", "claimTask"}:
                    headers = section[0][message.end():].split("\n\n", 1)[0]
                    expected = (f"/api/v2/tasks/{coords[0]}/claims/{data['claim_id']}" if name == "claimTask"
                                else f"/api/v2/task-operations/{data['operation_id']}")
                    assert f"Location: {expected}" in headers.splitlines(), "Location differs"
                if name in {"startTask", "continueTask"}:
                    assert req["submission"]["input"]["kind"] in {"OPEN_TASK", "REQUIREMENT"}, "invalid task kind"
                    if name == "continueTask":
                        assert data["task_id"] != coords[0], "continuation reused parent task"
                elif name in {"claimTask", "getClaim", "renewClaim"}:
                    assert data["task_id"] == coords[0], "task differs"
                    if name == "claimTask":
                        assert data["attempt_id"] == req["attempt_id"], "attempt differs"
                    else:
                        assert data["claim_id"] == coords[1], "claim differs"
                    if name == "renewClaim":
                        assert data["epoch"] == req["epoch"], "epoch differs"
                elif name == "getTemplateVersion":
                    assert (data["id"], data["version_id"]) == coords, "template version differs"
                    key = data.get("launch", {}).get("service_input_key")
                    if key is not None:
                        assert sum(f["key"] == key for f in data["inputs"]) == 1, "service input differs"
                elif name in {"getTodo", "listTodos"}:
                    if name == "getTodo":
                        assert data["id"] == coords[0], "todo differs"
                    for item in data["items"] if name == "listTodos" else [data]:
                        if "review_target" in item:
                            assert item["review_target"] == {"workflow_instance_id": item["object_id"],
                                                            "material_version_id": item["object_version"]}, "review target differs"
                elif name == 'issueArtifactTicket':
                    assert data['artifact'] == {'id': coords[0], 'version_id': req['version_id'],
                                                'digest': req['digest']}, 'ticket Ref differs from request'
                elif name == 'getApprovalInputs':
                    assert data['approval_id'] == coords[0], 'approval id differs from path'
                    scope = data['scope']
                    assert scope.get('resource_id', data['resource_id']) == data['resource_id'], 'scope resource differs'
                    if data['kind'] == 'PUBLICATION':
                        plan = data['plan']
                        assert plan['binding_id'] == data['object_id'], 'binding differs'
                        assert plan['input_digest'] == data['input_digest'], 'plan digest differs'
                        assert scope.get('environment_ref', plan['environment_ref']) == plan['environment_ref'], 'scope environment differs'
                    elif data['kind'] != 'WORKFLOW_REVIEW':
                        assert data['resource_id'] == data['object_id'], 'approval resource differs'
                        if data['kind'] == 'RESOURCE_TRANSFER':
                            assert data['governance_revision'] == data['object_version'], 'transfer revision differs'
                elif name == 'submitResourceVersion':
                    assert (data['resource_id'], data['id']) == coords, 'sealed version differs from request'
                else:
                    assert data['id'] == coords[0], 'response id differs from path'
                    if name == "recordClaimEvent":
                        event = req["event"]
                        assert (event["sequence"] == 1) == (event["type"] == "STARTED"), "event order differs"
                    if name == "completeClaim" and data["status"] == "SUCCEEDED":
                        assert req["outcome"] == "SUCCEEDED", "outcome differs"
                    if name == 'reconcileDispatch':
                        assert data['dispatch_operation_id'] == req['operation_id'], 'dispatch operation differs'
                    if name == 'decideApproval':
                        assert all(data[k] == req[k] for k in ('object_version', 'input_digest')), 'approval input differs'
                        expected = {'APPROVE': ['APPROVED', 'PENDING'], 'RETURN': ['RETURNED']}
                        assert data['status'] in expected[req['action']], 'decision status differs'
                request = None
                checked += 1
            except (AssertionError, ValueError, TypeError, KeyError) as exc:
                errors.append(f'{name}: invalid published request/response pair: {exc}')
        if request is not None or not checked:
            errors.append(f'{name}: missing matching published success example')
    return errors


def contract_operations(contract):
    return {
        (path, method): operation
        for path, methods in contract['paths'].items()
        for method, operation in methods.items()
        if isinstance(operation, dict) and 'operationId' in operation
    }


def schema_references(node, schemas, visited):
    if isinstance(node, dict):
        ref = node.get('$ref', '')
        prefix = '#/components/schemas/'
        if ref.startswith(prefix):
            name = ref[len(prefix):]
            if name not in visited:
                visited.add(name)
                if name in schemas:
                    schema_references(schemas[name], schemas, visited)
        for child in node.values():
            schema_references(child, schemas, visited)
    elif isinstance(node, list):
        for child in node:
            schema_references(child, schemas, visited)
    return visited


def check_handoff_coverage(target, handoff):
    # 按正式契约找齐所有读写调用方，避免只改写入口、漏掉详情或恢复入口。
    official = contract_operations(target)
    review = contract_operations(handoff)
    official_schemas = target['components']['schemas']
    review_schemas = handoff['components']['schemas']
    changed = {name for name in review_schemas.keys() & official_schemas.keys()
               if review_schemas[name] != official_schemas[name]}
    errors = []
    review_ids = [operation['operationId'] for operation in review.values()]
    if len(review_ids) != len(set(review_ids)):
        errors.append('候选操作标识重复')
    for (path, method), operation in review.items():
        location = f'{method.upper()} {path}'
        if official.get((path, method), {}).get('operationId') != operation['operationId']:
            errors.append(f'{location} 不是同标识的正式操作')
        if operation.get('x-implementation-status') not in ('HANDOFF_REVIEW_ONLY', 'DEFERRED_COMPATIBILITY_ONLY'):
            errors.append(f'{location} 未标注候选或延期状态')
        missing = schema_references(operation, review_schemas, set()) - review_schemas.keys()
        if missing:
            errors.append(f'{location} 缺少 Schema: {", ".join(sorted(missing))}')
    for (path, method), operation in official.items():
        refs = schema_references(operation, official_schemas, set()) & changed
        if not refs:
            continue
        if (path, method) not in review:
            errors.append(f'{method.upper()} {path} 未纳入候选: {", ".join(sorted(refs))}')
            continue
        lost = refs - schema_references(review[(path, method)], review_schemas, set())
        if lost:
            errors.append(f'{method.upper()} {path} 未复用变更模型: {", ".join(sorted(lost))}')
    return errors


parser=argparse.ArgumentParser(description=__doc__)
parser.add_argument('--check',action='store_true',help='compare generated artifacts without writing')
parser.add_argument('--check-published',type=Path,metavar='MARKDOWN',help='also check the published protocol operation list without writing')
parser.add_argument('--check-handoff',action='store_true',help='check handoff route and schema consumer coverage without writing')
args=parser.parse_args()
def generated_matches(path, content):
    if not path.is_file():
        return False
    current = path.read_text(encoding='utf-8')
    if path.suffix != '.yaml':
        return current == content
    # 发布过的 YAML 保留原排版；比较规范化 JSON，而非缩进、引号和锚点。
    try:
        return json.dumps(yaml.safe_load(current), sort_keys=True) == json.dumps(
            yaml.safe_load(content), sort_keys=True)
    except (yaml.YAMLError, TypeError, ValueError):
        return False


for filename, content in {'openapi.control-v2-target.yaml':yaml.safe_dump(spec,allow_unicode=True,sort_keys=False,width=140),'control-plane-api-protocol.md':all_text}.items():
    path=ROOT/filename
    same = generated_matches(path, content)
    if args.check or args.check_published is not None or args.check_handoff:
        if not same:
            parser.exit(1,f'Generated artifact out of date: {filename}\n')
    elif not same:
        path.write_text(content,encoding='utf-8')
if args.check_published is not None:
    try:
        published = args.check_published.read_text(encoding='utf-8')
    except (OSError, UnicodeError) as exc:
        parser.exit(1,f'Cannot read published protocol: {exc}\n')
    errors = (check_published_operations(published) + check_published_handoff_examples(published)
              + check_published_coordinate_examples(published))
    if errors:
        parser.exit(1,'Published protocol does not match target OpenAPI:\n'+'\n'.join(errors)+'\n')
    print('Published protocol operation list matches the target OpenAPI')
if args.check_handoff:
    path = ROOT / 'openapi.control-v2-handoff-review.yaml'
    try:
        handoff = yaml.safe_load(path.read_text(encoding='utf-8'))
        errors = check_handoff_coverage(spec, handoff)
    except (OSError, UnicodeError, yaml.YAMLError, KeyError, TypeError, AttributeError) as exc:
        parser.exit(1, f'Cannot check handoff contract: {exc}\n')
    if errors:
        parser.exit(1, 'Handoff contract coverage check failed:\n' + '\n'.join(errors) + '\n')
    print(f'Handoff coverage: {len(contract_operations(handoff))} existing operations; no missing schema consumers')
print('Operations:',len(OPS),'Paths:',len(spec['paths']),'Schemas:',len(SCHEMAS),'Downstream gaps:',sum(o['gap'] for o in OPS))
print('Validation: unique operations, schema refs, request/response examples, numeric error/HTTP mapping, 201/202 Location, ETag reads, 25 UI + 14 sequences')
print('Markdown bytes:',len(all_text.encode()))
