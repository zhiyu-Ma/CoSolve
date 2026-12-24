import type {Item} from './model'

export type Dependency = { consumer_id: number, provider_id: number, reason: string }
export type IssueNode = {
  id: number
  title: string
  state: string
  criteria: string
  parent: number
  root: number
  depth: number
  owner: number
  name: string
  agent: boolean
  review: boolean
  running: boolean
  runLabel?:string
  stage?:string
  children: number[]
  incoming: Dependency[]
  outgoing: Dependency[]
  color: string
}
export type Relations = ReturnType<typeof indexProject>
export const branchColors = ['#495ce3','#008979','#9752d3','#c95639','#1c7eac','#aa4674']

// Build the hierarchy and the two dependency directions separately. A dependency
// never participates in the parent path, even when the two ends share an owner.
export function indexProject(data: Item) {
  const rows: Item[] = data.issues || []
  const members = new Map<number,Item>((data.members||[]).map((m:Item)=>[m.id,m]))
  const active = new Map<number,Item>()
  for(const r of data.runs||[])if(!r.ended_at)active.set(r.issue_id,r)
  const byId = new Map<number,IssueNode>()
  const roots:number[] = []
  const edges:Dependency[] = []
  for(const r of rows) {
    const person = members.get(r.owner_id)
    const job=active.get(r.id)
    const runLabel=job&&(!job.agent_id||job.agent_id===r.owner_id)&&(!job.owner_epoch||job.owner_epoch===r.owner_epoch)?
      ({starting:'启动中',unknown:'待核查',stopping:'停止中'} as Record<string,string>)[job.phase]||'运行中':''
    byId.set(r.id, {
      id:r.id, title:r.title, review:!!r.resolved_rev&&r.resolved_rev!==r.definition_rev, state:r.state, criteria:r.criteria, parent:r.parent_id||0,
      owner:r.owner_id||0, name:person?.name||'待分配', agent:person?.kind==='agent', running:!!runLabel,runLabel,
      children:[], incoming:[], outgoing:[], root:0, depth:0, color:''
    })
  }
  for(const n of byId.values()) {
    const parent = byId.get(n.parent)
    if(parent) parent.children.push(n.id)
    else roots.push(n.id)
  }
  for(const d of data.deps||[]) {
    const from = byId.get(d.consumer_id), to = byId.get(d.provider_id)
    if(from && to) {
      edges.push(d)
      from.outgoing.push(d)
      to.incoming.push(d)
    }
  }
  const ordered:IssueNode[] = []
  roots.forEach((root,k)=>{
    const stack = [root]
    while(stack.length) {
      const n = byId.get(stack.pop()!)!
      n.depth = n.parent ? (byId.get(n.parent)?.depth||0)+1 : 0
      n.root = root
      n.color = branchColors[k%branchColors.length]
      ordered.push(n)
      for(let j=n.children.length-1;j>=0;j--) stack.push(n.children[j])
    }
  })
  return {byId,ordered,roots,edges,status:dependencyStatus(data)}
}

export function pathTo(data:Relations,id:number) {
  const path:IssueNode[]=[]
  let item=data.byId.get(id)
  while(item) {
    path.push(item)
    item=data.byId.get(item.parent)
  }
  return path.reverse()
}

