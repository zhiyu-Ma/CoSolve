import {test} from 'node:test'
import assert from 'node:assert/strict'
import {progress,myWork,currentRuns,elapsed} from '../web/progress.ts'
const issue={id:27,owner_id:4,decision_person_id:3,owner_epoch:1}
const run={id:22,issue_id:27,agent_id:4,owner_epoch:1,started_at:10,phase:'running'}
const waiting={...run,id:23,started_at:510,phase:'starting'}
const state={me:3,issues:[issue],runs:[waiting,run],events:[
 {id:1,issue_id:27,kind:'running',reason:'运行 #22',created_at:15},
 {id:2,issue_id:27,kind:'report_progress',run_id:22,reason:'已核对文档',created_at:21},
 {id:3,issue_id:27,kind:'save_note',run_id:22,created_at:40},
 {id:4,issue_id:27,kind:'report_progress',run_id:21,reason:'上轮内容',created_at:41},
 {id:5,issue_id:26,kind:'report_progress',run_id:22,reason:'别处',created_at:45}
],notes:[{id:81,event_id:3,issue_id:27,kind:'artifact'}]}
test('新运行等待时不借用上次结果或连接时间',()=>{
 const w=progress(state,issue,waiting)
 assert.equal(w.phase,'等待启动');assert.deepEqual(w.results,[]);assert.equal(w.report,'');assert.equal(w.lastAt,510)
 const p=progress(state,issue,{...run,phase:'exited',ended_at:332,signal:{at:390,kind:'working'}})
 assert.equal(p.phase,'已交付');assert.equal(p.lastAt,332);assert.equal(p.results[0].id,81)
 assert.equal(p.report,'已核对文档');assert.equal(p.rows[1].time,15);assert.equal(elapsed(322),'5 分 22 秒')
})
test('实际活动只推进时间，不编造业务进展',()=>{
 const p=progress(state,issue,{...run,signal:{at:50,kind:'working'}})
 assert.equal(p.lastAt,50);assert.equal(p.report,'已核对文档')
 assert.equal(progress(state,issue,{...run,phase:'failed',ended_at:60}).phase,'运行失败')
 assert.equal(progress(state,issue,{...run,phase:'unknown'}).phase,'运行状态待核对')
})
test('首页按当前归属选最近运行，其他人或换任后不混入',()=>{
 const child={...issue,id:28,parent_id:27}
 const s={...state,issues:[issue,child],runs:[...state.runs,{...run,id:25,issue_id:28}]}
 assert.deepEqual(myWork(s).map(r=>r.run.id),[23])
 assert.deepEqual(myWork({...s,me:4}).map(r=>r.run.id),[25])
 assert.equal(currentRuns(state,{...issue,owner_epoch:2}).length,0)
 assert.equal(myWork({...state,me:6}).length,0)
})
