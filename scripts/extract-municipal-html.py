#!/usr/bin/env python3
"""Create unapproved rule candidates from saved official HTML.
Does not infer address ranges, fill missing weekdays, or approve publication.
Usage: python3 scripts/extract-municipal-html.py CODE INPUT > candidates.json
"""
import hashlib, html.parser, json, re, sys, unicodedata
class Tables(html.parser.HTMLParser):
    def __init__(self):
        super().__init__(); self.rows=[]; self.row=[]; self.cell=None; self.spans={}; self.col=0; self.active=False
    def handle_starttag(self,tag,attrs):
        attrs=dict(attrs)
        if tag=='table': self.active=True; self.spans={}
        if tag=='tr': self.row=[]; self.col=0
        if tag in ('td','th') and self.active:
            while self.col in self.spans:
                value,left=self.spans[self.col];self.row.append(value)
                if left==1: del self.spans[self.col]
                else:self.spans[self.col]=(value,left-1)
                self.col+=1
            self.cell='';self.rowspan=int(attrs.get('rowspan','1'));self.colspan=int(attrs.get('colspan','1'))
        if tag=='br' and self.cell is not None:self.cell+=' '
    def handle_data(self,data):
        if self.cell is not None:self.cell+=data
    def handle_endtag(self,tag):
        if tag in ('td','th') and self.cell is not None:
            value=' '.join(self.cell.split())
            for _ in range(self.colspan):
                self.row.append(value)
                if self.rowspan>1:self.spans[self.col]=(value,self.rowspan-1)
                self.col+=1
            self.cell=None
        if tag=='tr' and self.row:self.rows.append(self.row)
        if tag=='table':self.active=False

def recurrence(text):
    v=unicodedata.normalize('NFKC',text)
    for token in ['曜日','曜','その月の','番目','回目','第','の',' ','　']:v=v.replace(token,'')
    v=v.replace('〜','~').replace('～','~')
    names={c:i+1 for i,c in enumerate('月火水木金土日')}
    m=re.fullmatch(r'([1-5](?:・[1-5])*)([月火水木金土日])',v)
    if m:return dict(kind='monthly',weekdays=[names[m[2]]],ordinals=[int(x) for x in m[1].split('・')])
    days=[]
    for item in v.split('・'):
        parts=item.split('~')
        if len(parts)>2 or any(x not in names for x in parts):raise ValueError(text)
        a,b=names[parts[0]],names[parts[-1]]
        if b<a:raise ValueError(text)
        days.extend(range(a,b+1))
    if len(days)!=len(set(days)) or not days:raise ValueError(text)
    return dict(kind='weekly',weekdays=sorted(days))
def convert(code,raw):
    p=Tables();p.feed(raw.decode('utf-8-sig',errors='strict'));rules=[];issues=[];count=0;seen=set()
    configs={
      '13104':(7,[1],[(2,'resources','資源'),(3,'burnable','燃やすごみ'),(4,'nonburnable','金属・陶器・ガラスごみ')]),
      '13113':(6,[1,2],[(3,'burnable','可燃ごみ'),(4,'nonburnable','不燃ごみ'),(5,'resources','資源')]),
      '13117':(6,[0,1],[(2,'burnable','可燃ごみ'),(3,'nonburnable','不燃ごみ'),(4,'paper_plastic','古紙・プラスチック'),(5,'bottles_cans_pet','びん・缶・ペットボトル')]),
    }
    if code not in configs:raise ValueError('Unsupported HTML source; use reviewed JSON')
    length,area_cols,columns=configs[code]
    for n,row in enumerate(p.rows,1):
        if len(row)!=length:issues.append(dict(locator=f'HTML table row {n}',reason='列構造が対象と異なるため未変換',original=row));continue
        if any('可燃ごみ'==cell or '頭文字' in cell or '町名の頭文字' in cell or cell=='町名' for cell in row):continue
        area=' / '.join(row[c] for c in area_cols)
        if not area.strip(' /'):raise ValueError('empty area')
        count+=1;key=hashlib.sha256(area.encode()).hexdigest()[:24]
        for index,category,label in columns:
            try:schedule=recurrence(row[index])
            except ValueError:
                issues.append(dict(locator=f'HTML table row {n} cell {index+1}',area=area,category=label,reason='日程の追加確認が必要',original=row));continue
            if (key,category) in seen:raise ValueError('duplicate area/category')
            seen.add((key,category))
            rules.append(dict(area_key=key,area_label=area,scope_note=area,category_id=category,category_label=label,family=category,schedule=schedule,locator=f'HTML table row {n} cell {index+1}',original_text=json.dumps(row,ensure_ascii=False),requires_confirmation=True))
    if not rules:raise ValueError('No rules; page structure may have changed')
    return dict(source_rows=count,rules=rules,issues=issues,review_status='pending',warning='対象期間・利用条件・原文との照合は別途必要。自動有効化しない。')
if __name__=='__main__':
    with open(sys.argv[2],'rb') as f:result=convert(sys.argv[1],f.read())
    print(json.dumps(result,ensure_ascii=False,indent=2))