export function matches(n:IssueNode,term:string) {
  const text=term.trim().toLowerCase()
  if(/^#\d+$/.test(text))return String(n.id)===text.slice(1)
  return ('#'+n.id+' '+n.title+' '+n.name).toLowerCase().includes(text)
}

export function providerOptions(model:Relations,current:IssueNode) {
  const exclude=new Set(current.outgoing.map(d=>d.provider_id))
  exclude.add(current.id)
  return model.ordered.filter(n=>!exclude.has(n.id))
}

export function treeRows(data:Relations,folded:Set<number>,term='',state='',mine=0) {
  if(term||state||mine) {
    const hits=new Set<number>(), visible=new Set<number>()
    // Children occur after parents, so one reverse pass retains every ancestor.
    for(let k=data.ordered.length-1;k>=0;k--) {
      const n=data.ordered[k]
      if(matches(n,term)&&(!state||state===n.state)&&(!mine||n.owner===mine)) hits.add(n.id)
      if(hits.has(n.id)||visible.has(n.id)) {
        visible.add(n.id)
        if(n.parent)visible.add(n.parent)
      }
    }
    return {rows:data.ordered.filter(n=>visible.has(n.id)),hits}
  }
  const rows:IssueNode[]=[]
  let skipDepth=Infinity
  for(const n of data.ordered) {
    if(n.depth>skipDepth)continue
    rows.push(n)
    skipDepth=folded.has(n.id)?n.depth:Infinity
  }
  return {rows,hits:null}
}

// Limit the view to one connected group or one hop from the selected issue.
// Keep both directions in reciprocal pairs. Cycles do not duplicate nodes.
export function network(data:Relations,id:number,direct:boolean) {
  const seen=new Set<number>()
  if(data.byId.has(id))seen.add(id)
  for(const here of seen) {
    const n=data.byId.get(here)!
    for(const d of n.incoming)seen.add(d.consumer_id)
    for(const d of n.outgoing)seen.add(d.provider_id)
    if(direct)break
  }
  return {
    rows:data.ordered.filter(n=>seen.has(n.id)),
    edges:data.edges.filter(d=>direct ? d.consumer_id===id||d.provider_id===id : seen.has(d.consumer_id))
  }
}
type Assessment = {kind:"pending"|"blocked"|"resolved"|"check"|"removed", label:string, next:string, reason?:string, event?:number}

// Pass the raw single-project snapshot, before indexProject strips revisions.
export function dependencyStatus(data:Item) {
  const project = data.project?.id
  const local = (row:Item) => row.project_id == null || row.project_id === project
  const issues = new Map<number,Item>((data.issues ?? []).filter(local).map((i:Item) => [i.id, i]))
  const edges = new Map((data.deps ?? []).filter(local)
    .map((d:Item) => [d.consumer_id + '/' + d.provider_id, d]))
  const latest = new Map(), changed = new Map(), linked = new Map(), built = new Set()
  const put = (map:Map<number,number>, id:number, n:number) => map.set(id, Math.max(map.get(id) ?? 0, n))
  const reset = new Set(['assign','accept','redefine','resolve','confirm_resolution',
    'reopen','pause','resume','terminate'])
  for (const e of data.events ?? []) {
    if (!local(e) || !Number.isSafeInteger(e.id)) continue
    const id = e.issue_id
    if (e.kind === 'depend') built.add(id)
    if (reset.has(e.kind)) put(changed, id, e.id)
    // Activity omits the opposite id. Invalidate conservatively on any outgoing edit.
    if (e.kind === 'depend' || e.kind === 'unlink') put(linked, id, e.id)
    if (e.kind === 'report_progress' && e.id > (latest.get(id)?.id ?? 0))
      latest.set(id, e)
  }
  for (const d of data.deliveries ?? [])
    if (local(d) && d.mode === 'wake') put(linked, d.receiver_id, d.event_id)
  return (from:number, to:number):Assessment => {
    const edge = edges.get(from + '/' + to)
    const a = issues.get(from), b = issues.get(to)
    const check:Assessment = {kind:'check', label:'待确认', next:'核对双方状态与当前要求'}
    if (!Array.isArray(data.deps)) return check
    if (!edge) return {kind:'removed', label:'无当前依赖', next:''}
    if (!a || !b || from === to) return check
    if (b.state === 'resolved') {
      if (!(Number.isSafeInteger(b.definition_rev) && b.definition_rev > 0 &&
          b.definition_rev === b.resolved_rev))
        return {...check, next:'复核提供方结论是否符合当前要求'}
      return {kind:'resolved', label:'提供方已解决', next:'按需核对成果是否适用'}
    }
    if (a.state !== 'active' || b.state !== 'active') return check
    const report = latest.get(from)
    const match = /^阻塞于 #([1-9]\d*)[：:][ \t]*(\S[^\r\n]*)$/u.exec(report?.reason?.trim())
    if (match && match[1] === String(to) && a.owner_id && report.actor_id === a.owner_id &&
        Array.isArray(data.deliveries) && built.has(from) &&
        report.id > Math.max(linked.get(from) ?? 0, changed.get(from) ?? 0, changed.get(to) ?? 0))
      return {kind:'blocked', label:'明确阻塞', reason:match[2], event:report.id,
        next:'请提供方反馈，需要方核实后更新进展或解除依赖'}
    return {kind:'pending', label:'前置未满足', next:'核对提供方进展和实际影响'}
  }
}

// Only the consumer can report progress. A selected wire can belong to a
// different issue than the selected card, especially in the all-links view.
export function progressAction(model:Relations,me:number,consumer:number,provider:number){
  const node=model.byId.get(consumer)
  if(!me||node?.owner!==me||node.state!=='active'||model.byId.get(provider)?.state!=='active')return ''
  const status=model.status(consumer,provider)
  if(status.kind==='blocked')return '更新进展'
  return status.kind==='pending'?'报告阻塞':''
}
