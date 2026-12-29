#!/usr/bin/env python3
"""Generate the documented private projections, preserving each approved batch status."""
import argparse
import copy
import json
from pathlib import Path

import yaml

ROOT = Path(__file__).resolve().parent.parent.parent
PUBLIC = ROOT / 'access/dashu-control-plane/openapi.control-v2-target.yaml'
GROUPS = {
    'task/dashu-task': (
        'openapi.task-coordination-v1-review.yaml', '/tasks',
        [('/projects/{project_id}/tasks', 'get', '按项目权威和当前员工权限过滤后分页；不扩大任务可见范围。'),
         ('/requirements/{requirement_id}/reviews', 'post', '核验项目和规格；任务中心持久编排，审批权威创建审批对象；仅在审批对象明确创建后返回 201。'),
         ('/repositories/{repository_id}/index-runs', 'post', '延期兼容记录，不注册、不受理、不派发；首期不得以工作区检索替代集中索引。历史成功形态仅供兼容评审。'),
         ('/dev-tasks', 'post', '核验项目、规格、审批、仓库、基准提交和路径；执行位置明确，原键恢复，不自动改派。'
          '按可信租户、项目、需求及研发主线用途唯一受理主任务，独立于 HTTP 幂等键；换键并发不得新建第二根。'
          '需求版本只锁定本轮输入；实质变更使旧批准失效，原任务重审，迟到回执只留历史。'
          '重复业务受理的精确回包及阶段、轮次绑定待联合冻结。')]),
    'metering/dashu-metering': (
        'openapi.metering-recovery-v1-review.yaml', '/usage/summary',
        [('/usage/employees', 'get', '仅获准 BFF 专用受众访问；每页重验权，UTC 左闭右开且最长 31 天。按授权交集和唯一 invocation_id 聚合，employee_id 稳定升序；游标绑定权限修订、环境、筛选及水位。目录故障不得返回虚假零值。DIFY 仅历史查询。')]),
}


def references(value):
    if isinstance(value, dict):
        for key, item in value.items():
            if key == '$ref':
                assert item.startswith('#/components/schemas/'), item
                yield item.rsplit('/', 1)[1]
            else:
                yield from references(item)
    elif isinstance(value, list):
        for item in value:
            yield from references(item)


def make(public, directory, config):
    filename, header_path, entries = config
    baseline = yaml.safe_load((ROOT / directory / filename).read_text())
    headers = baseline['paths'][header_path]['get']['parameters']
    spec = {'openapi': '3.1.0', 'info': {
        'title': directory.split('/')[-1] + ' 私有投影增量候选',
        'version': '1.0-projection-review',
        'description': '仅供领域与控制面联合评审；不改变既有 W1、W3，不表示部署、冻结或放行。'},
        'servers': [{'url': '/internal/v1'}],
        'security': [{'serviceBearer': []}],
        'paths': {}, 'components': {'securitySchemes': {
            'serviceBearer': {'type': 'http', 'scheme': 'bearer',
                              'description': '受信服务专用受众；独立员工委托及部署规定的 mTLS，不接受桌面凭据。'}},
            'schemas': {}}}
    for path, method, rule in entries:
        op = copy.deepcopy(public['paths'][path][method])
        assert op['x-target-private-operation'] == f'{method.upper()} /internal/v1{path}'
        op['description'] = rule + '\n' + op.get('description', '')
        op['x-implementation-status'] = ('DEFERRED_COMPATIBILITY_ONLY' if path.endswith('/index-runs')
                                         else 'DOMAIN_PROJECTION_REVIEW_ONLY')
        op['x-public-operation'] = f'{method.upper()} /api/v2{path}'
        op['parameters'] += [copy.deepcopy(h) for h in headers if h['in'] == 'header'
                             and h['name'] != 'traceparent']
        for h in op['parameters']:
            if h['name'] == 'X-Task-Delegation':
                h['required'] = True
                h['description'] = 'BFF 代表员工调用本接口时必填；验签、受众、当前授权及委托范围。'
            if h['name'] == 'employee_query':
                h['description'] = '按公开契约传递 1–256 个字符，不截断；超过上限按参数错误拒绝。'
        for code, response in op['responses'].items():
            if code in ('201', '202'):
                location = response['headers']['Location']
                location['schema']['pattern'] = '^/internal/v1/'
                location['example'] = ('/internal/v1/approvals/id_001' if code == '201'
                                       else '/internal/v1/task-operations/operation_001')
                location['description'] = 'BFF 按已验证对象类型转换为公开 Location，不透传私有地址。'
        spec['paths'][path] = {method: op}
    schemas = spec['components']['schemas']
    pending = set(references(spec['paths']))
    while pending:
        name = min(pending)
        pending.remove(name)
        if name in schemas:
            continue
        schemas[name] = copy.deepcopy(public['components']['schemas'][name])
        pending.update(references(schemas[name]))
    if directory == 'metering/dashu-metering':
        # 计量已定稿，但员工用量独立批次仍未启用；保留正式私有协议的状态。
        spec['info'] = {
            'title': 'dashu-metering 私有投影目标协议',
            'version': '1.0.0',
            'description': '正式设计基线中的独立批次；不改变既有 W1、W3，不表示已部署或启用。未冻结的增强线规另批处理。',
        }
        schemas['UsageMetrics']['description'] = (
            '计量域在完整授权范围内按唯一调用及历史归因计算；控制面不重新聚合。'
            '预占记录不等于真实出站，费用确认、估算及未知分别统计，不跨币种或按多账户分录重复累计。')
        spec.update({'x-contract-status': 'FORMAL_DESIGN_BASELINE',
                     'x-baseline-version': '1.0', 'x-baseline-date': '2026-12-26',
                     'x-activation-status': 'DEFERRED_BATCH',
                     'x-deferred-scope': '员工目录授权及增强报表按 M-07 独立启用；未冻结的增强兼容字段不进入基础版本。'})
    return spec


