"""Proposed authority-side contracts for cross-domain review, no runtime calls."""
import argparse
import copy
import re
import sys
from pathlib import Path
import yaml

ACCESS=Path(__file__).resolve().parent
GOV=ACCESS.parents[1]/'governance/dashu-governance'
sys.path.insert(0,str(GOV))
from generate_task_runtime_review import (ID,TIME,UINT,NULL,PS,OPS,TP,BD,WB,WL,LEASE,EFF,EXPIRES,NOW,
    R,T,complete,extra_op,obj,ref,en,params,pathid,verify,validate,cases,request,success,IC,NC,IEFF,NEFF,IBIND,NBIND,IPROFILE,NPROFILE,INTERACTIVE_CONTEXT,NODE_CONTEXT,
    APP_RESULT,APP_MODEL,APP_MCP,APP_APPROVAL_SOURCE,APP_APPROVAL_ID,APP_ACTIVATION_ID,APP_APPROVAL_ACTION,APP_DISPATCH_PATH)
from generate_delivery_quota_review import APPROVAL,CHANGE_APPROVAL,START,PLAN,AUTH,WAIT,OK,LOCK,QUOTA_INPUT,BAL,D_SPEC,Q_SPEC

DIG=PS['RuntimeConfigRef']['properties']['digest']
NID={'anyOf':[ID,NULL]}
KEY=next(x for x in OPS['startTask'][2]['parameters'] if x['name']=='Idempotency-Key')

def op(name,aud,action,desc,result,sample,pp=(),body=None,value=None):
    o=extra_op(name,aud,desc,action,result,sample,pp,body,value)
    o['parameters']=[p for p in o['parameters'] if p['name']!='X-Task-Delegation']
    if body:
        o['parameters'].append(copy.deepcopy(KEY))
        o['description']+=' 同一权威动作使用原命令与原键；同键异参409002。每次重放重新验当前调用身份、租户、环境和范围。未知不得换键盲重试。'
    return o

def variants(o,**data):
    c=o['responses']['200']['content']['application/json'];c.pop('example',None)
    c['examples']={k:{'value':dict(code=0,message='success',data=v)} for k,v in data.items()}

def spec(paths,schemas,title,auds):
    s=complete(paths,schemas,title,auds)
    s['info']['version']='1.0-cross-domain-review'
    s['info']['description']='拟议独立权威源契约；路径、认证接法及真实源端能力待责任人核验。不是控制面公开接口，不代表源服务已实现。'
    return s

# Approval authority: original source command is durable and distinct from consumer command.
# Source domain and tenant come from the authenticated channel, never from a caller-supplied URL.
SCOPE=obj(environment_ref=ID,project_ref=NID,lane_key=NID)
INPUT=obj(object_kind=en('DELIVERY_BINDING','QUOTA_ACCOUNT','WORKFLOW_INSTANCE','RESOURCE'),object_id=ID,object_version=ID,action=ID,input_digest=DIG,scope=SCOPE)
CREATE=dict(object_kind='DELIVERY_BINDING',object_id=APPROVAL['object_id'],object_version=APPROVAL['object_version'],action=APPROVAL['action'],input_digest=APPROVAL['input_digest'],scope=dict(environment_ref='test',project_ref=None,lane_key='default'))
COMMAND='approval_submit_001'
CREATED=dict(source_command_id=COMMAND,approval=APPROVAL)
CONSUME=dict(CREATE,source_command_id=COMMAND,approval_id=APPROVAL['id'])
RECEIPT=obj(approval_id=ID,consumer_operation_id=ID,input_digest=DIG,action=ID,disposition=en('CONSUMED_BY_THIS_COMMAND','CONSUMED_BY_OTHER_COMMAND','NOT_CONSUMED'),consumption_ref=NID)
RECEIPT['if']={'properties':{'disposition':{'const':'CONSUMED_BY_THIS_COMMAND'}}}
RECEIPT['then']={'properties':{'consumption_ref':ID}}
RECEIPT['else']={'properties':{'consumption_ref':NULL}}
OWN=dict(approval_id=APPROVAL['id'],consumer_operation_id=AUTH['id'],input_digest=APPROVAL['input_digest'],action=APPROVAL['action'],disposition='CONSUMED_BY_THIS_COMMAND',consumption_ref=WAIT['consumption_ref'])
OTHER=dict(OWN,disposition='CONSUMED_BY_OTHER_COMMAND',consumption_ref=None)
NOT=dict(OWN,disposition='NOT_CONSUMED',consumption_ref=None)
A_FIELDS={'ApprovalCreateInput':INPUT,'ApprovalSourceReceipt':obj(source_command_id=ID,approval=ref('Approval')),'ApprovalConsumeInput':obj(**INPUT['properties'],source_command_id=ID,approval_id=ID),'ApprovalConsumptionReceipt':RECEIPT}
a='/approval-source-commands/{source_command_id}';b='/approval-consumptions/{consumer_operation_id}'
A_PATHS={a:{'post':op('createSourceApproval','approvalSource','approval.source.create','仅注册业务权威源，在可信员工委托下凭持久源命令创建唯一审批。源、租户、员工由身份与目标范围推导；完整锁定对象类型/版本、动作、输入摘要、环境/泳道/项目及策略。版本摘要由权威源证实，不能信任客户端自报。审批只一个环节，任一当前有权人批准即通过；禁止自批和Agent代办，批准后其他待办失效。持久可读才200，同源命令异参409001。','ApprovalSourceReceipt',CREATED,[pathid('source_command_id')],'ApprovalCreateInput',CREATE),
'get':op('readSourceApproval','approvalSource','approval.source.read','仅原注册来源、当前授权范围，按持久源命令读回同一个审批及当前审批终态。404不表示可以另建；未决或超出保留窗先核对原记录，不换源命令。','ApprovalSourceReceipt',CREATED,[pathid('source_command_id')])},
b:{'post':op('consumeSourceApproval','approvalConsumer','approval.source.consume','仅获准的原业务权威消费者；consumer_operation_id为源持久操作标识。重新核对当前授权、审批已APPROVED且未过期、精确版本及摘要、原源命令、环境/泳道/项目和动作。一次事务绑定审批与唯一消费命令。原命令已消费返回原回执；其他命令已消费只返回OTHER，不泄露其他操作ID；确定尚未消费且申请不满足门禁返回NOT_CONSUMED或登记冲突403/409，均不授权执行。来源不可确认或提交未知返回503/504而非NOT_CONSUMED。只有THIS回执可作为消费者再验门禁的依据，不是直接执行许可证。','ApprovalConsumptionReceipt',OWN,[pathid('consumer_operation_id')],'ApprovalConsumeInput',CONSUME),
'get':op('readApprovalConsumption','approvalConsumer','approval.source.consume.read','按原消费者操作和可信来源查询；查询必须附原approval_id、input_digest和动作以防串单。读回只取权威一致事实，不产生消费；NOT_CONSUMED仅指当下确定尚未消费，不代表原在途请求永久不会提交；如允许恢复，也只复用原命令。未知或超出有效证据窗口返回503/504，不将无记录当作零。','ApprovalConsumptionReceipt',OWN,[pathid('consumer_operation_id'),params('approval_id','query',ID,'原审批标识',True),params('input_digest','query',DIG,'原锁定摘要',True),params('action','query',ID,'原批准动作',True)])}}
QUOTA_CREATE=dict(object_kind='QUOTA_ACCOUNT',object_id=CHANGE_APPROVAL['object_id'],object_version=CHANGE_APPROVAL['object_version'],action=CHANGE_APPROVAL['action'],input_digest=CHANGE_APPROVAL['input_digest'],scope=dict(environment_ref='test',project_ref=QUOTA_INPUT['scope']['project_ref'],lane_key=None))
QUOTA_CREATED=dict(source_command_id='quota_submit_001',approval=CHANGE_APPROVAL)
QUOTA_CONSUME=dict(QUOTA_CREATE,source_command_id=QUOTA_CREATED['source_command_id'],approval_id=CHANGE_APPROVAL['id'])
QUOTA_OWN=dict(approval_id=CHANGE_APPROVAL['id'],consumer_operation_id='quota_apply_001',input_digest=CHANGE_APPROVAL['input_digest'],action=CHANGE_APPROVAL['action'],disposition='CONSUMED_BY_THIS_COMMAND',consumption_ref='quota_consumption_001')
for o,values in [(A_PATHS[a]['post'],dict(delivery=CREATE,quota=QUOTA_CREATE)),(A_PATHS[b]['post'],dict(delivery=CONSUME,quota=QUOTA_CONSUME))]:
    c=o['requestBody']['content']['application/json'];c.pop('example');c['examples']={k:{'value':v} for k,v in values.items()}
