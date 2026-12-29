"""Generate runtime route/validation metadata and small consumer ports from the target OpenAPI.
The target contract is not changed. --check never writes files.
"""
import argparse
import json
import pathlib
import subprocess
import yaml

ROOT = pathlib.Path(__file__).resolve().parent
APP = ROOT / 'internal/application/target'
MOCK = ROOT / 'internal/infrastructure/integration/targetdemo'
LOCATIONS = {
    'startTask': '/task-operations/{operation_id}', 'continueTask': '/task-operations/{operation_id}',
    'startIndexRun': '/task-operations/{operation_id}', 'startDevTask': '/task-operations/{operation_id}',
    'claimTask': '/tasks/{task_id}/claims/{claim_id}',
    'requestRequirementReview': '/approvals/{id}', 'transferResource': '/approvals/{id}',
    'requestAccess': '/approvals/{id}', 'requestQuotaChange': '/approvals/{id}',
    'submitPlan': '/approvals/{id}', 'startFlow': '/workflow-instances/{id}',
    'createResource': '/resources/{id}', 'createResourceVersion': '/resources/{resource_id}/versions/{id}',
    'createConnection': '/connections/{id}', 'createBinding': '/delivery-bindings/{id}',
    'createBindingVersion': '/delivery-bindings/{binding_id}/versions/{id}',
    'startPublication': '/operations/{operation_id}', 'createRole': '/roles/{id}',
    'createRoleBinding': '/role-bindings/{id}', 'bindChat': '/projects/{project_id}/chat-bindings/{id}',
    'recordDecision': '/projects/{project_id}/decisions/{id}',
    'notifyTask': '/tasks/{task_id}/notifications/{id}',
    'createDefinition': '/workflow-definitions/{workflow_id}/draft',
    'createWorkflowVersion': '/workflow-definitions/{workflow_id}/versions/{version_id}',
    'submitWorkflowPublication': '/workflow-definition-operations/{operation_id}',
}

# Only the validation vocabulary used by this version is accepted. A future
# contract using another assertion must extend the validator before generation.
KEYS = {'$ref', 'type', 'properties', 'required', 'additionalProperties', 'minProperties',
        'items', 'minItems', 'maxItems', 'uniqueItems', 'minLength', 'maxLength', 'pattern',
        'format', 'minimum', 'maximum', 'enum', 'const', 'oneOf', 'anyOf', 'allOf',
        'if', 'then', 'else', 'not', 'default', 'description', 'example',
        'x-unique-resource-id', 'x-business-invariants'}

def schema(s):
    unknown = set(s) - KEYS
    if unknown:
        raise ValueError(f'Unsupported schema keywords: {sorted(unknown)}')
    if s.get('format') not in (None, 'date-time', 'uri'):
        raise ValueError(f'Unsupported schema format: {s["format"]}')
    # 业务约束是权威域与契约测试的依据，不把说明文本当作可执行断言。
    if 'x-business-invariants' in s:
        rules = s['x-business-invariants']
        if not isinstance(rules, list) or not all(isinstance(r, str) and r.strip() for r in rules):
            raise ValueError('x-business-invariants must be an array of non-empty strings')
    out = {k: v for k, v in s.items() if k not in ('description', 'example')}
    if 'properties' in out:
        out['properties'] = {k: schema(v) for k, v in out['properties'].items()}
    for k in ('items', 'if', 'then', 'else', 'not'):
        if k in out:
            out[k] = schema(out[k])
    for k in ('oneOf', 'anyOf', 'allOf'):
        if k in out:
            out[k] = [schema(v) for v in out[k]]
    return out

def gofmt(text):
    return subprocess.run(['gofmt'], input=text, text=True, capture_output=True, check=True).stdout

