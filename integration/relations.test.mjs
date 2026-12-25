import {globSync} from 'node:fs'
import {test} from 'node:test'
import assert from 'node:assert/strict'
import {indexProject,matches,network,pathTo,treeRows} from '../web/relations.ts'
import {drawNetwork,drawTree,overlayLinks} from '../web/layout.ts'
import {example} from '../web/example.ts'

// Existing offline images invoke this file directly. Keep a single suite
// entry point so they also pick up new regression files.
for(const file of globSync('*.test.mjs',{cwd:import.meta.dirname}).sort()){
  if(file!=='relations.test.mjs')await import('./'+file)
}

const data=indexProject(example)
const ids=nodes=>nodes.map(n=>n.id)
const pair=wire=>[wire.from,wire.to]
test('tree filtering retains only matching issues and their ancestors',()=>{
  assert.deepEqual(ids(pathTo(data,4)),[1,3,4])
  assert.deepEqual(ids(treeRows(data,new Set([3])).rows),[1,2,3,6,7,8,9])
  assert.deepEqual(ids(treeRows(data,new Set([1]),'#4').rows),[1,3,4])
  assert.deepEqual(ids(treeRows(data,new Set(),'codex','resolved').rows),[1,2,6,7])
  assert.deepEqual(ids(treeRows(data,new Set(),'','',2).rows),[1,3,4,6,8])
  assert.deepEqual(ids(treeRows(data,new Set(),'','paused').rows),[1,3,5])
  assert(!matches({...data.byId.get(1),id:10},'#1'))
  assert.deepEqual(ids(treeRows(data,new Set(),'不存在').rows),[])
})
test('reciprocal and cyclic dependencies preserve direction and do not change the tree',()=>{
  const deps=[[1,2],[2,1],[2,3],[3,1],[3,4],[6,7]].map(([consumer_id,provider_id])=>({consumer_id,provider_id,reason:'测试'}))
  const model=indexProject({...example,deps})
  assert.deepEqual(ids(network(model,1,false).rows),[1,2,3,4])
  assert.deepEqual(ids(network(model,1,true).rows),[1,2,3])
  assert.deepEqual(ids(network(model,9,false).rows),[9])
  assert.deepEqual(network(model,1,true).edges,[deps[0],deps[1],deps[3]])
  assert.deepEqual(ids(pathTo(model,3)),[1,3])
  assert.deepEqual(model.byId.get(1).incoming,[deps[1],deps[3]])
  assert.deepEqual(model.byId.get(1).outgoing,[deps[0]])
  for(const vertical of [true,false]){
    const {rows,edges}=network(model,1,false)
    const g=drawNetwork(rows,edges,vertical)
    assert.deepEqual(g.wires.map(pair),[[1,2],[2,1],[2,3],[3,1],[3,4]])
    assert.notDeepEqual(g.wires[0].tag,g.wires[1].tag)
    for(const w of g.wires)assert(!/NaN|undefined/.test(w.path))
  }
})
test('leaf stacking separates cards and keeps all visible parent edges in two orientations',()=>{
  const issues=Array.from({length:127},(_,i)=>({id:i+1,parent_id:i?Math.floor((i+1)/2):null}))
  const model=indexProject({issues:issues.reverse()})
  for(const vertical of [true,false]){
    for(const collapsed of [[],[1],[7,3,9,11]]){
      const {rows}=treeRows(model,new Set(collapsed))
      const g=drawTree(rows,vertical)
      assert.deepEqual(g.wires.map(pair),rows.map(n=>[n.parent,n.id]))
      assert.equal(new Set(ids(g.boxes)).size,rows.length+1)
      for(const [i,a] of g.boxes.entries()){
        assert(a.x>=0&&a.y>=0&&a.x+a.width<=g.width&&a.y+a.height<=g.height)
        for(const b of g.boxes.slice(i+1))assert(a.x+a.width<=b.x||b.x+b.width<=a.x||a.y+a.height<=b.y||b.y+b.height<=a.y)
      }
    }
  }
})
test('overlay preserves the tree and omits hidden endpoints',()=>{
  for(const vertical of [true,false]){
    const tree=drawTree(treeRows(data,new Set([3])).rows,vertical)
    const before=structuredClone(tree)
    const edges=overlayLinks(tree,data.edges,vertical)
    assert.deepEqual(edges.map(pair),[[3,7],[3,2],[3,8],[9,8],[9,7]])
    assert.deepEqual(tree,before)
    assert.deepEqual(overlayLinks(tree,[{consumer_id:3,provider_id:7},{consumer_id:7,provider_id:3}],vertical).map(pair),[[3,7],[7,3]])
  }
})
test('empty, isolated, and deep branches stay navigable',()=>{
  assert.equal(drawTree([],false).boxes.length,0)
  assert.equal(drawNetwork([],[],true).boxes.length,0)
  assert.equal(drawNetwork([data.byId.get(1)],[],true).boxes.length,1)
  const issues=Array.from({length:12000},(_,i)=>({id:i+1,parent_id:i,title:'深层'}))
  const model=indexProject({issues})
  assert.equal(treeRows(model,new Set(),'#12000').rows.length,12000)
  assert.equal(pathTo(model,12000).length,12000)
  assert.equal(drawTree(model.ordered,false).boxes.length,12001)
})
test('collapsed cross-goal endpoints keep identity and point to the visible ancestor',()=>{
  for(const vertical of [true,false]){
    const tree=drawTree(treeRows(data,new Set([6])).rows,vertical)
    const links=overlayLinks(tree,data.byId.get(3).outgoing,vertical,data.byId)
    assert.deepEqual(links.filter(w=>w.folded).map(pair),[[3,7],[3,8]])
    const root=tree.boxes.find(b=>b.id===6)
    for(const link of links.filter(w=>w.folded)){
      const [x,y]=link.path.split('L').at(-1).split(',').map(Number)
      assert.ok(vertical ? y===root.y+root.height+3 : x===root.x+root.width+3)
    }
  }
})

test('a dependency spanning three ranks routes around the middle card',()=>{
 for(const vertical of [false,true]){
  const tree=drawTree(treeRows(data,new Set()).rows,vertical)
  const [wire]=overlayLinks(tree,[{consumer_id:1,provider_id:4}],vertical)
  assert.deepEqual(pair(wire),[1,4])
  assert.doesNotMatch(wire.path,/NaN|Infinity/)
  assert.ok(wire.path.length>0)
 }
})