variants(A_PATHS[a]['post'],delivery=CREATED,quota=QUOTA_CREATED)
variants(A_PATHS[a]['get'],pending=CREATED,approved=dict(CREATED,approval=dict(APPROVAL,status='APPROVED')),quota_approved=dict(QUOTA_CREATED,approval=dict(CHANGE_APPROVAL,status='APPROVED')))
for o in A_PATHS[b].values():variants(o,consumed=OWN,other=OTHER,not_consumed=NOT,quota_consumed=QUOTA_OWN)
# New private approval object. The public Approval enum is intentionally unchanged.
APP_SCOPE=obj(environment_ref=ID,project_ref=ID,lane_key=ID)
APP_GRANT=obj(app_ref=ID,execution_subject_ref=ID,owner_ref=ID,baseline_grant_revision={'anyOf':[UINT,NULL]},template_ref=ref('Ref'),budget_policy_ref=ref('Ref'),trigger_kind=en('SCHEDULE','SERVICE_EVENT'),trigger_source_ref=ID,allowed_targets={'type':'array','minItems':1,'maxItems':100,'uniqueItems':True,'items':ref('AppApprovalTarget')},valid_until=TIME)
APP_TARGET={'oneOf':[obj(kind={'const':'MODEL_GATEWAY'},resource_ref=ref('Ref'),binding_id=ID,binding_generation=UINT,model_ref=ID),obj(kind={'const':'MCP_GATEWAY'},resource_ref=ref('Ref'),binding_id=ID,binding_generation=UINT,tool_key=ID)]}
APP_CREATE_SCHEMA=obj(object_kind={'const':'AUTONOMOUS_APP_GRANT'},object_id=ID,object_version=ID,action={'const':APP_APPROVAL_ACTION},input_digest=DIG,scope=APP_SCOPE,grant=ref('AppGrantApprovalManifest'))
APP_CREATE=dict(object_kind='AUTONOMOUS_APP_GRANT',object_id=APP_RESULT['grant_ref']['id'],object_version=APP_RESULT['grant_ref']['version_id'],action=APP_APPROVAL_ACTION,input_digest=APP_RESULT['grant_ref']['digest'],scope={k:APP_RESULT[k] for k in APP_SCOPE['properties']},grant=dict(app_ref=APP_RESULT['app_ref'],execution_subject_ref=APP_RESULT['execution_subject_ref'],owner_ref=APP_RESULT['owner_ref'],baseline_grant_revision=None,template_ref=APP_RESULT['template_ref'],budget_policy_ref=APP_RESULT['budget_policy_ref'],trigger_kind=APP_RESULT['trigger']['kind'],trigger_source_ref=APP_RESULT['trigger']['source_ref'],allowed_targets=[APP_MODEL,APP_MCP],valid_until=APP_RESULT['expires_at']))
APP_CONSUME=dict(APP_CREATE,source_command_id=APP_APPROVAL_SOURCE,approval_id=APP_APPROVAL_ID)
APP_SOURCE=dict(source_command_id=APP_APPROVAL_SOURCE,approval=dict({k:APP_CREATE[k] for k in ('object_kind','object_id','object_version','action','input_digest','scope')},id=APP_APPROVAL_ID,status='PENDING'))
APP_CONSUMED=dict(approval_id=APP_APPROVAL_ID,consumer_operation_id=APP_ACTIVATION_ID,input_digest=APP_CREATE['input_digest'],action=APP_APPROVAL_ACTION,disposition='CONSUMED_BY_THIS_COMMAND',consumption_ref=APP_RESULT['approval_consumption_ref'])
app_source_schema=obj(source_command_id=ID,approval=obj(**{k:APP_CREATE_SCHEMA['properties'][k] for k in ('object_kind','object_id','object_version','action','input_digest','scope')},id=ID,status=en('PENDING','APPROVED','REJECTED','CANCELED','EXPIRED')))
INPUT['properties']['action']={'allOf':[ID,{'not':{'const':APP_APPROVAL_ACTION}}]}
A_FIELDS['ApprovalConsumeInput']['properties']['action']=INPUT['properties']['action']
for name,branch in [('ApprovalCreateInput',APP_CREATE_SCHEMA),('ApprovalConsumeInput',obj(**APP_CREATE_SCHEMA['properties'],source_command_id=ID,approval_id=ID)),('ApprovalSourceReceipt',app_source_schema)]:
    A_FIELDS[name]={'oneOf':[A_FIELDS[name],branch]}
A_FIELDS.update(AppGrantApprovalManifest=APP_GRANT,AppApprovalTarget=APP_TARGET)
for o,value in [(A_PATHS[a]['post'],APP_CREATE),(A_PATHS[b]['post'],APP_CONSUME)]:
    o['requestBody']['content']['application/json']['examples']['autonomous_app']={'value':value}
for method in ('post','get'):
    src=APP_SOURCE if method=='post' else dict(APP_SOURCE,approval=dict(APP_SOURCE['approval'],status='APPROVED'))
    A_PATHS[a][method]['responses']['200']['content']['application/json']['examples']['autonomous_app']={'value':dict(code=0,message='success',data=src)}
    A_PATHS[b][method]['responses']['200']['content']['application/json']['examples']['autonomous_app']={'value':dict(code=0,message='success',data=APP_CONSUMED)}
A_PATHS[a]['post']['description']+=' AUTONOMOUS_APP_GRANT仅注册的应用治理权威源代理具名申请人创建；机器人、应用工作负载与发起人不能代批。锁应用、服务主体、责任人、现行授权基线、模板、触发源、确切工具/模型、预算策略、范围与截止；摘要必须来自原持久批准材料，而非运行时自报。'
A_PATHS[b]['post']['description']+=' 应用授权仅由应用治理域原激活操作消费；不接受员工运行审批或其他对象类型代替。不明只读原消费或按原键恢复，不激活、不入队、不签发。收到THIS后，治理域原子比较baseline_grant_revision、当前状态及策略，在同一事务持久唯一激活与消费关联；初次基线null仅允许尚无授权记录，旧基线拒绝。审批源不修改治理状态。'
A=spec(A_PATHS,A_FIELDS,'独立审批权威 / 源命令与消费读回（拟议）',{'approvalSource':'注册业务源创建/读取专用受众及可信员工委托','approvalConsumer':'原业务权威消费者专用受众、原动作和当前权限；不允许桌面、BFF或Agent直接消费'})

# Identity authority: issuer owns credential, never Governance/BFF.
EXEC=obj(task_id=ID,attempt_id=ID,claim_id=ID,epoch=UINT,effective_runtime_config_ref=ref('RuntimeConfigRef'))
BIND_KEYS=tuple(EXEC['properties'])
LB={k:BD[k] for k in BIND_KEYS};BB={k:WB[k] for k in BIND_KEYS}
ISSUE=obj(execution_subject=en('HARNESS','WORKER'),context=ref('TaskRuntimeContext'),target=ref('RuntimeTarget'))
ISSUED_SCHEMA=copy.deepcopy(PS['Delegation']);ISSUED_SCHEMA['properties']['execution_subject']=ISSUE['properties']['execution_subject'];ISSUED_SCHEMA['properties']['context']=ref('TaskRuntimeContext')
MODEL_TARGET=dict(kind='MODEL_GATEWAY',runtime_config_ref=LB['effective_runtime_config_ref'])
MCP_TARGET=dict(kind='MCP_GATEWAY',runtime_config_ref=LB['effective_runtime_config_ref'],resource_ids=['res_orders'])
BG_TARGET=dict(MODEL_TARGET,runtime_config_ref=BB['effective_runtime_config_ref'])
context=lambda b:dict(kind='TASK',**{k:b[k] for k in ('task_id','attempt_id','claim_id','epoch')})
ISSUE_IN=dict(execution_subject='HARNESS',context=context(LB),target=MODEL_TARGET)
BG_ISSUE=dict(execution_subject='WORKER',context=context(BB),target=BG_TARGET)
MCP_ISSUE=dict(ISSUE_IN,target=MCP_TARGET)
ISSUED=dict(delegation_ref='delegation_model_001',execution_subject='HARNESS',audience='model-gateway-test',environment_ref='test',context=context(LB),target=MODEL_TARGET,model_refs=[dict(id='logical_model_001',version_id='model_v3',digest='sha256:'+'d'*64)],expires_at=EXPIRES,policy_revision='policy_revision_001')
BG_ISSUED=dict(ISSUED,delegation_ref='delegation_worker_model_001',execution_subject='WORKER',context=context(BB),target=BG_TARGET)
MCP_ISSUED=dict(ISSUED,delegation_ref='delegation_mcp_001',audience='mcp-gateway-test',target=MCP_TARGET,model_refs=[])
EXCHANGE=obj(binding=ref('ExecutionFence'),delegation_ref=ID,mode=en('EXCHANGE','RENEW'),prior_credential_id=NID)
EXCHANGE['if']={'properties':{'mode':{'const':'RENEW'}}};EXCHANGE['then']={'properties':{'prior_credential_id':ID}};EXCHANGE['else']={'properties':{'prior_credential_id':NULL}}
EX_IN=dict(binding=LB,delegation_ref=ISSUED['delegation_ref'],mode='EXCHANGE',prior_credential_id=None)
BG_IN=dict(binding=BB,delegation_ref=BG_ISSUED['delegation_ref'],mode='EXCHANGE',prior_credential_id=None)
MCP_IN=dict(binding=LB,delegation_ref=MCP_ISSUED['delegation_ref'],mode='EXCHANGE',prior_credential_id=None)
# No real credentials in fixtures. Actual token values must never be recorded.
TOKEN=obj(credential_id=ID,access_token={'type':'string','minLength':1,'maxLength':16384},token_type={'const':'Bearer'},audience=ID,target=ref('RuntimeTarget'),expires_at=TIME,binding=ref('ExecutionFence'))
CRED=dict(credential_id='credential_001',access_token='fixture_not_a_credential',token_type='Bearer',audience=ISSUED['audience'],target=MODEL_TARGET,expires_at='2026-12-20T04:06:00Z',binding=LB)
BG_CRED=dict(CRED,credential_id='credential_bg_001',binding=BB,target=BG_TARGET)
MCP_CRED=dict(CRED,credential_id='credential_mcp_001',audience=MCP_ISSUED['audience'],target=MCP_TARGET)
READ=obj(credential_id=ID,binding=ref('ExecutionFence'),audience=ID,target=ref('RuntimeTarget'),
         holder_proof_ref=dict(ID,description='受管网关在原始调用的可信通道验证实际持有者后提取的证明引用。不得转抄调用者自报字段。网关自身证书不能替代持有者证明。'))

