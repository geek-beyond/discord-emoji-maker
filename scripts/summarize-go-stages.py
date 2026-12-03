import json, statistics, sys
from urllib.parse import urlparse, parse_qs
from collections import defaultdict

decoder=json.JSONDecoder()
s=open(sys.argv[1]).read()
rows=[]
while s.strip():
    try: event,end=decoder.raw_decode(s.lstrip());s=s.lstrip()[end:]
    except ValueError: break
    if event.get('scriptVersion',{}).get('id')!='562cb0bd-dc24-4261-971d-92ad2cc16212': continue
    url=event.get('event',{}).get('request',{}).get('url','')
    query=parse_qs(urlparse(url).query)
    if query.get('run')!=['stages-v2']: continue
    for log in event.get('logs',[]):
        for message in log.get('message',[]):
            try: data=json.loads(message)
            except (ValueError,TypeError): continue
            if data.get('mode')!='go-stages': continue
            rows.append(dict(data,cpuMs=event.get('cpuTime'),outcome=event.get('outcome'),version=event['scriptVersion']['id'],query=urlparse(url).query))
if len(sys.argv)>2:
    with open(sys.argv[2],'w') as f: json.dump(rows,f,ensure_ascii=False,indent=2)
groups=defaultdict(list)
for row in rows:
    groups[(row['stage'],row['case'],row['cold'],row['fontCold'],row['repeats'])].append(row['cpuMs'])
for key,values in sorted(groups.items()):
    print(key,'n=',len(values),'median=',statistics.median(values),'range=',(min(values),max(values)))
