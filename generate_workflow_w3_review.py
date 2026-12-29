"""仅生成 W3 评审契约，不向 W1 路由、运行时或权限清单注册操作。"""
import argparse
import copy
from pathlib import Path

import yaml

ROOT = Path(__file__).resolve().parent
TARGET = ROOT / 'openapi.control-v2-target.yaml'
OUTPUT = ROOT / 'openapi.workflow-w3-review.yaml'
ENGINE = ROOT.parents[1] / 'execution/dashu-workflow-engine/openapi.workflow-engine.v1.yaml'
BASE = '/workflow-definitions/{workflow_id}'
VERSION = BASE + '/versions'
DEBUG = VERSION + '/{version_id}/debug-runs'
CAPS = '/workflow-node-capabilities'


def build():
    source = yaml.safe_load(TARGET.read_text())
    engine = yaml.safe_load(ENGINE.read_text())
    paths = source['paths']
    spec = {k: source[k] for k in ('openapi', 'servers', 'security')}
    spec['info'] = {'title': '大树创作台 W3 候选增量（非运行时契约）', 'version': '1.0.0-review',
                    'description': '仅供评审；未冻结、未接线。其余任务读取、事件、成果、取消沿用 W1。'}
    models = copy.deepcopy(source['components']['schemas'])
    spec['components'] = {'securitySchemes': source['components']['securitySchemes'], 'schemas': models}
    spec['paths'] = delta = {}
    for path, field in [(BASE + '/validations', 'mode'), (VERSION, 'purpose')]:
        op = copy.deepcopy(paths[path]['post'])
        body = op['requestBody']['content']['application/json']
        body['schema']['properties'][field]['enum'].append('DEBUG')
        op['description'] = ('仅诊断当前修订，不执行；图诊断不通过仍返回 200 valid:false。' if field == 'mode'
                             else '强 If-Match 与原键封存；DEBUG 不可发布，不创建任务。')
        delta[path] = {'post': op}
    for name in ('Capability', 'CapabilityPage'):
        models[name] = copy.deepcopy(engine['components']['schemas'][name])
    models['CapabilityPage']['properties']['registry_revision']['minLength'] = 1
    models['CapabilityPage']['properties']['next_cursor'] = {'type': ['string', 'null'], 'minLength': 1}
    read = copy.deepcopy(paths['/workflow-definitions']['get'])
    read['parameters'] = [p for p in read['parameters'] if p['name'] in ('traceparent', 'cursor', 'limit')]
    success = read['responses']['200']['content']['application/json']
    success['schema']['properties']['data'] = {'$ref': '#/components/schemas/CapabilityPage'}
    success.pop('example', None)
    read.update(operationId='listWorkflowNodeCapabilities', summary='读取当前员工可见的节点能力',
                description='按类型和版本分页；修订漂移拒绝并重读，依赖故障不返回空列表。',
                **{'x-target-domain-service': 'dashu-workflow-engine',
                   'x-target-private-operation': 'GET /internal/v1/workflow-node-capabilities',
                   'x-authority': 'Engine 当前装配及编排资格'})
    delta[CAPS] = {'get': read}
    run = copy.deepcopy(paths['/tasks']['post'])
    ids = paths[VERSION + '/{version_id}']['get']['parameters']
    run['parameters'] = [p for p in ids if p['in'] == 'path'] + run['parameters']
    run['requestBody']['content']['application/json'] = {
        'schema': {'type': 'object', 'required': ['input_values'], 'additionalProperties': False,
                   'properties': {'input_values': {'type': 'object'}, 'material_refs': {
                       'type': 'array', 'items': {'$ref': '#/components/schemas/Ref'}, 'default': []}}},
        'example': {'input_values': {}, 'material_refs': []}}
    run.update(operationId='startWorkflowDebug', summary='提交确切 DEBUG 版本试运行',
               description='仅任务中心持久受理后返回 202；不创建正式实例或审批。非 DEBUG 版本拒绝。'
               '原键同参恢复原回执，异参 409002；撤权拒绝。Location 为 /api/v2/task-operations/{operation_id}。')
    run.pop('x-target-private-operation', None)
    reply = run['responses']['202']
    reply['headers']['Location']['schema']['pattern'] = '^/api/v2/task-operations/[^/]+$'
    success = reply['content']['application/json']
    success['example']['data']['status'] = 'ACCEPTED'
    models['DebugAccepted'] = copy.deepcopy(models['TaskAccepted'])
    models['DebugAccepted']['properties']['status'] = {'type': 'string', 'const': 'ACCEPTED'}
    success['schema']['properties']['data'] = {'$ref': '#/components/schemas/DebugAccepted'}
    delta[DEBUG] = {'post': run}
    for methods in delta.values():
        for op in methods.values():
            for key in ('x-target-deployment-unit', 'x-permission-action', 'x-ui-pages', 'x-sequences'):
                op.pop(key, None)
            op['x-implementation-status'] = 'W3_REVIEW_ONLY'
            op['x-freeze-gate'] = '动作、受众、下游接线与真实闭环待确认'
    # 只保留增量实际引用的模型，避免误将无关接口的字段带入评审。
    used = set()
    def collect(node):
        if isinstance(node, list):
            for child in node:
                collect(child)
        elif isinstance(node, dict):
            if '$ref' in node:
                name = node['$ref'].split('/')[-1]
                if name not in used:
                    used.add(name)
                    collect(models[name])
            for child in node.values():
                collect(child)
    collect(delta)
    spec['components']['schemas'] = {k: v for k, v in models.items() if k in used}
    return spec


def validate(spec):
    paths = spec['paths']
    run = paths[DEBUG]['post']
    assert {p['name'] for p in run['parameters'] if p['required']} == {'workflow_id', 'version_id', 'Idempotency-Key'}
    assert run['x-target-domain-service'] == 'dashu-task'
    assert not paths[CAPS]['get'].get('requestBody')
    assert spec['components']['schemas']['DebugAccepted']['required'] == ['operation_id', 'status', 'task_id']
    reply = run['responses']['202']
    data = reply['content']['application/json']['example']['data']
    assert data['status'] == 'ACCEPTED' and data['operation_id'] != data['task_id']
    assert reply['headers']['Location']['required']
    for path, field in [(BASE + '/validations', 'mode'), (VERSION, 'purpose')]:
        body = paths[path]['post']['requestBody']['content']['application/json']['schema']
        assert 'DEBUG' in body['properties'][field]['enum']
    for node in yaml.safe_dump(paths).splitlines():
        if '$ref:' in node:
            assert node.split('/')[-1].strip("'\"") in spec['components']['schemas']


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('--check', action='store_true')
    args = parser.parse_args()
    spec = build()
    validate(spec)
    text = yaml.safe_dump(spec, allow_unicode=True, sort_keys=False, width=140)
    if args.check:
        if OUTPUT.read_text() != text:
            parser.error('W3 候选契约与生成源不一致')
    else:
        OUTPUT.write_text(text)
    print('W3: 4 operations; candidate only')