def check_input(permit, holder_proof_ref):
    return dict({k:permit[k] for k in ('credential_id','binding','audience','target')},
                holder_proof_ref=holder_proof_ref)
PERMIT=obj(credential_id=ID,binding=ref('ExecutionFence'),audience=ID,target=ref('RuntimeTarget'),tenant_ref=ID,employee_id=ID,execution_subject_ref=ID,project_ref=NID,environment_ref=ID,lane_key=ID,authorization_ref=ID,checked_at=TIME,valid_until=TIME)
PER=dict(credential_id=CRED['credential_id'],binding=LB,audience=CRED['audience'],target=CRED['target'],execution_subject_ref=BD['device_ref'],authorization_ref='policy_decision_001',checked_at=NOW,valid_until=NOW,**{k:BD[k] for k in ('tenant_ref','employee_id','project_ref','environment_ref','lane_key')})
I_FIELDS={'ExecutionFence':EXEC,'ExecutionDelegationInput':ISSUE,'ExecutionDelegationReceipt':ISSUED_SCHEMA,'ExchangeInput':EXCHANGE,'CredentialReceipt':TOKEN,'CredentialCheckInput':READ,'CredentialCheckResult':PERMIT}
I_PATHS={'/execution-delegations':{'post':op('issueTaskExecutionDelegation','executionIssuer','identity.execution.delegate','LOCAL仅经过已验证受管原生会话的控制面代理，BACKGROUND仅原Worker实例直接调用。服务先读当前任务绑定（其中领取的delegation_ref仅是引导引用），再查原合成配置phase=EXECUTE。按真实主体、环境和单一目标种类签发目标专用委托引用；TASK目标runtime_config_ref必须为原合成而非基础配置。MODEL仅单一逻辑模型；MCP仅选中资源的确切版本和工具子集，不允许扩大或跨目标混用。实际audience由身份域解析，调用者不得自报。此稿仅MODEL任务；交互会话、Dify模板节点身份另审。','ExecutionDelegationReceipt',ISSUED,body='ExecutionDelegationInput',value=ISSUE_IN)},
'/execution-credentials/exchanges':{'post':op('exchangeExecutionCredential','executionIssuer','identity.execution.exchange','仅受管原生设备通道或Worker实例服务身份；可信通道证明实际调用者，并按目标专用delegation_ref、绑定及当前动作查身份权威委托；拒绝领取引导引用直接兑换。身份域先按原任务/尝试/领取/epoch查Governance当前绑定，再按原配置phase=EXECUTE复核授权；LOCAL与BACKGROUND严格隔离。只签发该委托实际目标受众的短期凭据，模型和MCP受众分离，不交供应商密钥。凭据须绑定实际持有者证明、受众、租户、环境、原执行围栏，且截止不晚于领取和委托有效期；建议最长300秒（待身份域确认）。同键仅在原凭据仍有效且现时核验通过时返回原凭据；已撤权403，原凭据失效409；禁止通过重放续期。响应及日志禁止持久保存明文Token。','CredentialReceipt',CRED,body='ExchangeInput',value=EX_IN)},
'/execution-credentials/{credential_id}/renewals':{'post':op('renewExecutionCredential','executionIssuer','identity.execution.renew','按原凭据ID及同一实际持有者证明、原引用和领取围栏申请；不替代任务续租。每次重新读取当前绑定和配置、授权源；过期/撤权/取消/旧纪元不续签。新凭据不得扩大工具选集或受众，不晚于当前租约、委托截止。原续签命令重放仅返回已持久的新凭据，不能再生成下一张。','CredentialReceipt',dict(CRED,credential_id='credential_002'),[pathid('credential_id')],'ExchangeInput',EX_IN)},
'/execution-credentials/checks':{'post':op('checkCurrentExecutionCredential','gatewayVerifier','identity.execution.check','受管网关使用独立双向TLS客户端证书，受众由服务端按证书配置绑定；请求audience只用于一致性校验。网关验证原始调用的实际持有者证明，经受保护的直连把原始不透明令牌放入Authorization: Bearer；令牌不能进请求体、URL或日志。身份域验真完整令牌、复核令牌ID与请求credential_id一致，并核对实际持有者、执行绑定、目标及签发撤销事实；重新查任务当前领取、配置和实时授权。仅凭ID或网关证书不能放行。仅本次动作检查，valid_until等于checked_at（不允许授权缓存或后续复用）；401无效/过期，403撤权，409旧纪元，503002权限源不可用。网关仍核对实际工具与用量准入。','CredentialCheckResult',PER,body='CredentialCheckInput',value=check_input(PER,'fixture_device_proof'))}}
# Validation is a fresh read-like POST, not idempotent issuance and not a replayable permit.
check=I_PATHS['/execution-credentials/checks']['post'];check['parameters']=[p for p in check['parameters'] if p['name']!='Idempotency-Key'];check['description']=check['description'].split(' 同一权威动作')[0]
BG_PER=dict(PER,credential_id=BG_CRED['credential_id'],binding=BB,target=BG_TARGET,execution_subject_ref=WB['worker_ref'])
MCP_PER=dict(PER,credential_id=MCP_CRED['credential_id'],audience=MCP_CRED['audience'],target=MCP_TARGET)
cc=check['requestBody']['content']['application/json'];cc['examples']={'local':{'value':cc.pop('example')},'background':{'value':check_input(BG_PER,'fixture_worker_proof')},'mcp':{'value':check_input(MCP_PER,'fixture_device_proof')}};variants(check,local=PER,background=BG_PER,mcp=MCP_PER)
issue=I_PATHS['/execution-delegations']['post'];issue['requestBody']['content']['application/json']['examples']={'local':{'value':issue['requestBody']['content']['application/json'].pop('example')},'background':{'value':BG_ISSUE},'mcp':{'value':MCP_ISSUE}};variants(issue,local=ISSUED,background=BG_ISSUED,mcp=MCP_ISSUED)
ex=I_PATHS['/execution-credentials/exchanges']['post'];ex['requestBody']['content']['application/json']['examples']={'local':{'value':ex['requestBody']['content']['application/json'].pop('example')},'background':{'value':BG_IN},'mcp':{'value':MCP_IN}};variants(ex,local=CRED,background=BG_CRED,mcp=MCP_CRED)
# Align to the actual identity-api route registry; native and workload exchange are separate.
renew=I_PATHS['/execution-credentials/{credential_id}/renewals']['post'];renew_desc=renew['description'].split(' 同一权威动作')[0]
issue['operationId']='issueRuntimeDelegation';issue['security']=[{'delegationIssuer':[]}]
check['operationId']='verifyGatewayToken'
ex['description']+=' EXCHANGE模式 prior_credential_id=null；RENEW模式按prior_credential_id办理：'+renew_desc
native=copy.deepcopy(ex);native['operationId']='exchangeNativeGatewayToken';native['security']=[{'nativeIssuer':[]}];native['description']+=' 仅受管原生LOCAL设备直接调用。拒绝Worker工作负载、BFF或React调用。'
nc=native['requestBody']['content']['application/json'];nc['examples']={'local':{'value':EX_IN},'mcp':{'value':MCP_IN},'renew':{'value':dict(EX_IN,mode='RENEW',prior_credential_id=CRED['credential_id'])}};variants(native,local=CRED,mcp=MCP_CRED,renew=dict(CRED,credential_id='credential_002'))
workload=copy.deepcopy(ex);workload['operationId']='exchangeWorkloadGatewayToken';workload['security']=[{'workloadIssuer':[]}];workload['description']+=' 本分册仅BACKGROUND Worker当前工作负载，不接收员工登录令牌；Dify节点分支另审。'
wc=workload['requestBody']['content']['application/json'];wc['examples']={'background':{'value':BG_IN},'renew':{'value':dict(BG_IN,mode='RENEW',prior_credential_id=BG_CRED['credential_id'])}};variants(workload,background=BG_CRED,renew=dict(BG_CRED,credential_id='credential_bg_002'))
I_PATHS={'/internal/v1/identity/runtime-delegations':{'post':issue},'/api/v1/identity/gateway-token-exchanges':{'post':native},'/internal/v1/identity/gateway-token-exchanges':{'post':workload},'/internal/v1/identity/gateway-token-verifications':{'post':check}}
# Reuse the four identity routes. Context kinds are mutually exclusive and checked at runtime against the actual owner.
IFENCE=obj(context=ref('InteractiveExecutionContext'),effective_runtime_config_ref=ref('RuntimeConfigRef'))
NFENCE=obj(context=ref('DifyNodeContext'),effective_runtime_config_ref=ref('RuntimeConfigRef'))
IF=dict(context=IC,effective_runtime_config_ref=IEFF); NF=dict(context=NC,effective_runtime_config_ref=NEFF)
IT=dict(kind='MODEL_GATEWAY',runtime_config_ref=IEFF); NT=dict(kind='MODEL_GATEWAY',runtime_config_ref=NEFF)
IMT=dict(kind='MCP_GATEWAY',runtime_config_ref=IEFF,resource_ids=['res_orders']); NMT=dict(kind='MCP_GATEWAY',runtime_config_ref=NEFF,resource_ids=['res_orders'])
I_FIELDS.update(TaskExecutionFence=EXEC,InteractiveExecutionContext=INTERACTIVE_CONTEXT,DifyNodeContext=NODE_CONTEXT,InteractiveExecutionFence=IFENCE,DifyNodeFence=NFENCE)
I_FIELDS['ExecutionFence']={'oneOf':[ref('TaskExecutionFence'),ref('InteractiveExecutionFence'),ref('DifyNodeFence')]}
branches=[('HARNESS','TaskRuntimeContext'),('WORKER','TaskRuntimeContext'),('HARNESS','InteractiveExecutionContext'),('DIFY','DifyNodeContext')]
I_FIELDS['ExecutionDelegationInput']={'oneOf':[obj(execution_subject={'const':s},context=ref(c),target=ref('RuntimeTarget')) for s,c in branches]}
I_FIELDS['ExecutionDelegationReceipt']={'oneOf':[obj(**dict(ISSUED_SCHEMA['properties'],execution_subject={'const':s},context=ref(c))) for s,c in branches]}
# Route-specific binding shapes exclude the other non-task context before authority checks.
def new_exchange(fences):
    result=copy.deepcopy(EXCHANGE);result['properties']['binding']={'oneOf':[ref(f) for f in fences]};return result
