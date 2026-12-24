export interface Part {key:string,title:string,criteria:string,scope:string,needs:{provider:string,reason:string}[]}
export function template(goal:string,inputs:{objects:string,criteria:string,scope:string,exclude:string,prepare:string}):Part[]{
 const {criteria,scope,exclude,prepare}=inputs
 const targets=inputs.objects.split(/[、,，;；\n]/).map(x=>x.trim()).filter(Boolean)
 const im=/\bIM\b|接入.*IM|聊天|即时通讯|机器人|飞书|企业微信/i.test(goal)
 const range=[scope,exclude.trim()&&'不包含：'+exclude.trim(),prepare.trim()&&'需要准备：'+prepare.trim()].filter(Boolean).join('\n')
 const labels=targets.length?targets:[im?'首个渠道':goal]
 const first:Part={key:'bounds',title:im?'确认接入范围与账号规则':'确认范围与使用条件',scope:range,criteria:im?'确认首批渠道、账号对应关系、权限和凭据保管人，列出越权时的预期行为。':'确认「'+goal+'」的首批使用者、成功条件和不做的事项。',needs:[]}
 const base:Part={key:'base',title:im?'设计共用的消息处理方式':'确认交付方案',scope:range,criteria:im?'不同渠道共用身份校验和收发流程，新增渠道无需重写协作规则。':'逐项说明如何实现目标、处理例外，并与首批使用者确认。',needs:[{provider:'bounds',reason:'按约定的范围、权限与例外设计'}]}
 const parts=labels.map((x,i)=>({key:'work'+i,title:(im?'接入':'实现')+' · '+x,scope:range,criteria:im?'在测试环境验证'+x+'的身份绑定与双向消息，重复和越权消息不改变业务。':x+'能独立通过以下场景：'+criteria,needs:[{provider:'base',reason:'使用已确认的方案和共用规则'}]}))
 return [first,base,...parts,{key:'accept',title:im?'在获准的测试环境验收真实收发':'由实际使用者验收',scope:range,criteria,needs:parts.map(p=>({provider:p.key,reason:'用实际交付结果验证端到端场景'}))}]
}
export function invalidPlan(rows:Part[]){
 if(!rows.length||rows.length>32)return '请保留 1 到 32 项。'
 const graph=new Map(rows.map(p=>[p.key,p]))
 if(new Set(rows.map(p=>p.title.trim())).size!==rows.length)return '请区分重复的标题。'
 if(rows.some(p=>!p.title.trim()||!p.criteria.trim()))return '请补全每项的标题和验收标准。'
 const done=new Set<string>(),open=new Set<string>()
 function visit(p:Part):boolean{
  if(done.has(p.key))return true
  if(open.has(p.key))return false
  open.add(p.key)
  for(const n of p.needs){
   const other=graph.get(n.provider)
   if(!other||!visit(other))return false
  }
  open.delete(p.key);done.add(p.key);return true
 }
 if(rows.some(p=>!visit(p)))return '依赖指向缺失或形成循环，请调整。'
 if(rows.some(p=>p.needs.some(n=>!n.reason.trim())))return '请写清依赖原因。'
 return ''
}
