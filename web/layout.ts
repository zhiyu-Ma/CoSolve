import {Graph,layout,type Point} from '@dagrejs/dagre'
import type {Dependency, IssueNode} from './relations'

export const card={width:224,height:118}
export type Box=Point & {id:number,width:number,height:number}
export type Wire={from:number,to:number,path:string,tag?:Point,folded?:boolean}
export type Drawing={boxes:Box[],wires:Wire[],width:number,height:number}
const xy=(p:Point)=>p.x+','+p.y

// The cross-axis is divided into leaf slots. Parents sit midway between their
// first and last visible children. Id 0 is a visual project label only.
export function drawTree(rows:IssueNode[],vertical:boolean):Drawing {
  if(!rows.length)return {boxes:[],wires:[],width:0,height:0}
  const hub={width:166,height:92}
  const spacing=vertical?card.width+24:card.height+24
  const gap=vertical?62:80
  const first=(vertical?hub.height:hub.width)+gap
  const step=(vertical?card.height:card.width)+gap
  const mid=new Map<number,number>()
  const visible=new Set(rows.map(n=>n.id))
  let extent=0
  for(const n of rows) {
    if(!n.depth && extent)extent+=24
    if(!n.children.some(k=>visible.has(k))) {
      mid.set(n.id,extent+(vertical?card.width:card.height)/2)
      extent+=spacing
    }
  }
  for(let i=rows.length-1;i>=0;i--) {
    const n=rows[i]
    if(mid.has(n.id))continue
    const children=n.children.filter(k=>visible.has(k))
    mid.set(n.id,(mid.get(children[0])!+mid.get(children[children.length-1])!)/2)
  }
  const roots=rows.filter(n=>!n.parent)
  const center=(mid.get(roots[0].id)!+mid.get(roots[roots.length-1].id)!)/2
  const origin:Box={id:0,...hub,x:vertical?center-hub.width/2:0,y:vertical?0:center-hub.height/2}
  const boxes=[origin], wires:Wire[]=[]
  let width=0,height=0
  for(const n of rows) {
    const u=first+n.depth*step,v=mid.get(n.id)!
    const p:Box={id:n.id,...card,x:vertical?v-card.width/2:u,y:vertical?u:v-card.height/2}
    boxes.push(p)
    width=Math.max(width,p.x+p.width)
    height=Math.max(height,p.y+p.height)
    const a=n.parent?mid.get(n.parent)!:center
    const turn=u-gap/2
    const path=vertical
      ?'M'+a+','+(u-gap)+' C'+a+','+turn+' '+v+','+turn+' '+v+','+(u-3)
      :'M'+(u-gap)+','+a+' C'+turn+','+a+' '+turn+','+v+' '+(u-3)+','+v
    wires.push({from:n.parent,to:n.id,path})
  }
  return {boxes,wires,width,height}
}

// Trim each corner independently. The middle point of a routed edge is also
// the anchor of its label, so smoothing must not cut across a whole rank.
function curve(points:Point[]) {
  function toward(a:Point,b:Point){
    const distance=Math.hypot(b.x-a.x,b.y-a.y)
    const ratio=Math.min(.46,14/Math.max(distance,1))
    return {x:a.x+(b.x-a.x)*ratio,y:a.y+(b.y-a.y)*ratio}
  }
  let d='M'+xy(points[0])
  for(let i=1;i<points.length-1;i++) {
    const a=points[i]
    d+=' L'+xy(toward(a,points[i-1]))+' Q'+xy(a)+' '+xy(toward(a,points[i+1]))
  }
  return d+' L'+xy(points[points.length-1])
}

// Route the selected issue's dependencies through the gaps in the fixed tree.
// No node moves when the extra links are switched on.
export function overlayLinks(tree:Drawing,dependencies:Dependency[],vertical:boolean,parents?:Map<number,IssueNode>):Wire[] {
  const boxes=new Map(tree.boxes.map(b=>[b.id,vertical?
    {u:b.y,v:b.x,w:b.height,h:b.width}:{u:b.x,v:b.y,w:b.width,h:b.height}]))
  const point=(u:number,v:number)=>vertical?{x:v,y:u}:{x:u,y:v}
  const links:Wire[]=[]
  function endpoint(id:number){
    let node=parents?.get(id)
    while(node&&!boxes.has(node.id))node=parents?.get(node.parent)
    return node?.id??id
  }
  for(const d of dependencies) {
    const from=d.consumer_id,to=d.provider_id
    const startId=endpoint(from),endId=endpoint(to)
    if(startId===endId)continue
    const a=boxes.get(startId),b=boxes.get(endId)
    if(!a||!b)continue
    const dir=Math.sign(b.u-a.u)
    const offset=(from<to?1:-1)*Math.min(30,a.h*.27)
    const start=a.u+(dir>0?a.w:0),end=b.u+(dir<0?b.w:0)
    const v1=a.v+a.h/2+offset,v2=b.v+b.h/2+offset
    const gap=vertical?62:80
    const lane=gap*(from<to?.37:.63)
    const p=start+(dir||-1)*lane,q=end-dir*(gap-lane)
    const points=[point(start,v1),point(p,v1)]
    if(dir&&Math.abs(end-start)>gap+1) {
      // Find the nearest clear corridor across intermediate ranks.
      const obstacles=Array.from(boxes.values()).filter(n=>n.u>Math.min(a.u,b.u)&&n.u<Math.max(a.u,b.u))
      const middle=(v1+v2)/2
      let low=middle,high=middle
      for(const n of obstacles.sort((l,r)=>l.v-r.v))
        if(high>n.v-10&&high<n.v+n.h+10)high=n.v+n.h+10
      for(const n of obstacles.reverse())
        if(low>n.v-10&&low<n.v+n.h+10)low=n.v-10
      const cross=middle-low<high-middle?low:high
      points.push(point(p,cross),point(q,cross),point(q,v2))
    }else if(v1!==v2)points.push(point(p,v2))
    points.push(point(end-dir*3,v2))
    links.push({from,to,path:curve(points),folded:startId!==from||endId!==to})
  }
  return links
}

// Dagre assigns ranks and routes back edges. Preserve the actual endpoints
// instead of inferring the dependency direction from the horizontal order.
export function drawNetwork(rows:IssueNode[],edges:Dependency[],vertical:boolean):Drawing {
  if(!rows.length)return {boxes:[],wires:[],width:0,height:0}
  const g=new Graph()
  g.setGraph({rankdir:vertical?'TB':'LR',ranksep:vertical?66:54,nodesep:36,edgesep:36,ranker:'tight-tree'})
  for(const n of rows)g.setNode(String(n.id),{...card})
  for(const d of edges)g.setEdge(String(d.consumer_id),String(d.provider_id),{width:120,height:44,labelpos:'c'})
  layout(g)
  const boxes=rows.map(n=>{
    const {x,y}=g.node(String(n.id))
    return {id:n.id,x:x-card.width/2,y:y-card.height/2,...card}
  })
  const wires=edges.map(d=>{
    const from=d.consumer_id,to=d.provider_id
    const {points,x,y}=g.edge(String(from),String(to))
    return {from,to,path:curve(points),tag:{x,y}}
  })
  return {boxes,wires,width:g.graph().width,height:g.graph().height}
}