I_FIELDS['NativeExchangeInput']=new_exchange(['TaskExecutionFence','InteractiveExecutionFence'])
I_FIELDS['WorkloadExchangeInput']=new_exchange(['TaskExecutionFence','DifyNodeFence'])
for o,name in [(native,'NativeExchangeInput'),(workload,'WorkloadExchangeInput')]:
    o['requestBody']['content']['application/json']['schema']=ref(name)

def add_pair(o,name,inp,out):
    o['requestBody']['content']['application/json']['examples'][name]={'value':inp}
    o['responses']['200']['content']['application/json']['examples'][name]={'value':dict(code=0,message='success',data=out)}

NON_TASK_FIXTURES=[]
for label,sub,ctx,fence,targets,source,exchange_op,subject in [('interactive','HARNESS',IC,IF,[IT,IMT],IBIND,native,IBIND['device_ref']),('dify','DIFY',NC,NF,[NT,NMT],NBIND,workload,NBIND['workload_ref'])]:
    for target in targets:
        mcp=target['kind']=='MCP_GATEWAY';name=label+('_mcp' if mcp else '')
        delegation=dict(ISSUED,delegation_ref='delegation_'+name,execution_subject=sub,context=ctx,target=target,audience='mcp-gateway-test' if mcp else 'model-gateway-test',model_refs=[] if mcp else ISSUED['model_refs'])
        req=dict(execution_subject=sub,context=ctx,target=target)
        x=dict(binding=fence,delegation_ref=delegation['delegation_ref'],mode='EXCHANGE',prior_credential_id=None)
        token=dict(CRED,credential_id='credential_'+name,binding=fence,target=target,audience=delegation['audience'])
        permit=dict(PER,credential_id=token['credential_id'],binding=fence,target=target,audience=token['audience'],execution_subject_ref=subject)
        add_pair(issue,name,req,delegation);add_pair(exchange_op,name,x,token)
        add_pair(exchange_op,name+'_renew',dict(x,mode='RENEW',prior_credential_id=token['credential_id']),dict(token,credential_id=token['credential_id']+'_renew'))
        add_pair(check,name,check_input(permit,'fixture_'+name+'_proof'),permit)
        NON_TASK_FIXTURES.append((req,delegation,x,token,permit,source))
issue['description']=issue['description'].replace('此稿仅MODEL任务；交互会话、Dify模板节点身份另审。','INTERACTIVE仅HARNESS原生设备：控制面代理原会话，独立读取non-task-runtime-config-checks确认当前平台会话、会话归属和本轮合成引用；不使用任务预算。DIFY_NODE仅真实DIFY工作负载直连，先查原派发及当前节点围栏、具名员工归因和模板锁定配置，再读非任务配置；禁止根任务null配置或流程变量授予执行权。当前自主应用分支拒绝，不能由失效员工授权降级。')
for o in [native,workload,check]:
    o['description']+=' 对TASK保留原领取核验；对INTERACTIVE或DIFY_NODE不查任务领取，而调用non-task-runtime-config-checks按原会话/节点、配置及可信实际持有者复核。凭据上界不晚于该会话配置或节点有效期及委托，原引用不能跨会话/节点/受众复用。每次新物理调用及实际出站前重验；关闭/撤权/节点失效拒绝，未知不放行或重发。'
