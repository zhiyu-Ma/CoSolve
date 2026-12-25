export type Item = Record<string,any>
export const titles:Record<string,string>={
verify_result:'发起独立复验',verify_finished:'独立复验结束',
project:'新建项目',goal:'新建目标',child:'新建子问题',assign:'更换负责人',accept:'接受负责',reject:'拒绝',withdraw:'撤回邀请',invite:'负责邀请',reminder:'待反馈',adoption:'是否采用这一版？',escalation:'上层取舍',evaluation:'目标达到了吗？',evaluate:'提交评价',grant:'资源授权',adopt:'确认采用',decline_result:'放弃成果',request_grant:'申请权限',approve_grant:'确认授予',decline_grant:'拒绝申请',revoke:'撤回授权',report_progress:'报告进展',send_feedback:'发送反馈',resolve:'标记已解决',confirm_resolution:'确认复核',reopen:'重新打开',pause:'暂停',resume:'恢复',terminate:'终止',redefine:'调整要求',save_note:'补充说明',artifact:'提交成果',depend:'建立依赖',unlink:'解除依赖',start:'启动 Agent',stop:'停止实例',subscribe:'添加订阅',unsubscribe:'移除订阅',handle:'标为已处理',receive:'确认送达',register:'登记公共目标',workspace:'创建独立环境',recycle:'回收工作区',preview:'核对分支和差异',apply:'应用已采用版本',manual:'记录人工操作',member:'添加成员',disable:'停用成员',permission:'管理权限',agent:'登记 Agent',default:'设为默认',settings:'反馈期限',preaccept:'接受偏好',external:'登记外部事件',active:'推进中',resolved:'已解决',paused:'已暂停',terminated:'已终止',starting:'启动中',running:'运行中',exited:'已退出',unknown:'待核查',failed:'失败',stopping:'停止中',applied:'已应用',pending:'待应用',open:'待办理',closed:'已办结',cancelled:'已撤回',processing:'待跟进',overview:'结论概览',detail:'详细记录',record:'记录',notify:'通知',wake:'唤醒',issue:'问题',timer:'定时',manage_members:'成员管理',manage_goals:'目标管理',manage_settings:'项目设置',manage_agents:'Agent 配置',grant_resources:'资源授权',run_exited:'运行结束',run_failed:'运行异常',apply_applied:'写入已确认',apply_failed:'应用失败',apply_unknown:'写入待核查',author:'负责人'}
export const label=(key:string)=>titles[key]||key
export const forms:Record<string,string>={
 project:'name',goal:'title criteria scope decision person',child:'title criteria scope person',assign:'person reason',redefine:'title criteria scope reason',report_progress:'reason next',send_feedback:'origin reason',save_note:'kind key body context evidence',artifact:'key body context evidence git',depend:'provider reason',subscribe:'source provider ref event_kind mode once next period',workspace:'environment mode',preview:'environment',request_grant:'environment operation resource until reason',grant:'environment operation resource grant until delegate reason',approve_grant:'until delegate reason',apply:'environment artifact grant expected reason',manual:'grant reason',member:'name',permission:'person permission on',agent:'ref name description',settings:'seconds',preaccept:'on',register:'ref',external:'command ref event_kind reason',recycle:'confirm reason'
}
export const fields:Record<string,string>={name:'名称或本机账号',title:'问题标题',criteria:'解决标准',scope:'范围与约束',person:'负责人',decision:'人工决策人',reason:'说明与依据',next:'下次反馈时间',origin:'从哪个问题发出',key:'文档标识（相同标识追加版本）',kind:'说明类型',body:'判断、进展与未决事项',context:'适用条件',evidence:'原始证据或完整提交号',git:'成果类型',provider:'提供方问题',source:'事件来源',ref:'服务端引用名',event_kind:'事件名称',mode:'方式',once:'触发次数',period:'重复间隔（秒）',environment:'公共目标',operation:'资源操作',resource:'具体资源或完整分支名',until:'有效期至',delegate:'允许下放',grant:'指定授权',artifact:'明确成果版本',expected:'预期旧提交',permission:'管理操作',on:'是否开启',description:'能力说明',seconds:'反馈期限（秒）',command:'唯一外部事件编号',confirm:'输入工作区基线提交号以确认回收'}
export const permissions=['manage_members','manage_agents','manage_goals','manage_settings','grant_resources']
export const dt=(n:number)=>n?new Date(n*1000).toLocaleString('zh-CN',{hour12:false}):'未约定'
export const find=(rows:Item[],id:number)=>rows?.find(r=>r.id===id)
export const recent=(rows:Item[])=>[...rows].reverse()
export const parse=(txt:string)=>JSON.parse(txt||'{}')
export const makeId=()=>Array.from(crypto.getRandomValues(new Uint32Array(4))).join('-')
export async function api(op:string,body:Item={}){
 const r=await fetch('/api/'+op,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)})
 const v=await r.json()
 if(!r.ok)throw Object.assign(Error(v.error),{status:r.status})
 return v
}

// Both the review and the goal use the executor's effective branch grant.
export function covers(g:Item,artifact?:number){
 const bound=g.artifact||(g.kind==='grant'&&g.details?parse(g.details).artifact:0)
 return !bound||bound===artifact
}
export function matchingGrants(state:Item,executor:number,environment:number,branch:string,id:number){
 return state.grants.filter((g:Item)=>covers(g,id)&&g.issue_id===executor&&g.valid&&g.operation==='apply'&&g.environment_id===environment&&g.resource===branch)
   .sort((a:Item,b:Item)=>Number(!!b.artifact)-Number(!!a.artifact)||b.id-a.id)
}
export function writerFor(state:Item,executor:Item|undefined,id:number){
 if(!executor)return
 if(find(state.members,executor.owner_id)?.kind!=='agent')return executor.owner_id
 return state.requests.find((q:Item)=>q.decision==='adopt'&&q.kind==='adoption'&&
    (q.to_issue_id||q.issue_id)===executor.id&&parse(q.details).artifact===id)?.to_person_id
}
export function applicationStep(state:Item,executor:Item|undefined,env:Item,a?:Item,id?:number){
 if(a?.stage==='pending')return '正在应用，请等待回执'
 if(a?.stage==='unknown')return '写入待核查，请勿重复应用'
 if(a?.stage==='applied')return '已有写入回执，请核对当前分支和运行版'
 const matches=(g:Item)=>covers(g,id)&&g.issue_id===executor?.id&&g.environment_id===env.id&&
   g.operation==='apply'&&g.resource===env.branch
 const owner=find(state.members,id?writerFor(state,executor,id):executor?.owner_id)?.name||'待分配'
 if(state.grants.some((g:Item)=>matches(g)&&g.valid))return '待应用 · '+owner+' 确认写入'
 const grant=state.requests.find((q:Item)=>q.kind==='grant'&&matches(q)&&['open','processing'].includes(q.stage))
 return '待授权 · '+(grant?(find(state.members,grant.recipient_id)?.name||'待分配')+' 审批':owner+' 取得目标分支授权')
}
