import {computed,onBeforeUnmount,onMounted,ref,watch,type Ref} from 'vue'
import type {Box,Drawing} from './layout'

type Pixel = {x:number,y:number}
const clamp=(n:number,min:number,max:number)=>Math.min(max,Math.max(min,n))
export function useViewport(frame:Ref<HTMLElement|undefined>,drawing:Ref<Drawing>,selected:Ref<number>) {
  const width=ref(0),height=ref(0),x=ref(0),y=ref(0),scale=ref(1)
  const grabbing=ref(false)
  const transform=computed(()=>'translate('+x.value+'px,'+y.value+'px) scale('+scale.value+')')
  const center=()=>({x:width.value/2,y:height.value/2})
  const fitScale=computed(()=>Math.max(0.001,Math.min(
    (width.value-(width.value<560?28:56))/Math.max(1,drawing.value.width),
    (height.value-24)/Math.max(1,drawing.value.height),1.15
  )))
  function move(tx:number,ty:number) {
    const w=drawing.value.width*scale.value,h=drawing.value.height*scale.value
    x.value=clamp(tx,Math.min(width.value/2-w/2,80-w),Math.max(width.value/2-w/2,width.value-80))
    y.value=clamp(ty,Math.min(height.value/2-h/2,60-h),Math.max(height.value/2-h/2,height.value-60))
  }
  function zoom(next:number,anchor=center(),previous=anchor) {
    const value=clamp(next,Math.min(.28,fitScale.value),1.9)
    const ratio=value/scale.value
    scale.value=value
    move(anchor.x-(previous.x-x.value)*ratio,anchor.y-(previous.y-y.value)*ratio)
  }
  function centerAt(px:number,py:number) {
    move(width.value/2-px*scale.value,height.value/2-py*scale.value)
  }
  function focusBox(box:Box,force=false) {
    const left=x.value+box.x*scale.value,top=y.value+box.y*scale.value
    if(!force&&left>=8&&top>=8&&left+box.width*scale.value<=width.value-8&&top+box.height*scale.value<=height.value-8)return
    centerAt(box.x+box.width/2,box.y+box.height/2)
  }
  function locate(force=true,magnify=true) {
    const node=drawing.value.boxes.find(b=>b.id===selected.value)
    if(node) {
      if(magnify&&force&&scale.value<.85)scale.value=1
      focusBox(node,force)
    }
  }
  function fit(readable=false) {
    if(!width.value||!height.value)return
    scale.value=readable?Math.max(width.value>=560?.9:.68,fitScale.value):fitScale.value
    centerAt(drawing.value.width/2,drawing.value.height/2)
    if(readable&&scale.value>fitScale.value+.035)locate(true,false)
  }
  function wheel(e:WheelEvent) {
    const bounds=frame.value!.getBoundingClientRect()
    const sensitivity=e.deltaMode===0?.002:.035
    zoom(scale.value*Math.exp(-clamp(e.deltaY*sensitivity,-.32,.32)),{x:e.clientX-bounds.left,y:e.clientY-bounds.top})
  }
  function key(e:KeyboardEvent) {
    if(e.altKey||e.ctrlKey||e.metaKey)return
    switch(e.key) {
      case '+':case '=':zoom(scale.value*1.2);break
      case '-':zoom(scale.value/1.2);break
      case '0':fit();break
      case 'Home':locate();break
      case 'ArrowLeft':move(x.value+56,y.value);break
      case 'ArrowRight':move(x.value-56,y.value);break
      case 'ArrowUp':move(x.value,y.value+56);break
      case 'ArrowDown':move(x.value,y.value-56);break
      default:return
    }
    e.preventDefault()
  }
  const contacts=new Map<number,Pixel>()
  let dragged=false
  function start(e:PointerEvent) {
    if(e.button!==0)return
    if(!contacts.size)dragged=false
    contacts.set(e.pointerId,{x:e.clientX,y:e.clientY})
    // Retain the original click target until the pointer actually moves.
    if(e.target instanceof Element)e.target.setPointerCapture(e.pointerId)
  }
  function drag(e:PointerEvent) {
    const last=contacts.get(e.pointerId)
    if(!last)return
    const dx=e.clientX-last.x,dy=e.clientY-last.y
    if(!dragged&&contacts.size===1&&Math.hypot(dx,dy)<5)return
    dragged=grabbing.value=true
    const other=Array.from(contacts.entries()).find(([id])=>id!==e.pointerId)?.[1]
    if(other) {
      const bounds=frame.value!.getBoundingClientRect()
      const anchor={x:(other.x+e.clientX)/2-bounds.left,y:(other.y+e.clientY)/2-bounds.top}
      const ratio=Math.hypot(other.x-e.clientX,other.y-e.clientY)/Math.max(1,Math.hypot(other.x-last.x,other.y-last.y))
      zoom(scale.value*ratio,anchor,{x:anchor.x-dx/2,y:anchor.y-dy/2})
    }else move(x.value+dx,y.value+dy)
    contacts.set(e.pointerId,{x:e.clientX,y:e.clientY})
  }
  function end(e:PointerEvent) {
    contacts.delete(e.pointerId)
    if(!contacts.size)grabbing.value=false
  }
  function guard(e:MouseEvent) {
    if(dragged&&e.detail){e.preventDefault();e.stopPropagation()}
  }
  function minimap(e:MouseEvent) {
    const bounds=(e.currentTarget as Element).getBoundingClientRect()
    centerAt((e.clientX-bounds.left)/bounds.width*drawing.value.width,(e.clientY-bounds.top)/bounds.height*drawing.value.height)
  }
  const observer=new ResizeObserver(([entry])=>{
    width.value=entry.contentRect.width
    height.value=entry.contentRect.height
    fit(true)
  })
  onMounted(()=>{if(frame.value)observer.observe(frame.value)})
  onBeforeUnmount(()=>observer.disconnect())
  watch(drawing,()=>fit(true),{flush:'post'})
  watch(selected,()=>locate(false),{flush:'post'})
  return {transform,x,y,width,height,scale,grabbing,zoom,fit,locate,focusBox,move,centerAt,wheel,key,start,drag,end,guard,minimap}
}