native['description']=native['description'].replace('仅受管原生LOCAL设备直接调用。','仅受管原生LOCAL设备直接调用，允许TASK与INTERACTIVE；不允许DIFY_NODE。')
workload['description']=workload['description'].replace('本分册仅BACKGROUND Worker当前工作负载，不接收员工登录令牌；Dify节点分支另审。','仅BACKGROUND Worker当前TASK工作负载或DIFY_NODE原工作负载，不接收员工登录令牌；禁止INTERACTIVE。')
# Autonomous work uses its own variant on the existing workload routes, not employee renewal or native exchange.
from generate_task_runtime_review import APP_NODE
APP_BINDING=obj(context=ref('AutonomousDifyContext'),effective_runtime_config_ref=ref('RuntimeConfigRef'),grant_ref=ref('Ref'),grant_revision=UINT,dispatch_operation_id=ID,physical_target=ref('AppExecutionTarget'))
I_FIELDS.update(AutonomousDifyContext=APP_NODE,AppExecutionTarget=APP_TARGET,AutonomousExecutionFence=APP_BINDING)
I_FIELDS['ExecutionFence']['oneOf'].append(ref('AutonomousExecutionFence'))
I_FIELDS['WorkloadExchangeInput']['properties']['binding']['oneOf'].append(ref('AutonomousExecutionFence'))
I_FIELDS['ExecutionDelegationInput']['oneOf'].append(obj(execution_subject={'const':'DIFY_APP'},context=ref('AutonomousDifyContext'),target=ref('RuntimeTarget'),physical_target=ref('AppExecutionTarget')))
I_FIELDS['ExecutionDelegationReceipt']['oneOf'].append(obj(**dict(ISSUED_SCHEMA['properties'],execution_subject={'const':'DIFY_APP'},context=ref('AutonomousDifyContext'),binding=ref('AutonomousExecutionFence'))))
I_FIELDS['CredentialCheckResult']={'oneOf':[{'allOf':[PERMIT,{'properties':{'binding':{'not':ref('AutonomousExecutionFence')}}}]},obj(**dict(PERMIT['properties'],employee_id=NULL,binding=ref('AutonomousExecutionFence'),app_ref=ID,workload_ref=ID,budget_policy_ref=ref('Ref')))]}
APP_ID_FIXTURES={}
for label,physical in [('app_model',APP_MODEL),('app_mcp',APP_MCP)]:
    e=APP_RESULT;ctx=e['context'];cfg=e['effective_runtime_config_ref'];mcp=physical['kind']=='MCP_GATEWAY'
    target=dict(kind=physical['kind'],runtime_config_ref=cfg)
    if mcp:target['resource_ids']=[physical['resource_ref']['id']]
    binding=dict(context=ctx,effective_runtime_config_ref=cfg,grant_ref=e['grant_ref'],grant_revision=e['grant_revision'],dispatch_operation_id=e['dispatch_operation_id'],physical_target=physical)
    audience='mcp-gateway-test' if mcp else 'model-gateway-test'
    delegation=dict(ISSUED,delegation_ref='delegation_'+label,execution_subject='DIFY_APP',audience=audience,context=ctx,target=target,binding=binding,model_refs=[] if mcp else ISSUED['model_refs'])
    req=dict(execution_subject='DIFY_APP',context=ctx,target=target,physical_target=physical)
    x=dict(binding=binding,delegation_ref=delegation['delegation_ref'],mode='EXCHANGE',prior_credential_id=None)
    token=dict(CRED,credential_id='credential_'+label,binding=binding,target=target,audience=audience)
    permit=dict(PER,credential_id=token['credential_id'],binding=binding,target=target,audience=audience,employee_id=None,execution_subject_ref=e['execution_subject_ref'],app_ref=e['app_ref'],workload_ref=e['workload_ref'],budget_policy_ref=e['budget_policy_ref'],authorization_ref='app_decision_002' if mcp else e['authorization_ref'])
    add_pair(issue,label,req,delegation);add_pair(workload,label,x,token)
    add_pair(workload,label+'_renew',dict(x,mode='RENEW',prior_credential_id=token['credential_id']),dict(token,credential_id=token['credential_id']+'_renew'))
    add_pair(check,label,check_input(permit,'fixture_'+label+'_proof'),permit)
    APP_ID_FIXTURES[physical['kind']]=(req,delegation,x,token,permit)
issue['description']=issue['description'].replace('当前自主应用分支拒绝，不能由失效员工授权降级。','DIFY_APP只接受实际受管工作负载直连并读取自主查证接口，锁原配置、授权修订、派发和确切模型或单一MCP工具；失效员工授权不能降级。')
workload['description']+=' DIFY_APP仅工作负载通道；兑换和续签复核自主授权、预算策略及原持有者；原引用不跨应用、节点、工具或受众，截止不晚于授权、节点、委托和本次签发时间加允许的凭据时长上限。'
check['description']+=' DIFY_APP逐次复核实际请求与原凭据的精确目标、工作负载及当前应用授权，使用自主查证接口；仅返回employee_id=null、应用和预算策略的当前授权事实，不授予发送权，权限依赖失效禁止新调用。'
I=spec(I_PATHS,I_FIELDS,'独立身份权威 / 四类执行凭据（拟议）',{'delegationIssuer':'控制面可信设备代理或直接Worker/Dify服务身份；按独立上下文围栏和目标签发','nativeIssuer':'受管原生LOCAL设备及持有者证明，独立于控制面令牌','workloadIssuer':'Worker或Dify真实工作负载身份及持有者证明','gatewayVerifier':'受管网关专用服务受众；网关须先验证实际访问凭据及发送者证明'})
check['security']=[{'gatewayVerifier':[],'originalGatewayToken':[]}]
I['components']['securitySchemes']['gatewayVerifier']={
    'type':'mutualTLS','description':'受管网关证书，经信任链和叶证书固定校验。模型与MCP证书及受众互斥。'}
I['components']['securitySchemes']['originalGatewayToken']={
    'type':'http','scheme':'bearer','description':'原始运行访问令牌，不透明；不是网关自己的服务凭据。'}
I['servers']=[{'url':'/'}];I['x-route-review']='方法/路径及operationId沿用access/dashu-identity/internal/identity/http.go已保留路由；续签复用各自exchange路径的RENEW分支。真实持有证明、撤权、Dify原派发绑定及自主应用分支仍待权威负责人确认。'

# Adapter evidence is separate from the governance active pointer; exact stable dispatch per target.
GEN=PS['Binding']['properties']['generation']
TARGET_IN=obj(operation_id=ID,binding_id=ID,action=en('PUBLISH','ROLLBACK','DISABLE','ENABLE'),block_id=NID,resource_version_id=ID,binding_version_id=ID,resource_digest=DIG,binding_digest=DIG,input_digest=DIG,consumption_ref=ID,target_ref=ID,expected_generation=GEN)
TARGET_IN['if']={'properties':{'action':{'const':'ENABLE'}}};TARGET_IN['then']={'properties':{'block_id':ID}};TARGET_IN['else']={'properties':{'block_id':NULL}}
TI=dict(operation_id=AUTH['id'],binding_id=AUTH['binding_id'],action=START['action'],block_id=None,resource_version_id=START['resource_version_id'],binding_version_id=START['binding_version_id'],resource_digest=PLAN['resource_digest'],binding_digest=PLAN['binding_digest'],input_digest=AUTH['input_digest'],consumption_ref=WAIT['consumption_ref'],target_ref=PLAN['targets'][0]['target_ref'],expected_generation=AUTH['expected_generation'])
ACTION='target_action_001'
TARGET_RECEIPT=obj(**TARGET_IN['properties'],target_action_id=ID,state=en('NOT_APPLIED','UNKNOWN','VERIFIED'),evidence_ref=NID,observed_at=TIME)
TARGET_RECEIPT['if']={'properties':{'state':{'const':'VERIFIED'}}};TARGET_RECEIPT['then']={'properties':{'evidence_ref':ID}}
TR=dict(TI,target_action_id=ACTION,state='UNKNOWN',evidence_ref=None,observed_at=NOW)
TV=dict(TR,state='VERIFIED',evidence_ref=OK['receipts'][0]['readback_evidence_ref'])
ENF=obj(binding_id=ID,target_ref=ID,generation=UINT,block_id=ID,state=en('DENIED_CONFIRMED','UNKNOWN'),evidence_ref=NID,observed_at=TIME)
ENF['if']={'properties':{'state':{'const':'DENIED_CONFIRMED'}}};ENF['then']={'properties':{'evidence_ref':ID}}
EF=dict(binding_id=LOCK['id'],target_ref='gateway_entry_001',generation=LOCK['generation'],block_id=LOCK['block_id'],state='UNKNOWN',evidence_ref=None,observed_at=NOW)
EV=dict(EF,state='DENIED_CONFIRMED',evidence_ref='deny_proof_001')
P_FIELDS={'TargetActionInput':TARGET_IN,'TargetActionReceipt':TARGET_RECEIPT,'EnforcementEvidence':ENF}
p='/target-actions/{target_action_id}'
P_PATHS={p:{'post':op('applyTargetAction','deliveryAdapter','target.action.apply','仅发布域调用已登记目标适配器。按原操作、目标、动作、资源/绑定版本及双方摘要、消费回执及预期代次逐次核验权威派发和现时阻断。适配器须由发布域已锁定的原计划读取目标配置、不可变制品及证据，不从此请求允许任意地址或篡改计划；ENABLE只接受当前block_id且不用于提前解除入口围栏。先持久唯一target_action_id与规范输入；同ID异参拒绝，丢响应只查原动作。只有能证实源端原物理标识去重且当下门禁允许才可在原动作恢复；不满足则保持UNKNOWN，禁止自动重发。适配器返回VERIFIED须独立读回目标实际版本/配置及证据，不代表治理活动指针已写入。','TargetActionReceipt',TR,[pathid('target_action_id')],'TargetActionInput',TI),
'get':op('readTargetAction','deliveryAdapter','target.action.read','按原动作读取权威目标最小回执并独立核实，与原派发输入及观察时目标事实匹配。UNKNOWN不表示未执行；NOT_APPLIED只在有可信证据且原发送被永久围栏时提供。若源不可确认返回503/504或UNKNOWN，不得用旧目标回执确认新操作。','TargetActionReceipt',TV,[pathid('target_action_id')])},
'/delivery-bindings/{binding_id}/entrances/{target_ref}/enforcement':{'get':op('readEntranceEnforcement','deliveryAdapter','target.enforcement.read','仅发布域查已登记必需运行入口。按原绑定和当前代次、block_id、环境/泳道读取入口实际拒绝行为的可信证据；配置写入/探测成功不等于真实拒绝。任一不匹配、不可确认或过时证据均UNKNOWN或错误；只有治理确认全部必需入口当前代次拒绝后才写CONFIRMED。旧代次及普通发布结果不能解除治理锁。','EnforcementEvidence',EF,[pathid('binding_id'),pathid('target_ref'),params('generation','query',UINT,'原阻断代次',True),params('block_id','query',ID,'原阻断标识',True)])}}
variants(P_PATHS[p]['get'],unknown=TR,verified=TV)
variants(P_PATHS['/delivery-bindings/{binding_id}/entrances/{target_ref}/enforcement']['get'],unknown=EF,confirmed=EV)
P=spec(P_PATHS,P_FIELDS,'发布目标适配器 / 物理动作及运行入口核验证据（拟议）',{'deliveryAdapter':'仅发布域到登记适配器的独立受众；实际目标协议、证据真实性及幂等能力待确认'})

