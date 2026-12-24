// Runs the same pure selectors as the browser against small, deterministic states.
import {strict as assert} from 'node:assert'
import {createRequire} from 'node:module'
import {resolve,join} from 'node:path'
import {tmpdir} from 'node:os'
import {mkdtempSync,rmSync,writeFileSync} from 'node:fs'
import {execFileSync} from 'node:child_process'
const require=createRequire(import.meta.url)
function compile(){
 const dir=mkdtempSync(join(tmpdir(),'cosolve-attention-'))
 try{
   execFileSync(process.execPath,[require.resolve('typescript/bin/tsc'),resolve('web/reading.ts'),
     '--module','commonjs','--target','ES2022','--skipLibCheck','--outDir',dir],{stdio:'inherit'})
   writeFileSync(join(dir,'package.json'),'{"type":"commonjs"}')
   return require(join(dir,'reading.js'))
 }finally{rmSync(dir,{recursive:true,force:true,maxRetries:3})}
}
const {personal,opening,knowledge,timeline}=compile()
const me=3,other=4,root=1
const mine={id:root,owner_id:me,state:'active'}
const child={id:2,parent_id:root,state:'active',owner_id:other,owner_epoch:2}
const env={id:1,branch:'refs/heads/main'}
const grantFields={issue_id:root,environment_id:env.id,operation:'apply',resource:env.branch}
const follow={id:3,env,executor:mine,mine:true,writing:false,unknown:false}
const state={me,requests:[],issues:[mine,child],runs:[],grants:[],applications:[],selections:[],snapshots:[]}
const own=(p={},f=[])=>personal({...state,...p},f).map(x=>x.kind).sort()
const offered=['reminder','adoption','escalation','evaluation','invite','grant'].sort()
const requests=offered.map((kind,i)=>({id:i+1,kind,recipient_id:me,stage:'open',...grantFields}))
assert.deepEqual(own(),[])
assert.deepEqual(own({requests}),offered)
assert.deepEqual(own({requests,me:other}),[])
for(const stage of ['closed','cancelled'])assert.deepEqual(own({requests:requests.map(q=>({...q,stage}))}),[])
assert.deepEqual(own({requests:requests.map(q=>({...q,stage:'processing'}))}),offered)
assert.deepEqual(own({issues:[{...mine,state:'paused'},child],requests:requests.map(q=>({...q,to_issue_id:root}))}),[])
const approve=requests.find(r=>r.kind==='grant')
assert.deepEqual(own({},[follow]),['continuation'])
assert.deepEqual(own({requests:[approve]},[follow]),['grant'])
assert.deepEqual(own({requests:[{...approve,recipient_id:other}]},[follow]),[])
assert.deepEqual(own({requests:[{...approve,recipient_id:other,resource:'unrelated'}]},[follow]),['continuation'])
assert.deepEqual(own({},[{...follow,mine:false}]),[])
assert.deepEqual(own({requests:[approve]},[{...follow,unknown:true,check:true}]),['continuation','grant'])
const old={...mine,state:'resolved',resolved_rev:1,definition_rev:2}
assert.deepEqual(own({issues:[old]}),['recheck'])
assert.deepEqual(own({issues:[{...old,resolved_rev:2}]}),[])
assert.deepEqual(own({issues:[old],me:other}),[])
const run={id:4,issue_id:2,owner_epoch:2,agent_id:other,phase:'failed'}
assert.deepEqual(own({runs:[run]}),['incident'])
assert.deepEqual(own({runs:[{...run,phase:'unknown'}]}),['incident'])
assert.deepEqual(own({runs:[{...run,owner_epoch:1}]}),[])
assert.deepEqual(own({runs:[run,{...run,id:5,phase:'exited'}]}),[])
assert.deepEqual(own({requests:[{...requests.find(r=>r.kind==='escalation'),issue_id:2}],runs:[run]}),['escalation'])
console.log('PASS six request types, role boundaries, completed/cancelled, follow-ups, permission deduplication, review and incident handling')
const text='现在可以只提醒当日值班人员。'
assert.equal(opening(text),text)
assert.equal(opening(text+' 运行 npm test，见 web/App.vue。'),text)
for(const detail of ['git diff','refs/heads/main','基础测试 node checks.mjs','{"a":"详细记录"}','修改了 api.js，代码差异如下','执行命令 npm test','版本 7ff2a83a0d43']) assert(!opening(detail),detail)
const mixed='已支持全部人员。仅限试点区域，其余暂未支持。运行 npm test。'
assert.notEqual(opening(mixed),'已支持全部人员。','must not remove explicit qualification')
console.log('PASS short claims separated from appended evidence without discarding qualification')
const oldNote={id:11,event_id:31,issue_id:root,kind:'overview',body:'此前默认所有成员都会收到通知。'}
const newNote={...oldNote,id:12,event_id:32,body:'执行命令 npm test。'}
const selected={...oldNote,id:13,event_id:33,kind:'artifact',body:'支持仅提醒当班人员。'}
const declined={...selected,id:14,event_id:34,body:'增加全员提醒。'}
const pending={...selected,id:15,event_id:35,body:'建议全员免打扰。'}
const records={...state,notes:[oldNote,newNote,selected,declined,pending],selections:[
 {artifact:selected.id,decision:'adopt'},{artifact:declined.id,decision:'decline_result'}
]}
for(const q of ['','此前默认','全员提醒','全员免打扰']){
 const [row]=knowledge(records,q)
 assert.equal(row.current.id,selected.id)
 assert.equal(row.text,selected.body)
}
assert(!knowledge({...records,selections:[]},'此前默认')[0].text)
console.log('PASS latest overview without a readable quote cannot revive older claims or unaccepted suggestions')

const change=(id,kind,reason='',result={})=>({id,issue_id:2,project_id:1,created_at:100,kind,reason,result:JSON.stringify(result)})
const summary=(id,body)=>({id,event_id:id,kind:'overview',note_key:'first',issue_id:2,body})
const history={
 project:{id:1},issues:[{id:1},{id:2}],notes:[summary(1,'可通知所有人。'),summary(2,'仅限当班人员。'),summary(3,'仅限当班人员。'),
   summary(4,'执行 npm test。'),{...summary(5,'已提供配置入口。'),kind:'artifact'}],
 snapshots:[{artifact:5,oid:'new'}],applications:[{artifact_id:5,event_id:10,stage:'applied',finished_at:200}],
 events:[...[1,2,3,4,5].map(id=>change(id,'save_note')),change(6,'verify_finished','',{artifact:5,oid:'old',stage:'passed'}),
  change(7,'report_progress','阻塞于 #1：等待渠道确认。'),change(8,'report_progress','已恢复推进 · 已收到确认。'),
  change(9,'adopt','',{artifact:5}),{...change(10,'apply'),issue_id:1},change(11,'grant'),{...change(12,'resolve'),project_id:2}].reverse()
}
const points=timeline(history)
assert.deepEqual(points.map(p=>p.id),[1,2,5,7,8,9,10])
assert.equal(points[1].before,'可通知所有人。')
assert.equal(points[3].provider,1)
assert.equal(points[4].label,'恢复推进')
assert.equal(points.at(-1).issue,2)
assert.equal(points.at(-1).time,200)
assert.match(points.at(-1).text,/另行确认/)
assert.equal(history.events[0].id,12)
console.log('PASS historical conclusions, blockers, exact versions, ordering and project isolation')