def validate(spec, public):
    # 报文与已由 W1 生成器验证的报文保持完全一致，仅调整私有头和 Location。
    schemas = spec['components']['schemas']
    assert set(references(spec)) <= schemas.keys()
    for name, value in schemas.items():
        source = public['components']['schemas'][name]
        if name == 'UsageMetrics' and spec.get('x-contract-status') == 'FORMAL_DESIGN_BASELINE':
            # 私有正式分册细化说明，不改变公开字段、类型或约束。
            assert {k:v for k,v in value.items() if k != 'description'} == {
                k:v for k,v in source.items() if k != 'description'}
        else:
            assert value == source, name
    for path, methods in spec['paths'].items():
        for method, op in methods.items():
            source = public['paths'][path][method]
            names = [(p['in'], p['name']) for p in op['parameters']]
            assert len(names) == len(set(names)), path
            assert ('header', 'X-Task-Delegation') in names
            assert [p['schema'] for p in op['parameters'] if p['in'] == 'query'] == [
                p['schema'] for p in source['parameters'] if p['in'] == 'query'], path
            assert op.get('requestBody') == source.get('requestBody'), path
            assert op['responses'].keys() == source['responses'].keys(), path
            for code, response in op['responses'].items():
                assert response.get('content') == source['responses'][code].get('content'), path
                if code in ('201', '202'):
                    assert response['headers']['Location']['example'].startswith('/internal/v1/'), path


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--check', action='store_true')
    args = parser.parse_args()
    public = yaml.safe_load(PUBLIC.read_text())
    for directory, config in GROUPS.items():
        spec = make(public, directory, config)
        validate(spec, public)
        output = ROOT / directory / 'openapi.domain-projection-review.yaml'
        text = yaml.safe_dump(spec, allow_unicode=True, sort_keys=False, width=110)
        same = output.is_file() and json.dumps(yaml.safe_load(output.read_text()), sort_keys=True) == json.dumps(spec, sort_keys=True)
        if args.check:
            assert same, f'projection drift: {output}'
        elif not same:
            output.write_text(text)
        status = spec.get('x-contract-status', 'REVIEW_ONLY')
        print(f'{directory}: {len(spec["paths"])} operations; {status}; examples and refs valid')


if __name__ == '__main__':
    main()