# Assertions join actual fixtures across contracts, not mock service responses or a runtime state test.
def cross_checks():
    # Read generated cross-domain artifacts, not only constants from one generator.
    catalog=yaml.safe_load((GOV/'openapi.resource-catalog-v1-review.yaml').read_text())
    runtime=yaml.safe_load((GOV/'openapi.runtime-config-v1-review.yaml').read_text())
    meter=yaml.safe_load((GOV/'openapi.metering-recovery-v1-review.yaml').read_text())
    cat=success(catalog['paths']['/catalog']['get'],'getRuntimeCatalog')
    configs=cases(runtime['paths']['/runtime-configs/{config_id}/versions/{version_id}']['get']['responses']['200']['content']['application/json'])
    profile=configs[0]['data'];bgprofile=configs[1]['data'];items={x['resource_id']:x for x in cat['items']}
    assert profile['base_runtime_config_ref']==items['res_model']['runtime_config_ref']
    for k in ('environment_ref','lane_key','project_ref','engine'):assert profile[k]==cat[k]
    assert profile['logical_model_id']==items['res_model']['logical_model_id']
    for f in profile['binding_fences']:
        x=items[f['resource_ref']['id']];assert f['resource_ref']==dict(id=x['resource_id'],version_id=x['version_id'],digest=x['digest']) and f['binding_id']==x['binding_id'] and f['generation']==x['binding_generation']
    assert {f['resource_ref']['id'] for f in profile['binding_fences']}=={profile['model_resource_ref']['id'],*(x['resource_ref']['id'] for x in profile['runtime_resources'])}
    for x in profile['runtime_resources']:assert set(x['tool_keys'])<=set(items[x['resource_ref']['id']]['tool_keys'])
    assert bgprofile['execution_mode']=='BACKGROUND' and bgprofile['effective_runtime_config_ref']==BB['effective_runtime_config_ref']
    assert profile['effective_runtime_config_ref']==LB['effective_runtime_config_ref']
    desktop_preview=OPS['previewTask'][2];desktop_submit=OPS['startTask'][2];internal_preview=T['paths']['/task-drafts/preview']['post']
    assert request(desktop_preview)==request(internal_preview) and request(desktop_submit)==request(T['paths']['/tasks']['post'])
    assert success(desktop_preview,'previewTask')['effective_runtime_config_ref']==profile['effective_runtime_config_ref']
    assert success(OPS['getTask'][2],'getTask')['runtime_config_ref']==LB['effective_runtime_config_ref']
    assert success(OPS['claimTask'][2],'claimTask')==LEASE
    root='/usage/invocations/{invocation_id}'
    reserve=meter['paths'][root+'/reservations']['post'];rv=cases(reserve['requestBody']['content']['application/json'])[0];held=cases(reserve['responses']['201']['content']['application/json'])[0]['data']
    assert all(rv[k]==LB[k] for k in BIND_KEYS)
    assert profile['model_resource_ref']==dict(id=rv['resource_id'],version_id=rv['version_id'],digest=rv['resource_digest'])
    assert rv['binding_id']==profile['binding_fences'][0]['binding_id'] and rv['binding_generation']==profile['binding_fences'][0]['generation'] and rv['model_ref']==profile['logical_model_id'] and rv['tool_key'] is None
    assert rv['project_ref']==profile['project_ref']==QUOTA_INPUT['scope']['project_ref'] and QUOTA_INPUT['account_id'] in held['account_refs']
    admission=meter['paths'][root+'/admissions']['post'];grant=admission['responses']['200']['headers']['X-Send-Grant'];admitted=success(admission,'admitInvocation')
    unknown=success(meter['paths'][root+'/reservation']['get'],'readReservation');settled=success(meter['paths'][root+'/settlements']['post'],'settleInvocation')
    assert held['reservation_id']==admitted['reservation_id']==unknown['reservation_id']==settled['reservation_id']==request(admission)['reservation_id']
    assert admitted['dispatch_id']==unknown['dispatch_id']==settled['dispatch_id']==request(admission)['dispatch_id']
    assert grant['example']=='granted' and grant['x-replay-example']=='not-granted'
    assert unknown['actual_units'] is None and unknown['held_units']==held['held_units'] and settled['held_units']=='0'
    report=success(meter['paths'][root]['get'],'getUsage');balance=success(meter['paths']['/quota-accounts/{account_id}/balance']['get'],'getQuotaBalance')
    assert report['resource_id']==rv['resource_id'] and report['model_ref']==rv['model_ref'] and report['task_id']==rv['task_id'] and report['settled'] is None
    assert report['employee_id']==PER['employee_id']==BD['employee_id']==WB['employee_id'] and report['project_ref']==PER['project_ref']==QUOTA_INPUT['scope']['project_ref']
    assert report['execution_subject_ref']==PER['execution_subject_ref']==BD['device_ref'] and PER['environment_ref']==cat['environment_ref'] and PER['lane_key']==cat['lane_key']
    assert balance['account_id'] in held['account_refs'] and balance['reserved']==unknown['held_units'] and balance['config_revision']==QUOTA_INPUT['baseline_config_revision']
    # Same account selector, not engine-specific keys: remaining 900 cannot fund two competing 600-unit calls.
    from decimal import Decimal
    assert Decimal(balance['remaining'])>=Decimal('600') and Decimal(balance['remaining'])<2*Decimal('600')
    assert LB['effective_runtime_config_ref']==EFF and BB['effective_runtime_config_ref']==WB['effective_runtime_config_ref']
    assert BD['delegation_ref']==LEASE['delegation_ref'] and WB['delegation_ref']==WL['delegation_ref']
    assert EX_IN['delegation_ref']==ISSUED['delegation_ref']!=LEASE['delegation_ref'] and BG_IN['delegation_ref']==BG_ISSUED['delegation_ref']!=WL['delegation_ref']
    assert EX_IN['binding']['epoch']==BD['epoch'] and BG_IN['binding']['epoch']==WB['epoch']
    assert MCP_CRED['audience']!=CRED['audience'] and MCP_CRED['target']['resource_ids']==['res_orders']
    pub=OPS['delegateHarness'][2]; assert request(pub)==ISSUE_IN
    assert success(pub,'delegateHarness')==ISSUED
    assert QUOTA_OWN['input_digest']==CHANGE_APPROVAL['input_digest']==request(Q_SPEC['paths']['/quota-change-requests/{approval_id}/fulfillments']['post'])['input_digest']
    assert QUOTA_CREATE['object_version']==QUOTA_INPUT['baseline_config_revision']!=BAL['config_revision']
    assert NOW<CRED['expires_at']<=EXPIRES and PER['valid_until']==PER['checked_at']
    assert CREATE['input_digest']==START['input_digest']==PLAN['input_digest']
    assert CONSUME['approval_id']==START['approval_id']==OWN['approval_id']
    assert OWN['consumer_operation_id']==AUTH['id']==TI['operation_id'] and OWN['consumption_ref']==WAIT['consumption_ref']==TI['consumption_ref']
    assert AUTH['consumption_ref'] is None and OTHER['consumption_ref'] is None and NOT['consumption_ref'] is None
    published_receipt=OK['receipts'][0]
    assert TV['evidence_ref']==published_receipt['readback_evidence_ref'] and TV['evidence_ref']!=published_receipt['apply_evidence_ref']
    assert OK['verified_generation']==TI['expected_generation']+1
    assert EF['generation']==LOCK['generation']==EV['generation'] and EF['block_id']==LOCK['block_id']==EV['block_id']
    def invalid(schema,value,ss):
        try:validate(schema,value,ss)
        except AssertionError:return
        raise AssertionError(value)
    invalid(RECEIPT,dict(OWN,consumption_ref=None),A_FIELDS)
    invalid(RECEIPT,dict(OTHER,consumption_ref=OWN['consumption_ref']),A_FIELDS)
    invalid(TARGET_RECEIPT,dict(TV,evidence_ref=None),P_FIELDS)
    invalid(ENF,dict(EV,evidence_ref=None),P_FIELDS)
    invalid(TARGET_IN,dict(TI,action='ENABLE'),P_FIELDS)
    task_schemas=T['components']['schemas'];pull=T['paths']['/worker-claims']['post']['responses']['200']['content']['application/json'];claimed=copy.deepcopy(cases(pull)[0]['data']);claimed['input']['execution_mode']='LOCAL'
    invalid(task_schemas['WorkerPullResult'],claimed,task_schemas)
    invalid(task_schemas['TaskExecutionBinding'],dict(WB,execution_mode='LOCAL'),task_schemas)
    invalid(EXCHANGE,dict(EX_IN,mode='RENEW'),I_FIELDS|{'RuntimeConfigRef':PS['RuntimeConfigRef']})
    # Join independent generated non-task authority artifacts and metering, including realm isolation.
    task_contract=yaml.safe_load((GOV/'openapi.task-coordination-v1-review.yaml').read_text())
    node_op=task_contract['paths']['/workflow-instances/{workflow_instance_id}/node-executions/{node_attempt_id}/execution-binding']['get']
    node_binding=success(node_op,'readDifyNodeExecutionBinding')
    interactive_binding=success(runtime['paths']['/interactive-runtime-config-resolutions']['post'],'resolveInteractiveRuntimeConfig')
    non_task=runtime['paths']['/non-task-runtime-config-checks']['post'];profiles={p['data']['binding']['context']['kind']:p['data'] for p in cases(non_task['responses']['200']['content']['application/json'])}
    assert profiles['INTERACTIVE']['binding']==interactive_binding==IBIND and profiles['DIFY_NODE']['binding']==node_binding==NBIND
    assert success(runtime['paths']['/interactive-runtime-sessions/{session_id}/closures']['post'],'closeInteractiveRuntimeSession')['session_id']==IC['session_id']
    meter_examples={x['channel']+'_'+(x['non_task_context']['kind'] if x['non_task_context'] else 'TASK')+('_MCP' if x['tool_key'] else ''):x for x in cases(reserve['requestBody']['content']['application/json'])}
    for req,delegation,exchange,credential,permit,binding in NON_TASK_FIXTURES:
        kind=req['context']['kind']; profile=profiles[kind]['configuration']; target=req['target']
        assert binding==profiles[kind]['binding'] and req['context']==binding['context']==exchange['binding']['context']
        assert target['runtime_config_ref']==binding['effective_runtime_config_ref']==profile['effective_runtime_config_ref']==exchange['binding']['effective_runtime_config_ref']==permit['binding']['effective_runtime_config_ref']
        assert delegation['delegation_ref']==exchange['delegation_ref'] and credential['credential_id']==permit['credential_id'] and credential['audience']==permit['audience']==delegation['audience']
        assert credential['target']==permit['target']==target and NOW<credential['expires_at']<=binding['expires_at']
        assert permit['valid_until']==permit['checked_at'] and all(permit[k]==binding[k] for k in ('employee_id','tenant_ref','project_ref','environment_ref','lane_key'))
        assert permit['execution_subject_ref']==binding.get('device_ref',binding.get('workload_ref'))
        mcp=target['kind']=='MCP_GATEWAY';m=meter_examples[req['execution_subject']+'_'+kind+('_MCP' if mcp else '')]
        assert m['non_task_context']==req['context'] and m['effective_runtime_config_ref']==target['runtime_config_ref']
        assert m['task_id']==binding.get('task_id') and all(m[k] is None for k in ('attempt_id','claim_id','epoch')) and m['project_ref']==permit['project_ref']
        f=next(x for x in profile['binding_fences'] if x['resource_ref']['id']==m['resource_id']);assert m['resource_digest']==f['resource_ref']['digest'] and m['version_id']==f['resource_ref']['version_id'] and m['binding_id']==f['binding_id'] and m['binding_generation']==f['generation']
        if mcp:
            assert set(target['resource_ids'])=={x['resource_ref']['id'] for x in profile['runtime_resources']} and delegation['model_refs']==[]
            assert m['model_ref'] is None and m['tool_key'] in next(x['tool_keys'] for x in profile['runtime_resources'] if x['resource_ref']['id']==m['resource_id'])
        else:assert m['model_ref']==profile['logical_model_id'] and m['tool_key'] is None and m['resource_id']==profile['model_resource_ref']['id']
        if kind=='INTERACTIVE':
            validate(pub['requestBody']['content']['application/json']['schema'],req,PS);validate(PS['Delegation'],delegation,PS)
        else:invalid(pub['requestBody']['content']['application/json']['schema'],req,PS)
    ss=I['components']['schemas'];ms=meter['components']['schemas'];rs=runtime['components']['schemas']
    invalid(ss['ExecutionDelegationInput'],dict(NON_TASK_FIXTURES[2][0],execution_subject='HARNESS'),ss)
    invalid(ss['ExecutionDelegationInput'],dict(NON_TASK_FIXTURES[0][0],execution_subject='WORKER'),ss)
    invalid(ss['NativeExchangeInput'],NON_TASK_FIXTURES[2][2],ss)
    invalid(ss['WorkloadExchangeInput'],NON_TASK_FIXTURES[0][2],ss)
    invalid(ss['ExecutionFence'],dict(IF,claim_id='invented_claim'),ss)
    invalid(ss['DifyNodeFence'],dict(NF,context=dict(NC,node_epoch=0)),ss)
    invalid(rs['NonTaskConfigCheckInput'],dict(context=context(LB),effective_runtime_config_ref=EFF),rs)
    invalid(rs['NonTaskConfigCheckResult'],dict(binding=NBIND,configuration=IPROFILE),rs)
    mi=meter_examples['HARNESS_INTERACTIVE'];mn=meter_examples['DIFY_DIFY_NODE']
    invalid(ms['ReserveInput'],dict(mi,claim_id='invented_claim'),ms)
    invalid(ms['ReserveInput'],dict(mn,epoch=1),ms)
    invalid(ms['ReserveInput'],dict(mn,non_task_context=dict(NC,node_epoch=0)),ms)
    invalid(ms['ReserveInput'],dict(mn,task_id=None),ms)
    invalid(ms['ReserveInput'],dict(mn,effective_runtime_config_ref=None),ms)
    invalid(ms['ReserveInput'],dict(mi,channel='DIFY'),ms)
    invalid(ms['ReserveInput'],dict(mi,channel='GATEWAY'),ms)
    invalid(ms['ReserveInput'],dict(mi,tool_key='orders.read'),ms)
    invalid(ms['ReserveInput'],dict(mi,model_ref=None),ms)
    # The new app evidence contract must not silently enable employee-shaped execution or metering.
    app=runtime['paths']['/autonomous-dify-node-authorization-checks']['post'];app_receipts=cases(app['responses']['200']['content']['application/json'])
    dispatched=cases(task_contract['paths'][APP_DISPATCH_PATH]['get']['responses']['200']['content']['application/json']);verified=dispatched[0]['data']
    manifest=APP_CREATE['grant']; approval=APP_SOURCE['approval']
    assert APP_CONSUME['source_command_id']==APP_SOURCE['source_command_id'] and APP_CONSUME['approval_id']==approval['id']==APP_CONSUMED['approval_id']
    assert all(APP_CONSUME[k]==APP_CREATE[k] for k in APP_CREATE)
    assert manifest['baseline_grant_revision'] is None and verified['grant_revision']==1
    def joined(e,d,c):
        # Fixture invariant only: authority effect, ownership, current scope and grant equality cannot be inferred from HTTP 200.
        comparable=('app_ref','execution_subject_ref','employee_id','tenant_ref','environment_ref','lane_key','project_ref','task_id','dispatch_operation_id','trigger','grant_ref','grant_revision','approval_consumption_ref','template_ref','budget_policy_ref','workload_ref')
        return (d['status']=='VERIFIED' and bool(d['source_evidence_ref']) and d['origin']=='AUTONOMOUS_APP' and d['runtime_profile']=='TEMPLATE_NODES'
            and all(e[k]==d[k] for k in comparable) and e['employee_id'] is None
            and all(e[k]==manifest[k] for k in ('app_ref','execution_subject_ref','owner_ref','template_ref','budget_policy_ref'))
            and all(e[k]==v for k,v in APP_CREATE['scope'].items()) and e['expires_at']<=manifest['valid_until']
            and e['target'] in manifest['allowed_targets'] and e['trigger']['kind']==manifest['trigger_kind'] and e['trigger']['source_ref']==manifest['trigger_source_ref']
            and d['workflow_instance_id']==e['context']['workflow_instance_id'] and d['workflow_run_id']==e['context']['workflow_run_id']
            and c['disposition']=='CONSUMED_BY_THIS_COMMAND' and c['consumption_ref']==e['approval_consumption_ref']
            and c['consumer_operation_id']==d['activation_operation_id'] and c['action']==APP_APPROVAL_ACTION
            and dict(id=approval['object_id'],version_id=approval['object_version'],digest=c['input_digest'])==e['grant_ref'])
    for value in app_receipts:
        evidence=value['data'];ctx=evidence['context'];cfg=evidence['effective_runtime_config_ref'];assert evidence['employee_id'] is None and ctx['kind']=='DIFY_APP_NODE'
        assert joined(evidence,verified,APP_CONSUMED)
        for pending in dispatched[1:]:assert not joined(evidence,pending['data'],APP_CONSUMED)
        for mismatch in (dict(verified,source_evidence_ref=None),dict(verified,workflow_run_id='unrelated_run'),dict(verified,grant_revision=2),dict(verified,activation_operation_id='unrelated_activation')):assert not joined(evidence,mismatch,APP_CONSUMED)
        assert not joined(evidence,verified,dict(APP_CONSUMED,input_digest=CREATE['input_digest']))
        assert not joined(evidence,verified,dict(APP_CONSUMED,disposition='CONSUMED_BY_OTHER_COMMAND',consumption_ref=None))
        assert not joined(dict(evidence,target=dict(evidence['target'],binding_generation=99)),verified,APP_CONSUMED)
        invalid(ss['ExecutionDelegationInput'],dict(execution_subject='DIFY',context=ctx,target=NT),ss)
        invalid(ss['WorkloadExchangeInput'],dict(NON_TASK_FIXTURES[2][2],binding=dict(context=ctx,effective_runtime_config_ref=cfg)),ss)
        req,delegation,x,token,permit=APP_ID_FIXTURES[evidence['target']['kind']]
        assert req['context']==ctx and req['physical_target']==evidence['target']
        assert delegation['binding']==x['binding']==token['binding']==permit['binding']
        assert token['target']==req['target']==permit['target'] and token['credential_id']==permit['credential_id']
        assert x['binding']['physical_target']==evidence['target'] and token['target']['runtime_config_ref']==cfg
        assert x['delegation_ref']==delegation['delegation_ref'] and token['audience']==permit['audience']==delegation['audience']
        assert NOW<token['expires_at']<=evidence['expires_at'] and permit['valid_until']==permit['checked_at']
        assert permit['employee_id'] is None and all(permit[k]==evidence[k] for k in ('app_ref','execution_subject_ref','workload_ref','budget_policy_ref','authorization_ref'))
        invalid(ss['NativeExchangeInput'],x,ss)
        invalid(ss['CredentialCheckResult'],dict(permit,employee_id=evidence['owner_ref']),ss)
        invalid(pub['requestBody']['content']['application/json']['schema'],req,PS)
        m=meter_examples['DIFY_DIFY_APP_NODE'+('_MCP' if evidence['target']['kind']=='MCP_GATEWAY' else '')];t=evidence['target']
        assert m['non_task_context']==ctx and m['effective_runtime_config_ref']==cfg and m['task_id']==evidence['task_id']
        assert all(m['app_binding'][k]==evidence[k]==x['binding'][k] for k in m['app_binding'])
        assert t['resource_ref']==dict(id=m['resource_id'],version_id=m['version_id'],digest=m['resource_digest']) and all(t[k]==m[k] for k in ('binding_id','binding_generation'))
        assert t.get('tool_key')==m['tool_key'] and t.get('model_ref')==m['model_ref']
        invalid(ms['ReserveInput'],dict(m,account_id='caller_account'),ms)
        invalid(ms['ReserveInput'],dict(m,employee_id=evidence['owner_ref']),ms)
        invalid(ms['ReserveInput'],dict(m,non_task_context=NC),ms)
        receipt=reserve['responses']['201']['content']['application/json']['examples']['app_mcp' if m['tool_key'] else 'app_model']['value']['data']
        assert receipt['unit']==m['bound']['unit'] and receipt['price_version']==m['bound']['price_version'] and receipt['held_units']==m['bound']['units']
        assert any(a.startswith('account_app_') for a in receipt['account_refs']) and not any(a.startswith('account_employee_') or a=='account_id_001' for a in receipt['account_refs'])
        invalid(rs['NonTaskConfigCheckInput'],dict(context=ctx,effective_runtime_config_ref=cfg),rs)
        invalid(ms['ReserveInput'],dict(mn,non_task_context=ctx,effective_runtime_config_ref=cfg),ms)
    approval_schemas=A['components']['schemas']; dispatch_schemas=task_contract['components']['schemas']
    for bad in (dict(APP_CREATE,object_kind='WORKFLOW_INSTANCE'),dict(APP_CREATE,action=START['action']),dict(APP_CREATE,scope=dict(APP_CREATE['scope'],project_ref=None)),dict(APP_CREATE,grant=dict(manifest,allowed_targets=[]))):
        invalid(approval_schemas['ApprovalCreateInput'],bad,approval_schemas)
    invalid(approval_schemas['ApprovalConsumeInput'],dict(APP_CONSUME,object_kind='RESOURCE'),approval_schemas)
    invalid(dispatch_schemas['AutonomousDifyDispatch'],dict(verified,source_evidence_ref=None),dispatch_schemas)
    invalid(dispatch_schemas['AutonomousDifyDispatch'],dict(verified,status='UNKNOWN'),dispatch_schemas)
    assert not any(p['name']=='Idempotency-Key' for p in check['parameters'])
    assert check['security']==[{'gatewayVerifier':[],'originalGatewayToken':[]}]
    schemes=I['components']['securitySchemes']
    assert schemes['gatewayVerifier']['type']=='mutualTLS'
    assert schemes['originalGatewayToken']['scheme']=='bearer'
    assert check['requestBody']['required'] is True
    assert cc['schema']==ref('CredentialCheckInput')
    for example in cc['examples'].values():
        payload=example['value']
        invalid(ss['CredentialCheckInput'],{k:v for k,v in payload.items() if k!='holder_proof_ref'},ss)
        invalid(ss['CredentialCheckInput'],dict(payload,access_token='fixture_not_a_credential'),ss)
    identity_source=ACCESS.parent/'dashu-identity/internal/identity'
    registry=(identity_source/'http.go').read_text()
    for path,ms in I_PATHS.items():
        prefix,relative=('Internal',path.removeprefix('/internal/v1/identity')) if path.startswith('/internal/') else ('Public',path.removeprefix('/api/v1/identity'))
        name=ms['post']['operationId']
        pattern=r'\{'+prefix+r' \+ "'+re.escape(relative)+r'", \[\]string\{"POST"\}, \[\]string\{([^}]+)\}'
        route=re.search(pattern,registry)
        assert route,path
        operation=route.group(1)
        if operation!=f'"{name}"':
            assert operation.isidentifier(),path
            declaration=rf'(?m)^\s*(?:const\s+)?{operation}\s*=\s*"{re.escape(name)}"\s*$'
            assert any(re.search(declaration,(identity_source/file).read_text())
                       for file in ('gateway_verification.go','worker_runtime.go')),path
    for o in [native,workload,check,A_PATHS[b]['post'],A_PATHS[b]['get'],P_PATHS['/target-actions/{target_action_id}']['post']]:
        for code in (403001,409001,503002,504001):
            assert any(x['code']==code for x in cases(o['responses'][str(code//1000)]['content']['application/json'])),(o['operationId'],code)

if __name__=='__main__':
    cli=argparse.ArgumentParser();cli.add_argument('--check',action='store_true');opt=cli.parse_args()
    cross_checks()
    for name,s in [('openapi.approval-authority-v1-review.yaml',A),('openapi.identity-execution-v1-review.yaml',I),('openapi.delivery-adapter-v1-review.yaml',P)]:
        n,c=verify(s);text=yaml.safe_dump(s,allow_unicode=True,sort_keys=False,width=145);target=ACCESS/name
        if opt.check:assert target.read_text()==text,name
        else:target.write_text(text)
        print(f'{name}: {n} operations, {c} fixed JSON examples')
    print('Authority fixtures joined: exact claim/config, original approval/consumption, target proof and block generation; static only.')
