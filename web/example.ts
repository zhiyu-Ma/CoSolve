// Local, read-only illustration. Its ids are never used in API commands.
const issues=[
  [1,null,'降低推理延迟',1,'active','同等负载下，首字延迟 P95 低于 800 毫秒，同时保持吞吐量。'],
  [2,1,'优化请求路由',3,'resolved','按后端繁忙程度分配请求，并保留同一请求的标识。'],
  [3,1,'设计超时重试策略',1,'active','超时后可安全切换后端，同一请求只结算一次。'],
  [4,3,'验证并发重试',2,'active','用并行请求验证重试上限与退避间隔。'],
  [5,3,'回放弱网请求',3,'paused','模拟网络中断后重新接入，复核同一请求的恢复结果。'],
  [6,null,'保障计费准确',2,'active','回放请求后，对账金额与完成记录逐项一致。'],
  [7,6,'实现计费去重',3,'resolved','按租户和请求编号去重，只统计首次完成的用量。'],
  [8,6,'统一请求标识',2,'resolved','重试沿用原请求标识，各租户之间互不影响。'],
  [9,6,'核对账单明细',1,'active','用相同样本重复生成账单，核验各项用量和总计。']
].map(([id,parent_id,title,owner_id,state,criteria])=>({id,parent_id,title,owner_id,state,criteria}))

const deps=[
  [4,3,'重试上限与退避间隔'],[5,3,'超时恢复条件'],[3,7,'重试时防止重复计费'],
  [3,2,'故障路由切换规则'],[3,8,'转发时保留请求标识'],[9,8,'核对请求标识'],[9,7,'账单按去重结果结算']
].map(([consumer_id,provider_id,reason])=>({consumer_id,provider_id,reason}))

export const example={
  project:{name:'推理服务优化'},issues,deps,
  members:[{id:1,name:'林乔',kind:'human'},{id:2,name:'周然',kind:'human'},{id:3,name:'Codex',kind:'agent'}]
}
