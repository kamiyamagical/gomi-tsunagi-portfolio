#!/usr/bin/env python3
"""HTTP acceptance checks against the isolated fictional demo only.
Credentials are read locally and never printed. Does not create real households.
"""
import http.cookiejar,json,urllib.request,urllib.error,uuid
from pathlib import Path
BASE='http://127.0.0.1:8082'
credentials=dict(line.split() for line in Path('output/municipal-demo-credentials.txt').read_text().splitlines())
def login(name):
 op=urllib.request.build_opener(urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))
 code,body=request(op,'/session','POST',{'login_name':name,'password':credentials[name]})
 assert code==200,code
 return op,body['data']['csrf_token']
def request(op,path,method='GET',body=None,csrf=None):
 headers={'Origin':BASE,'Content-Type':'application/json'}
 if csrf:headers.update({'X-CSRF-Token':csrf,'Idempotency-Key':str(uuid.uuid4())})
 req=urllib.request.Request(BASE+'/api/v1'+path,data=None if body is None else json.dumps(body).encode(),headers=headers,method=method)
 try:
  with op.open(req) as r:return r.status,json.load(r)
 except urllib.error.HTTPError as e:return e.code,json.load(e)
all_desk,all_csrf=login('metro-desk');chuo,csrf=login('chuo-desk');supporter,_=login('metro-supporter')
status,data=request(all_desk,'/households');assert status==200
houses=[request(all_desk,'/households/'+str(h['id']))[1]['data'] for h in data['items']];assert len(houses)>=46
status,data=request(chuo,'/municipalities');assert status==200 and [x['code'] for x in data['items']]==['13102']
status,data=request(chuo,'/households');assert status==200 and len(data['items'])==2
assert all(request(chuo,'/households/'+str(x['id']))[1]['data']['municipality_code']=='13102' for x in data['items'])
foreign=next(h for h in houses if h['municipality_code']=='13108')
assert request(chuo,'/households/'+str(foreign['id']))[0]==404
assert request(chuo,'/households/'+str(foreign['id']),'PATCH',{},csrf)[0]==404
assert request(chuo,'/collection-areas?municipality_code=13108')[0]==404
assert request(chuo,'/assignees?municipality_code=13108')[0]==404
assert request(chuo,'/households','POST',{})[0]==403
body=dict(municipality_code='13108',label='作成されてはいけない架空世帯',district='架空',building_address='架空',address_verified=False,room='',collection_point='架空',work_notes='',contact_method='phone',private_contact='架空',no_waste_action='report_only',eligibility_confirmed=True,expected_version=0)
assert request(chuo,'/households','POST',body,csrf)[0]==404
assert request(supporter,'/households')[0]==403
status,data=request(all_desk,'/municipal-sources');assert status==200 and {x['municipality_code'] for x in data['items']}=={str(13100+i) for i in range(1,24)}
assert sum(x['status']=='period_unknown' for x in data['items'])==4
assert all(x['status'] in ('unverified','period_unknown','verified') for x in data['items'])
verified=[x for x in data['items'] if x['status']=='verified']
assert len(verified)==7 and all(x['municipality_code']=='13101' for x in verified)
assert sum(len(x['document']['rules']) for x in verified)==35
for source in verified:
 assert source['document']['valid_from']=='2026-04-01'
 assert source['document']['valid_until_exclusive']=='2027-04-01'
 for rule in source['document']['rules']:
  assert rule['schedule']['kind']=='dates' and rule['requires_confirmation']
  assert not {'2026-12-31','2027-01-01','2027-01-02'} & set(rule['schedule']['dates'])
conflicts=[x for x in data['items'] if x.get('source',{}).get('review_status')=='original_date_conflict']
assert len(conflicts)==5 and all(x['status']=='unverified' and x['dataset_id'] is None for x in conflicts)
assert all(x['last_fetched_at'] is not None for x in data['items'])
assert all('架空' not in h['label'] for h in houses if '支援世帯' in h['label'])
print('PASS: 23区の取得状態、所属区一覧・世帯、他区の参照/更新/作成拒否、CSRF、役割境界。')