def generate():
    spec = yaml.safe_load((ROOT / 'openapi.control-v2-target.yaml').read_text())
    ops, examples = [], []
    for path, methods in spec['paths'].items():
        for method, op in methods.items():
            name = op['operationId']
            success = next(k for k in op['responses'] if k.startswith('2'))
            response = op['responses'][success]
            params = [{**{k: p[k] for k in ('name', 'in', 'required')}, 'schema': schema(p['schema'])} for p in op.get('parameters', [])]
            body = op.get('requestBody', {}).get('content', {}).get('application/json', {})
            h = {k: {'required': v.get('required', False), 'schema': schema(v['schema'])} for k, v in response['headers'].items() if k not in ('X-Request-ID', 'Cache-Control')}
            assert ('Location' in h) == (name in LOCATIONS), name
            ops.append(dict(name=name, method=method.upper(), path='/api/v2'+path,
                            authority=op['x-authority'], action=op['x-permission-action'],
                            public=op.get('security') == [], parameters=params,
                            body=schema(body['schema']) if body else None,
                            response=schema(response['content']['application/json']['schema']['properties']['data']),
                            status=int(success), headers=h, location=LOCATIONS.get(name, ''),
                            errors=[int(e) for k, v in op['responses'].items() if not k.startswith('2') for e in v['content']['application/json']['examples'] if e.isdigit()]))
            examples.append(dict(name=name, body=body.get('example'), response=response['content']['application/json'].get('example')))
    assert len(ops) == 121 and len({o['name'] for o in ops}) == 121
    assert len({(o['method'],o['path']) for o in ops}) == 121
    # Validate errors are read from examples' code, independent of example keys.
    for o in ops:
        raw = spec['paths'][o['path'][7:]][o['method'].lower()]
        o['errors'] = sorted({ex['value']['code'] for k,v in raw['responses'].items() if not k.startswith('2') for ex in v['content']['application/json']['examples'].values()})
    data = dict(version=spec['info']['version'], schemas={k: schema(v) for k,v in spec['components']['schemas'].items()}, operations=ops)
    names = [o['name'][0].upper()+o['name'][1:] for o in ops]
    text = '// Code generated by generate_target_runtime.py; DO NOT EDIT.\npackage target\nimport ("context"; r "control-plane-api/internal/domain/resource")\n'
    for n in names:
        text += f'type {n}Port interface {{ {n}(context.Context, r.Actor, Request) (Response, error) }}\n'
    text += 'type Ports struct {\n'+''.join(f'{n} {n}Port\n' for n in names)+'}\n'
    text += 'func (p Ports) Endpoint(name string) Endpoint { switch name {\n'+''.join(f'case "{o["name"]}": if p.{n} != nil {{ return p.{n}.{n} }}\n' for o,n in zip(ops,names))+'}; return nil }\n'
    mock = '// Code generated by generate_target_runtime.py; DO NOT EDIT.\npackage targetdemo\nimport ("context"; "control-plane-api/internal/application/target"; r "control-plane-api/internal/domain/resource")\n'
    mock += 'func (m *Service) Ports() target.Ports { return target.Ports{\n'+''.join(f'{n}: m,\n' for n in names)+'} }\n'
    for o,n in zip(ops,names):
        mock += f'func (m *Service) {n}(ctx context.Context, a r.Actor, q target.Request) (target.Response,error) {{ return m.invoke(ctx,a,"{o["name"]}",q) }}\n'
    test = '// Code generated by generate_target_runtime.py; DO NOT EDIT.\npackage httpapi\nimport ("context"; "control-plane-api/internal/application/target"; r "control-plane-api/internal/domain/resource")\n'
    test += 'type contractTestAdapter struct { call func(string,target.Request)(target.Response,error) }\nfunc (a contractTestAdapter) ports() target.Ports { return target.Ports{\n'+''.join(f'{n}: a,\n' for n in names)+'} }\n'
    for o,n in zip(ops,names):
        test += f'func (a contractTestAdapter) {n}(_ context.Context, _ r.Actor, q target.Request)(target.Response,error) {{return a.call("{o["name"]}",q)}}\n'
    httpclient = ROOT/'internal/infrastructure/integration/httpclient'
    adapter = '// Code generated by generate_target_runtime.py; DO NOT EDIT.\npackage httpclient\nimport ("context"; "control-plane-api/internal/application/target"; r "control-plane-api/internal/domain/resource")\n'
    for o,n in zip(ops,names):
        adapter += f'func (c *Client) {n}(ctx context.Context, a r.Actor, q target.Request)(target.Response,error) {{ return c.Call(ctx,a,"{o["name"]}",q) }}\n'
    adapter += 'func (c *Client) Ports() target.Ports { return target.Ports{\n'+''.join(f'{n}: c,\n' for n in names)+'} }\n'
    return {APP/'contract_gen.json':json.dumps(data,ensure_ascii=False,separators=(',',':'))+'\n', APP/'ports_gen.go':gofmt(text), MOCK/'ports_gen.go':gofmt(mock), APP/'examples_gen.json':json.dumps(examples,ensure_ascii=False,separators=(',',':'))+'\n', ROOT/'internal/transport/httpapi/target_adapter_gen_test.go':gofmt(test), httpclient/'ports_gen.go':gofmt(adapter)}

if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--check',action='store_true')
    args = parser.parse_args()
    for path, content in generate().items():
        if args.check:
            if not path.is_file() or path.read_text() != content:
                parser.exit(1, f'Outdated: {path}\n')
        else:
            path.write_text(content)
    print('Target runtime: 121 operations, per-operation ports, schema metadata and contract examples')
