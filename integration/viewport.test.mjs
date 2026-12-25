import {test} from 'node:test'
import assert from 'node:assert/strict'
import {createRenderer,h,nextTick,ref,shallowRef} from 'vue'
import {useViewport} from '../web/useViewport.ts'

test('viewport fits, tracks selection, guards drags and disconnects on unmount',async t=>{
 class Frame {
  setPointerCapture(id){this.captured=id}
  getBoundingClientRect(){return {left:10,top:20,width:800,height:600}}
 }
 const element=new Frame()
 let resize,disconnected=false
 class Observer {
  constructor(fn){resize=(width,height)=>fn([{contentRect:{width,height}}])}
  observe(node){assert.equal(node,element)}
  disconnect(){disconnected=true}
 }
 for(const [key,value] of Object.entries({Element:Frame,ResizeObserver:Observer})){
  const prior=Object.getOwnPropertyDescriptor(globalThis,key)
  Object.defineProperty(globalThis,key,{value,configurable:true})
  t.after(()=>prior?Object.defineProperty(globalThis,key,prior):delete globalThis[key])
 }
 const drawing=ref({width:2000,height:1000,boxes:[
  {id:1,x:950,y:450,width:100,height:100},{id:2,x:1850,y:450,width:100,height:100}
 ]})
 const selected=ref(1)
 let view
 const renderer=createRenderer({createElement:()=>element,insert(){},remove(){},parentNode(){},nextSibling(){}})
 const app=renderer.createApp({setup(){
  const frame=shallowRef()
  view=useViewport(frame,drawing,selected)
  return ()=>h('div',{ref:frame})
 }})
 app.mount({})
 resize(800,600)
 const {scale,x,y,key,start,drag,end,guard,grabbing}=view
 assert.equal(scale.value,.9)
 assert.equal(x.value,-500)
 selected.value=2
 await nextTick()
 assert.equal(x.value,-1310)
 let prevented=0
 const press=(k,ctrlKey=false)=>key({key:k,ctrlKey,preventDefault(){prevented++}})
 press('0')
 assert.equal(scale.value,.372)
 press('Home')
 assert.equal(scale.value,1)
 press('+',true)
 press('Enter')
 assert.equal(prevented,2)
 const original=view.transform.value
 for(const k of ['+','-','ArrowLeft','ArrowRight','ArrowUp','ArrowDown'])press(k)
 assert.equal(view.transform.value,original)
 view.minimap({currentTarget:element,clientX:410,clientY:320})
 assert.equal(x.value,-600)
 assert.equal(y.value,-200)
 view.wheel({clientX:410,clientY:320,deltaMode:0,deltaY:-100})
 assert.ok(scale.value>1)
 assert.equal(x.value+1000*scale.value,400)
 const pointer=(pointerId,clientX)=>({pointerId,clientX,clientY:300,button:0,target:element})
 start(pointer(1,300))
 assert.equal(element.captured,1)
 drag(pointer(1,304))
 assert.equal(grabbing.value,false)
 const before=x.value
 drag(pointer(1,310))
 assert.equal(x.value,before+10)
 start(pointer(2,410))
 drag(pointer(2,610))
 assert.equal(scale.value,1.9)
 end(pointer(1))
 assert.equal(grabbing.value,true)
 end(pointer(2))
 assert.equal(grabbing.value,false)
 let blocked=0
 for(const detail of [0,1])guard({detail,preventDefault(){blocked++},stopPropagation(){blocked++}})
 assert.equal(blocked,2)
 drawing.value={width:100,height:100,boxes:[]}
 await nextTick()
 assert.equal(scale.value,1.15)
 app.unmount()
 assert.ok(disconnected)
})
