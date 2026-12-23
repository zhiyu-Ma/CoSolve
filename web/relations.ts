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
  running: boolean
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
  const active = new Set((data.runs||[]).filter((r:Item)=>!r.ended_at).map((r:Item)=>r.issue_id))
  const byId = new Map<number,IssueNode>()
  const roots:number[] = []
  const edges:Dependency[] = []
  for(const r of rows) {
    const person = members.get(r.owner_id)
    byId.set(r.id, {
      id:r.id, title:r.title, state:r.state, criteria:r.criteria, parent:r.parent_id||0,
      owner:r.owner_id||0, name:person?.name||'待分配', agent:person?.kind==='agent', running:active.has(r.id),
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
  return {byId,ordered,roots,edges}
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
